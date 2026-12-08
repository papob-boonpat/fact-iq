package ingest

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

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
	ok := make([]prepared, 0, len(batch))
	for _, m := range batch {
		ok = append(ok, b.Svc.prepare(m)) // rejects are kept raw and acknowledged with the batch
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
