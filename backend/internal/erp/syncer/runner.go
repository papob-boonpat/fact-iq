package syncer

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"factiq/internal/erp"
)

// Runner schedules the pipeline: backfill and recovery at startup, the daily
// slots, and queued manual and on-demand requests. One goroutine runs it; the
// Pipeline serialises writers anyway.
type Runner struct {
	State    State
	Requests Requests
	Pipeline Pipeline
	// Schedule is the daily slots as offsets from midnight, Asia/Bangkok.
	Schedule []time.Duration
	// BackfillStart is the first month read when a machine has no backfill_from;
	// zero means the first day of the month three months ago.
	BackfillStart time.Time
	// Wake signals a queued request (LISTEN/NOTIFY); Poll is the fallback.
	Wake <-chan struct{}
	Poll time.Duration
	Now  func() time.Time
	Log  *slog.Logger
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Runner) log() *slog.Logger {
	if r.Log != nil {
		return r.Log
	}
	return slog.Default()
}

// Run blocks until ctx ends.
func (r *Runner) Run(ctx context.Context) {
	r.startup(ctx)
	poll := r.Poll
	if poll <= 0 {
		poll = 30 * time.Second
	}
	for ctx.Err() == nil {
		next := NextSlot(r.now(), r.Schedule)
		timer := time.NewTimer(time.Until(next))
		wait := true
		for wait && ctx.Err() == nil {
			select {
			case <-ctx.Done():
			case <-timer.C:
				r.scheduled(ctx)
				wait = false
			case <-r.Wake:
				r.drainRequests(ctx)
			case <-time.After(poll):
				r.drainRequests(ctx)
			}
		}
		timer.Stop()
	}
}

// startup finishes unfinished backfills, then catches up on a missed slot.
func (r *Runner) startup(ctx context.Context) {
	machines, err := r.State.TargetMachines(ctx)
	if err != nil {
		r.log().Error("list target machines", "error", err)
		return
	}
	now := r.now()
	for _, m := range machines {
		cp, err := r.State.Checkpoint(ctx, m)
		if err != nil {
			r.log().Error("read checkpoint", "machine", m, "error", err)
			continue
		}
		if cp.BackfillDoneAt == nil {
			r.backfill(ctx, m, cp)
		}
		if ctx.Err() != nil {
			return
		}
		if cp, err = r.State.Checkpoint(ctx, m); err == nil && missedSlot(cp.LastSuccessAt, now, r.Schedule) {
			r.syncRecent(ctx, TriggerRecovery, m, cp.LastSuccessAt)
		}
	}
	r.drainRequests(ctx)
}

// backfill reads whole months from the checkpoint up to the current one. The
// checkpoint moves only after a month fully succeeded, so a failure resumes there.
func (r *Runner) backfill(ctx context.Context, machine string, cp Checkpoint) {
	start := r.BackfillStart
	if cp.BackfillFrom != nil {
		start = *cp.BackfillFrom
	}
	if cp.BackfillNextMonth != nil {
		start = *cp.BackfillNextMonth
	}
	today := r.now().In(erp.Bangkok)
	if start.IsZero() {
		start = time.Date(today.Year(), today.Month()-3, 1, 0, 0, 0, 0, erp.Bangkok)
	}
	for _, chunk := range MonthChunks(erp.DateRange{From: start, To: today}) {
		if ctx.Err() != nil {
			return
		}
		if _, err := r.Pipeline.Sync(ctx, TriggerBackfill, machine, chunk); err != nil {
			r.log().Error("backfill month failed; will resume here", "machine", machine, "from", chunk.From.Format(time.DateOnly), "error", err)
			return
		}
		next := time.Date(chunk.To.Year(), chunk.To.Month()+1, 1, 0, 0, 0, 0, erp.Bangkok)
		done := !chunk.To.Before(time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, erp.Bangkok))
		if err := r.State.AdvanceBackfill(ctx, machine, next, done); err != nil {
			r.log().Error("advance backfill", "machine", machine, "error", err)
			return
		}
		r.drainRequests(ctx) // stay responsive during a long backfill
	}
}

func (r *Runner) scheduled(ctx context.Context) {
	machines, err := r.State.TargetMachines(ctx)
	if err != nil {
		r.log().Error("list target machines", "error", err)
		return
	}
	for _, m := range machines {
		cp, err := r.State.Checkpoint(ctx, m)
		if err != nil {
			r.log().Error("read checkpoint", "machine", m, "error", err)
			continue
		}
		r.syncRecent(ctx, TriggerScheduled, m, cp.LastSuccessAt)
	}
	r.drainRequests(ctx)
}

func (r *Runner) syncRecent(ctx context.Context, t Trigger, machine string, last *time.Time) {
	now := r.now()
	from := now.AddDate(0, 0, -SessionLookback)
	if last != nil {
		from = RecoveryRange(*last, now).From
	}
	rng := erp.DateRange{From: from, To: now}
	if rep, err := r.Pipeline.Sync(ctx, t, machine, rng); err != nil {
		r.log().Error("sync failed", "trigger", t, "machine", machine, "error", err)
	} else {
		r.log().Info("sync done", "trigger", t, "machine", machine, "upserted", rep.Upserted, "soft_deleted", rep.SoftDeleted, "held", rep.DeletionsHeld)
	}
}

// drainRequests serves queued requests, on-demand first, until none is left.
func (r *Runner) drainRequests(ctx context.Context) {
	for ctx.Err() == nil {
		req, err := r.Requests.Next(ctx)
		if err != nil {
			r.log().Error("claim sync request", "error", err)
			return
		}
		if req == nil {
			return
		}
		_, serr := r.Pipeline.Sync(ctx, req.Trigger, req.MachineCode, req.Range)
		if serr != nil {
			r.log().Error("requested sync failed", "request", req.ID, "error", serr)
		}
		if err := r.Requests.Complete(context.WithoutCancel(ctx), req.ID, serr); err != nil {
			r.log().Error("complete sync request", "request", req.ID, "error", errors.Join(err))
		}
	}
}

// NextSlot is the first schedule time after now, Asia/Bangkok.
func NextSlot(now time.Time, schedule []time.Duration) time.Time {
	local := now.In(erp.Bangkok)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, erp.Bangkok)
	for _, off := range schedule {
		if t := midnight.Add(off); t.After(now) {
			return t
		}
	}
	if len(schedule) == 0 {
		return now.Add(time.Hour)
	}
	return midnight.AddDate(0, 0, 1).Add(schedule[0])
}

// missedSlot reports whether a schedule slot passed since the last success. A
// machine that never had a successful run counts as missed, so it syncs at startup.
func missedSlot(last *time.Time, now time.Time, schedule []time.Duration) bool {
	if last == nil {
		return true
	}
	local := now.In(erp.Bangkok)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, erp.Bangkok)
	for d := 0; d < 2; d++ {
		for i := len(schedule) - 1; i >= 0; i-- {
			if t := midnight.AddDate(0, 0, -d).Add(schedule[i]); !t.After(now) {
				return last.Before(t)
			}
		}
	}
	return false
}
