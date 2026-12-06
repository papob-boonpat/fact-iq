package ingest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Kind is the topic a message came from.
type Kind int

const (
	KindData Kind = iota
	KindEvent
)

// Message is one MQTT message waiting to be written. Ack confirms it to the
// broker and is called only after the database transaction committed.
type Message struct {
	Kind    Kind
	Topic   string
	Payload []byte
	Ack     func()
}

// prepared is a decoded message: its raw row and, for a mapped Data message,
// the reading that moves the machine's interval.
type prepared struct {
	msg     Message
	raw     RawRow
	machine string
	reading *Reading
}

func (s *Service) prepare(m Message) (prepared, error) {
	received := s.now().UTC()
	switch m.Kind {
	case KindData:
		r, err := ParseData(m.Payload)
		if err != nil {
			return prepared{}, err
		}
		machine := s.resolve(r.MAC, r.MachineID)
		if machine == "" {
			s.warnUnmapped(r.MAC, r.MachineID)
		}
		p := prepared{msg: m, machine: machine, raw: RawRow{Topic: m.Topic, ObservedAt: r.ObservedAt, ReceivedAt: received,
			MAC: r.MAC, MachineID: r.MachineID, MachineCode: machine, State: r.State, Payload: m.Payload}}
		if machine != "" {
			p.reading = &r
		}
		return p, nil
	case KindEvent:
		e, err := ParseEvent(m.Payload)
		if err != nil {
			return prepared{}, err
		}
		machine := s.resolve(e.MAC, e.MachineID)
		if machine == "" {
			s.warnUnmapped(e.MAC, e.MachineID)
		}
		// Events are stored raw with their cause; the Data heartbeat is the one
		// source of state, so they do not move intervals.
		return prepared{msg: m, machine: machine, raw: RawRow{Topic: m.Topic, ObservedAt: e.ObservedAt, ReceivedAt: received,
			MAC: e.MAC, MachineID: e.MachineID, MachineCode: machine, Cause: e.Cause, Event: e.Event, Payload: m.Payload}}, nil
	}
	return prepared{}, fmt.Errorf("unknown message kind %d", m.Kind)
}

// apply writes a batch in one transaction: the raw rows by COPY, then the
// interval changes in message order. If anything fails the Tracker is put back,
// so the same batch can be tried again.
func (s *Service) apply(ctx context.Context, batch []prepared) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	saved := s.Tracker.Export()
	err := s.applyLocked(ctx, batch)
	if err != nil {
		s.Tracker.Import(saved)
	}
	return err
}

func (s *Service) applyLocked(ctx context.Context, batch []prepared) error {
	rows := make([]RawRow, len(batch))
	var changes []Change
	for i, p := range batch {
		rows[i] = p.raw
		if p.reading == nil {
			continue
		}
		at := p.reading.ObservedAt
		if skew := p.raw.ReceivedAt.Sub(at); skew > MaxClockSkew || skew < -MaxClockSkew {
			s.Log.Warn("device clock off; using receive time", "machine", p.machine, "skew", skew.Round(time.Second).String())
			at = p.raw.ReceivedAt
		}
		if c, ok := s.Tracker.Observe(p.machine, p.reading.State, at); ok { // out of order: raw row only
			changes = append(changes, c)
		}
	}
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if err := copyRaw(ctx, tx, rows); err != nil {
		return fmt.Errorf("store raw telemetry: %w", err)
	}
	for _, c := range changes {
		if err := writeChange(ctx, tx, c); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Batcher buffers messages in a bounded channel and writes them in bulk every
// Interval. A full buffer blocks Submit, which holds back the broker callback
// instead of dropping data.
type Batcher struct {
	Svc      *Service
	Log      *slog.Logger
	Buffer   int           // channel size; default 2000
	MaxBatch int           // rows per flush; default 500
	Interval time.Duration // flush period; default 1.5s

	once sync.Once
	in   chan Message
}

func (b *Batcher) init() {
	b.once.Do(func() {
		if b.Buffer <= 0 {
			b.Buffer = 2000
		}
		if b.MaxBatch <= 0 {
			b.MaxBatch = 500
		}
		if b.Interval <= 0 {
			b.Interval = 1500 * time.Millisecond
		}
		b.in = make(chan Message, b.Buffer)
	})
}

// Submit queues a message; it blocks while the buffer is full.
func (b *Batcher) Submit(ctx context.Context, m Message) error {
	b.init()
	select {
	case b.in <- m:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run flushes until ctx ends, then writes what is still queued once more.
func (b *Batcher) Run(ctx context.Context) {
	b.init()
	tick := time.NewTicker(b.Interval)
	defer tick.Stop()
	var batch []Message
	flush := func(c context.Context) {
		if len(batch) > 0 {
			b.flush(c, batch)
			batch = nil
		}
	}
	for {
		select {
		case m := <-b.in:
			batch = append(batch, m)
			if len(batch) >= b.MaxBatch {
				flush(ctx)
			}
		case <-tick.C:
			flush(ctx)
		case <-ctx.Done():
			drain(b.in, &batch)
			final, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			b.flushOnce(final, batch)
			return
		}
	}
}

func drain(in <-chan Message, batch *[]Message) {
	for {
		select {
		case m := <-in:
			*batch = append(*batch, m)
		default:
			return
		}
	}
}

// flush retries until the batch is stored, so nothing is acknowledged early.
// While the database is down the buffer fills and the broker is held back.
func (b *Batcher) flush(ctx context.Context, batch []Message) {
	wait := time.Second
	for ctx.Err() == nil {
		if b.flushOnce(ctx, batch) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
	// Not acknowledged: the broker redelivers on the next connection.
}

// flushOnce reports whether the batch is finished (stored, or dropped as unreadable).
func (b *Batcher) flushOnce(ctx context.Context, batch []Message) bool {
	var ok []prepared
	for _, m := range batch {
		p, err := b.Svc.prepare(m)
		if err != nil {
			// Unreadable messages can never succeed; acknowledge to stop redelivery.
			b.Svc.Log.Warn("dropping unreadable message", "topic", m.Topic, "error", err)
			m.Ack()
			continue
		}
		ok = append(ok, p)
	}
	if len(ok) == 0 {
		return true
	}
	actx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	err := b.Svc.apply(actx, ok)
	if err != nil && dataProblem(err) {
		b.storeOneByOne(ctx, ok) // a bad row must not block the others
		return true
	}
	if err != nil {
		b.Svc.Log.Error("flush telemetry failed; will retry", "messages", len(ok), "error", sanitizeErr(err))
		return false
	}
	for _, p := range ok {
		p.msg.Ack()
	}
	return true
}

func (b *Batcher) storeOneByOne(ctx context.Context, batch []prepared) {
	for _, p := range batch {
		actx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := b.Svc.apply(actx, []prepared{p})
		cancel()
		switch {
		case err == nil || dataProblem(err):
			if err != nil {
				b.Svc.Log.Warn("dropping a message the database rejects", "topic", p.msg.Topic, "error", sanitizeErr(err))
			}
			p.msg.Ack()
		default:
			b.Svc.Log.Error("single message not stored; left unacknowledged", "error", sanitizeErr(err))
		}
	}
}

// dataProblem is true for SQLSTATE classes 22 (data exception) and 23 (integrity),
// which a retry cannot fix.
func dataProblem(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && len(pg.Code) >= 2 {
		return pg.Code[:2] == "22" || pg.Code[:2] == "23"
	}
	return false
}

func sanitizeErr(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return "sqlstate " + pg.Code
	}
	return "database unavailable"
}
