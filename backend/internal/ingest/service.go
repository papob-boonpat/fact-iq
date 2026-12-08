package ingest

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
)

// DefaultMaxOpenState is how long a Running / Minor Stop / Break Down / Break
// state may stay open without an Off event before it is closed as stale.
const DefaultMaxOpenState = 24 * time.Hour

// Service decodes messages, attributes them to machines and keeps the stored
// sessions and timeline in step. It holds no per-machine state in memory: every
// change is derived from the stored events inside the write transaction.
type Service struct {
	Store Store
	Log   *slog.Logger
	// MaxOpenState defaults to DefaultMaxOpenState.
	MaxOpenState time.Duration
	// Now is replaceable for tests; nil means time.Now.
	Now func() time.Time

	mu       sync.RWMutex
	machines map[string]bool // active machine codes
	macs     Mapping         // MAC -> machine
	warned   map[string]bool // unmapped MACs already reported
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) maxOpen() time.Duration {
	if s.MaxOpenState > 0 {
		return s.MaxOpenState
	}
	return DefaultMaxOpenState
}

// Start loads the machines and the MAC mapping.
func (s *Service) Start(ctx context.Context) error {
	if err := s.RefreshMapping(ctx); err != nil {
		return err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	s.Log.Info("ingestion ready", "machines", len(s.machines), "mapped_macs", len(s.macs), "max_open_state", s.maxOpen().String())
	return nil
}

// RefreshMapping reloads target machines and MAC mappings.
func (s *Service) RefreshMapping(ctx context.Context) error {
	codes, err := s.Store.ActiveMachines(ctx)
	if err != nil {
		return err
	}
	m, err := s.Store.LoadMapping(ctx)
	if err != nil {
		return err
	}
	set := make(map[string]bool, len(codes))
	for _, c := range codes {
		set[c] = true
	}
	s.mu.Lock()
	s.machines, s.macs, s.warned = set, m, map[string]bool{}
	s.mu.Unlock()
	return nil
}

// Message is one MQTT message waiting to be written. Ack confirms it to the
// broker and is called only after the database transaction committed.
type Message struct {
	Topic   string
	Payload []byte
	Ack     func()
}

// prepared is a decoded message: its raw row and, when valid and attributed,
// the event to store.
type prepared struct {
	msg   Message
	raw   RawRow
	event *Event
}

// prepare validates a message and attributes it. Anything unusable is kept raw
// with a reject reason, so it is acknowledged and never redelivered forever.
func (s *Service) prepare(m Message) prepared {
	received := s.now().UTC()
	raw := RawRow{Topic: m.Topic, ObservedAt: received, ReceivedAt: received, Payload: m.Payload}
	if mc, ok := McCodeFromTopic(m.Topic); ok {
		raw.MachineID = mc
	}
	ev, rej := ParseEvent(m.Topic, m.Payload, received)
	if rej != nil {
		raw.RejectReason = rej.Reason
		s.Log.Warn("message rejected", "topic", m.Topic, "reason", rej.Reason, "detail", rej.Detail)
		return prepared{msg: m, raw: raw}
	}
	raw.ObservedAt, raw.MAC, raw.MachineID = ev.At, ev.MAC, ev.Machine
	raw.EventName, raw.TimestampMS = ev.Name, ev.At.UnixMilli()
	raw.EventTime = &ev.EventTime
	raw.PartID, raw.LotID, raw.User, raw.Cause = ev.PartID, ev.LotID, ev.User, ev.Cause

	s.mu.RLock()
	known := s.machines[ev.Machine]
	mapped, hasMapping := s.macs[ev.MAC]
	s.mu.RUnlock()
	switch {
	case !known:
		raw.RejectReason = RejectUnknownMach
		s.warnOnce("unknown:"+ev.Machine, "event for a machine that is not an active target machine; kept raw only", "machine", ev.Machine)
		return prepared{msg: m, raw: raw}
	case hasMapping && mapped != ev.Machine:
		raw.RejectReason = RejectMACMismatch
		s.Log.Warn("MAC belongs to another machine; kept raw only", "machine", ev.Machine, "mapped_to", mapped)
		return prepared{msg: m, raw: raw}
	case !hasMapping:
		s.warnOnce("mac:"+ev.MAC, "MAC has no row in machine_id_mapping; accepted by machine code", "machine", ev.Machine)
	}
	if ev.TimeDisagree {
		s.Log.Warn("eventTime differs from timestamp; timestamp used", "machine", ev.Machine, "event", ev.Name)
	}
	raw.MachineCode = ev.Machine
	return prepared{msg: m, raw: raw, event: &ev}
}

func (s *Service) warnOnce(key, msg string, args ...any) {
	s.mu.Lock()
	if s.warned == nil {
		s.warned = map[string]bool{}
	}
	first := !s.warned[key]
	s.warned[key] = true
	s.mu.Unlock()
	if first {
		s.Log.Warn(msg, args...)
	}
}

// apply stores a batch in one transaction: the raw rows by COPY, the new events
// (duplicates ignored), then a re-derivation of every machine that got a new
// event. A failure rolls everything back, so the batch can simply be retried.
func (s *Service) apply(ctx context.Context, batch []prepared) error {
	rows := make([]RawRow, len(batch))
	for i, p := range batch {
		rows[i] = p.raw
	}
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if err := copyRaw(ctx, tx, rows); err != nil {
		return fmt.Errorf("store raw telemetry: %w", err)
	}

	earliest := map[string]time.Time{} // machine -> earliest NEW event
	for _, p := range batch {
		if p.event == nil {
			continue
		}
		e := p.event
		tag, err := tx.Exec(ctx, insertEventSQL, e.Machine, e.At, e.Name, e.Category, e.Transition,
			e.PartID, e.LotID, e.User, e.Cause, e.EventTime, p.raw.ReceivedAt)
		if err != nil {
			return fmt.Errorf("store event: %w", err)
		}
		if tag.RowsAffected() == 0 { // redelivery: nothing new
			continue
		}
		if t, ok := earliest[e.Machine]; !ok || e.At.Before(t) {
			earliest[e.Machine] = e.At
		}
	}
	machines := make([]string, 0, len(earliest))
	for m := range earliest {
		machines = append(machines, m)
	}
	sort.Strings(machines) // same lock order everywhere
	now := s.now().UTC()
	for _, m := range machines {
		c, err := s.Store.refresh(ctx, tx, m, earliest[m], now, s.maxOpen(), true)
		if err != nil {
			return err
		}
		if c.DuplicateOn+c.OrphanOff+c.ImpliedPowerOn > 0 {
			s.Log.Debug("state repairs", "machine", m, "duplicate_on", c.DuplicateOn, "orphan_off", c.OrphanOff, "implied_power_on", c.ImpliedPowerOn)
		}
	}
	return tx.Commit(ctx)
}

// RunSweeper re-derives every machine on a timer, so open states grow with the
// clock and a state left open too long is closed as stale and becomes UNKNOWN
// even though no message arrives. There is no heartbeat to watch.
func (s *Service) RunSweeper(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			s.Log.Error("state sweep", "error", sanitizeErr(err))
		}
	}
}

// Sweep re-derives every machine that has events.
func (s *Service) Sweep(ctx context.Context) error {
	last, err := s.Store.LastEventAt(ctx)
	if err != nil {
		return err
	}
	machines := make([]string, 0, len(last))
	for m := range last {
		machines = append(machines, m)
	}
	sort.Strings(machines)
	for _, m := range machines {
		if err := s.refreshOne(ctx, m, last[m], false); err != nil {
			return fmt.Errorf("%s: %w", m, err)
		}
	}
	return nil
}

func (s *Service) refreshOne(ctx context.Context, machine string, t0 time.Time, dirty bool) error {
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := s.Store.refresh(ctx, tx, machine, t0, s.now().UTC(), s.maxOpen(), dirty); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RebuildIntervals re-derives a machine's sessions and timeline from its stored
// events, from `from` to now, and queues the affected days. Events have no
// retention limit, unlike raw telemetry.
func (s *Service) RebuildIntervals(ctx context.Context, machine string, from time.Time) error {
	if strings.TrimSpace(machine) == "" {
		return fmt.Errorf("machine code is required")
	}
	return s.refreshOne(ctx, machine, from, true)
}
