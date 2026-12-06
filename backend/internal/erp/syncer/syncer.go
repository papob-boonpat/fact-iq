// Package syncer orchestrates when and what to fetch from TodayERP.
package syncer

import (
	"context"
	"time"

	"factiq/internal/erp"
)

type Trigger string

const (
	TriggerBackfill  Trigger = "BACKFILL"
	TriggerScheduled Trigger = "SCHEDULED"
	TriggerRecovery  Trigger = "RECOVERY"
	TriggerManual    Trigger = "MANUAL"
	TriggerOnDemand  Trigger = "ON_DEMAND"
)

const (
	// SessionLookback is re-read before the last successful sync.
	SessionLookback = 7
	// DefaultSchedule is the three daily runs, Asia/Bangkok.
	DefaultSchedule = "06:30,14:30,22:30"
)

// Checkpoint is one erp_sync_state row.
type Checkpoint struct {
	MachineCode       string
	BackfillFrom      *time.Time
	BackfillNextMonth *time.Time
	BackfillDoneAt    *time.Time
	LastSuccessAt     *time.Time
}

type State interface {
	TargetMachines(ctx context.Context) ([]string, error)
	Checkpoint(ctx context.Context, machineCode string) (Checkpoint, error)
	StartRun(ctx context.Context, t Trigger, machineCode string, r erp.DateRange) (int64, error)
	FinishRun(ctx context.Context, runID int64, report Report, cause error) error
	// AdvanceBackfill and MarkSynced are called only after a whole chunk, work
	// sessions and every lot query, succeeded.
	AdvanceBackfill(ctx context.Context, machineCode string, nextMonth time.Time, done bool) error
	MarkSynced(ctx context.Context, machineCode string, r erp.DateRange, runID int64, runStartedAt time.Time) error
	PendingQCLots(ctx context.Context, since time.Time) ([]string, error)
}

// Locker serialises writers, so an older response can never soft-delete rows a
// newer one just wrote. Hold it for one chunk, never for a whole backfill.
// Implement with a PostgreSQL advisory lock.
type Locker interface {
	Lock(ctx context.Context) (unlock func(), err error)
}

// Request is a queued manual or on-demand sync.
type Request struct {
	ID          int64
	Trigger     Trigger
	MachineCode string
	Range       erp.DateRange
}

type Requests interface {
	// Next claims the oldest queued request, on-demand before manual.
	Next(ctx context.Context) (*Request, error)
	Complete(ctx context.Context, id int64, cause error) error
}

type Report struct {
	Sessions, Lots, FailedLots, Upserted, SoftDeleted int
	DeletionsHeld                                     int
}

// Pipeline runs the two-step fetch for one machine and one date range:
// sessions, then plans and QC for the union of their lots and the pending ones.
type Pipeline interface {
	Sync(ctx context.Context, t Trigger, machineCode string, r erp.DateRange) (Report, error)
}

// MonthChunks splits an inclusive range at Bangkok month boundaries.
func MonthChunks(r erp.DateRange) []erp.DateRange {
	day := func(t time.Time) time.Time {
		y, m, d := t.In(erp.Bangkok).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, erp.Bangkok)
	}
	var chunks []erp.DateRange
	from, to := day(r.From), day(r.To)
	for !from.After(to) {
		next := time.Date(from.Year(), from.Month()+1, 1, 0, 0, 0, 0, erp.Bangkok)
		end := next.AddDate(0, 0, -1)
		if end.After(to) {
			end = to
		}
		chunks = append(chunks, erp.DateRange{From: from, To: end})
		from = next
	}
	return chunks
}

// RecoveryRange is what a scheduled or restart run must read: from
// SessionLookback days before the last success up to today.
func RecoveryRange(lastSuccess, now time.Time) erp.DateRange {
	return erp.DateRange{From: lastSuccess.In(erp.Bangkok).AddDate(0, 0, -SessionLookback), To: now.In(erp.Bangkok)}
}
