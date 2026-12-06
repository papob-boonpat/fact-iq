package syncer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"factiq/internal/erp"
	"factiq/internal/erp/client"
	"factiq/internal/erp/pool"
	"factiq/internal/erp/staging"
)

// Syncer implements Pipeline over the ERP client and the staging store.
type Syncer struct {
	API     client.API
	Staging staging.Store
	State   State
	Lock    Locker
	Workers int // plan and QC fetches in parallel; clamped to 5..10
	// QCWindowDays is how far back lots still waiting for QC are re-queried
	// (ERP_QC_WINDOW_DAYS).
	QCWindowDays int
	Now          func() time.Time
	Log          *slog.Logger
}

var _ Pipeline = (*Syncer)(nil)

func (s *Syncer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Syncer) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

// Sync reads one machine and date range, one month at a time, under the writer
// lock. Sessions come first; then plans (per job) and QC (per lot) for those
// sessions' lots plus lots still waiting for QC. The days are marked synced
// only when every fetch of the range succeeded.
func (s *Syncer) Sync(ctx context.Context, t Trigger, machineCode string, r erp.DateRange) (Report, error) {
	started := s.now()
	runID, err := s.State.StartRun(ctx, t, machineCode, r)
	if err != nil {
		return Report{}, fmt.Errorf("start run: %w", err)
	}
	var rep Report
	runErr := s.syncRange(ctx, runID, machineCode, r, &rep)
	if runErr == nil && rep.FailedLots == 0 {
		runErr = s.State.MarkSynced(ctx, machineCode, r, runID, started)
	}
	// The caller's context may be cancelled; the run must still be closed.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if ferr := s.State.FinishRun(fctx, runID, rep, runErr); ferr != nil {
		s.log().Error("finish sync run", "run_id", runID, "error", ferr)
	}
	if runErr == nil && rep.FailedLots > 0 {
		return rep, fmt.Errorf("%d lot queries failed; days not marked synced", rep.FailedLots)
	}
	return rep, runErr
}

func (s *Syncer) syncRange(ctx context.Context, runID int64, machineCode string, r erp.DateRange, rep *Report) error {
	chunks := MonthChunks(r)
	for i, chunk := range chunks {
		pending := []string(nil)
		if i == len(chunks)-1 && s.QCWindowDays > 0 {
			since := s.now().AddDate(0, 0, -s.QCWindowDays)
			var err error
			if pending, err = s.State.PendingQCLots(ctx, since); err != nil {
				return fmt.Errorf("pending QC lots: %w", err)
			}
		}
		if err := s.syncChunk(ctx, runID, machineCode, chunk, pending, rep); err != nil {
			return err
		}
	}
	return nil
}

func (s *Syncer) syncChunk(ctx context.Context, runID int64, machineCode string, chunk erp.DateRange, pending []string, rep *Report) error {
	unlock, err := s.Lock.Lock(ctx)
	if err != nil {
		return fmt.Errorf("writer lock: %w", err)
	}
	defer unlock()

	sessions, ferr := s.API.WorkSessions(ctx, machineCode, chunk)
	complete := ferr == nil
	if ferr != nil && !errors.Is(ferr, client.ErrIncomplete) {
		return fmt.Errorf("work sessions: %w", ferr)
	}
	out, err := s.Staging.ApplyWorkSessions(ctx, staging.Scope{RunID: runID, Complete: complete}, machineCode, chunk, sessions)
	if err != nil {
		return fmt.Errorf("apply work sessions: %w", err)
	}
	rep.Sessions += len(sessions)
	rep.add(out)
	if ferr != nil {
		return fmt.Errorf("work sessions: %w", ferr) // upserted, never soft-deleted
	}

	var jobs, lots []string
	for _, w := range sessions {
		if w.JobNo.V != nil {
			jobs = append(jobs, *w.JobNo.V)
		}
		if w.LotNo.V != nil {
			lots = append(lots, *w.LotNo.V)
		}
	}
	lots = unique(append(lots, pending...))
	jobs = unique(jobs)
	rep.Lots += len(lots)

	scope := staging.Scope{RunID: runID, Complete: true}
	for _, res := range pool.Run(ctx, s.Workers, jobs, func(ctx context.Context, job string) (staging.Outcome, error) {
		rows, err := s.API.DailyPlans(ctx, job)
		if err != nil {
			return staging.Outcome{}, err
		}
		return s.Staging.ApplyDailyPlans(ctx, scope, job, rows)
	}) {
		s.tally(rep, "plans", res.Job, res.Value, res.Err)
	}
	for _, res := range pool.Run(ctx, s.Workers, lots, func(ctx context.Context, lot string) (staging.Outcome, error) {
		rows, err := s.API.QualityResults(ctx, lot)
		if err != nil {
			return staging.Outcome{}, err
		}
		return s.Staging.ApplyQualityResults(ctx, scope, lot, rows)
	}) {
		s.tally(rep, "quality", res.Job, res.Value, res.Err)
	}
	return ctx.Err()
}

// tally counts a lot or job query; one failure never stops the others.
func (s *Syncer) tally(rep *Report, what, key string, out staging.Outcome, err error) {
	if err != nil {
		rep.FailedLots++
		s.log().Warn("erp query failed", "kind", what, "key", key, "error", err)
		return
	}
	rep.add(out)
}

func (r *Report) add(o staging.Outcome) {
	r.Upserted += o.Upserted
	r.SoftDeleted += o.SoftDeleted
	if o.DeletionHeld {
		r.DeletionsHeld++
	}
}

func unique(in []string) []string {
	slices.Sort(in)
	return slices.Compact(in)
}
