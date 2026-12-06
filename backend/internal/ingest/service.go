package ingest

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// Service connects decoded messages, the mapping, the tracker and the store.
type Service struct {
	Store   Store
	Tracker *Tracker
	Log     *slog.Logger
	// Now is replaceable for tests; nil means time.Now.
	Now func() time.Time

	mu      sync.RWMutex
	mapping Mapping
	warned  map[string]bool // unmapped devices already reported
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Start loads the mapping and the open intervals. Intervals of machines that
// are not (or no longer) in the mapping are still restored: they hold history.
func (s *Service) Start(ctx context.Context) error {
	if err := s.RefreshMapping(ctx); err != nil {
		return err
	}
	last, err := s.Store.LastIntervals(ctx)
	if err != nil {
		return fmt.Errorf("restore intervals: %w", err)
	}
	for _, iv := range last {
		s.Tracker.Restore(iv)
	}
	s.Log.Info("ingestion ready", "devices", len(s.mapping), "restored_machines", len(last))
	return nil
}

func (s *Service) RefreshMapping(ctx context.Context) error {
	m, err := s.Store.LoadMapping(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.mapping, s.warned = m, map[string]bool{}
	s.mu.Unlock()
	return nil
}

func (s *Service) resolve(mac, machineID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mapping.Resolve(mac, machineID)
}

func (s *Service) warnUnmapped(mac, machineID string) {
	key := mac + "|" + machineID
	s.mu.Lock()
	first := !s.warned[key]
	s.warned[key] = true
	s.mu.Unlock()
	if first {
		s.Log.Warn("message from an unmapped device kept raw only; add a row to machine_id_mapping",
			"mac", mac, "machine_id", machineID)
	}
}

// HandleData processes one message of the Data topic.
func (s *Service) HandleData(ctx context.Context, topic string, payload []byte) error {
	r, err := ParseData(payload)
	if err != nil {
		return err
	}
	received := s.now().UTC()
	machine := s.resolve(r.MAC, r.MachineID)
	if err := s.Store.InsertRaw(ctx, RawRow{
		Topic: topic, ObservedAt: r.ObservedAt, ReceivedAt: received, MAC: r.MAC, MachineID: r.MachineID,
		MachineCode: machine, State: r.State, Payload: payload,
	}); err != nil {
		return fmt.Errorf("store raw Data: %w", err)
	}
	if machine == "" {
		s.warnUnmapped(r.MAC, r.MachineID)
		return nil
	}
	at := r.ObservedAt
	if skew := received.Sub(at); skew > MaxClockSkew || skew < -MaxClockSkew {
		s.Log.Warn("device clock off; using receive time", "machine", machine, "skew", skew.Round(time.Second).String())
		at = received
	}
	change, ok := s.Tracker.Observe(machine, r.State, at)
	if !ok {
		return nil // out of order; the raw row is kept
	}
	return s.Store.WriteChange(ctx, change, at)
}

// HandleEvent processes one message of the Event topic. Events are stored raw
// with their cause; they do not move intervals, because the Data heartbeat is
// the one source of state.
func (s *Service) HandleEvent(ctx context.Context, topic string, payload []byte) error {
	e, err := ParseEvent(payload)
	if err != nil {
		return err
	}
	machine := s.resolve(e.MAC, e.MachineID)
	if err := s.Store.InsertRaw(ctx, RawRow{
		Topic: topic, ObservedAt: e.ObservedAt, ReceivedAt: s.now().UTC(), MAC: e.MAC, MachineID: e.MachineID,
		MachineCode: machine, Cause: e.Cause, Event: e.Event, Payload: payload,
	}); err != nil {
		return fmt.Errorf("store raw Event: %w", err)
	}
	if machine == "" {
		s.warnUnmapped(e.MAC, e.MachineID)
	}
	return nil
}

// RunWatchdog marks silent machines UNKNOWN until ctx ends.
func (s *Service) RunWatchdog(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for _, c := range s.Tracker.Sweep(s.now().UTC()) {
			if err := s.Store.WriteChange(ctx, c, s.now()); err != nil {
				s.Log.Error("write UNKNOWN interval", "error", err)
			}
		}
	}
}
