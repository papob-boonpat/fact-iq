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

	// writeMu orders every change of the Tracker with its database write, so a
	// failed write can be rolled back without losing a concurrent watchdog change.
	writeMu sync.Mutex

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
	if s.warned == nil {
		s.warned = map[string]bool{}
	}
	first := !s.warned[key]
	s.warned[key] = true
	s.mu.Unlock()
	if first {
		s.Log.Warn("message from an unmapped device kept raw only; add a row to machine_id_mapping",
			"mac", mac, "machine_id", machineID)
	}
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
		s.sweep(ctx)
	}
}

func (s *Service) sweep(ctx context.Context) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	saved := s.Tracker.Export()
	for _, c := range s.Tracker.Sweep(s.now().UTC()) {
		if err := s.Store.WriteChange(ctx, c, s.now()); err != nil {
			s.Tracker.Import(saved) // retried at the next sweep
			s.Log.Error("write UNKNOWN interval", "error", err)
			return
		}
	}
}
