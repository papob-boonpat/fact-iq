// Package staging maintains the Layer 1 raw mirror of TodayERP.
package staging

import (
	"context"

	"factiq/internal/erp"
)

// Mirror guards against a faulty ERP response wiping data: when a successful,
// complete fetch would delete more than both limits, nothing is deleted and
// Outcome.DeletionHeld is set for an administrator. Fallback-key rows do not
// count towards the limits.
const (
	MaxDeleteRatio = 0.5
	MaxDeleteRows  = 20
)

// MachineDay identifies Layer 2/3 output that must be recalculated.
type MachineDay struct {
	MachineCode string
	Date        string // YYYY-MM-DD, Asia/Bangkok
}

// Outcome reports what one reconciliation changed.
type Outcome struct {
	Upserted     int
	Changed      int
	SoftDeleted  int
	DeletionHeld bool
	// DirtyDays covers both the old and new machine/date of changed sessions,
	// and the following date when a session crosses midnight.
	DirtyDays []MachineDay
	// DirtyLots are lots whose session, plan or QC rows changed; every machine
	// day that produced them must be recalculated (shares are lot-wide).
	DirtyLots []string
}

// Scope says how far a fetch can be trusted.
type Scope struct {
	RunID int64
	// Complete is true only when every page of the query was read. Soft-delete
	// runs only then.
	Complete bool
}

// Store writes raw rows. Each method is one transaction that upserts, then
// soft-deletes rows of exactly the queried scope that were not seen, then
// enqueues the dirty days. Rows repeating one erp_row_id inside a batch
// (pagination overlap) are collapsed first; rows with different ids never are.
type Store interface {
	ApplyWorkSessions(ctx context.Context, s Scope, machineCode string, r erp.DateRange, rows []erp.WorkSession) (Outcome, error)
	ApplyDailyPlans(ctx context.Context, s Scope, jobNo string, rows []erp.DailyPlan) (Outcome, error)
	ApplyQualityResults(ctx context.Context, s Scope, lotNo string, rows []erp.QualityResult) (Outcome, error)
}
