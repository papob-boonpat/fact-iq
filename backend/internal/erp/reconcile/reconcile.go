// Package reconcile builds Layer 2: audit issues, lot quality and consolidated
// production lots. Calculators are pure; Store does the I/O.
package reconcile

import (
	"context"
	"time"

	"factiq/internal/domain"
	"factiq/internal/erp/staging"
)

// QCState is the stored QC status code of a lot.
type QCState string

const (
	QCComplete   QCState = "COMPLETE"
	QCPending    QCState = "PENDING_QC"
	QCOutOfRange QCState = "OUT_OF_RANGE" // no QC after PendingLookback
)

// Bangkok is the business time zone. Thailand has no daylight saving, so a
// fixed offset is exact and needs no tzdata in the container.
var Bangkok = time.FixedZone("Asia/Bangkok", 7*60*60)

// DateOf is the Asia/Bangkok business date (YYYY-MM-DD) of t.
func DateOf(t time.Time) string { return t.In(Bangkok).Format(time.DateOnly) }

// PendingLookback is how long a lot without QC results keeps being re-queried
// (ERP_QC_WINDOW_DAYS, default 90). The worker sets it once at startup.
var PendingLookback = 90 * 24 * time.Hour

// Label maps the stored code to the API contract.
func (s QCState) Label() domain.QCStatus {
	switch s {
	case QCComplete:
		return domain.QCStatusComplete
	case QCOutOfRange:
		return domain.QCStatusOutOfRange
	default:
		return domain.QCStatusPending
	}
}

type LotKey struct {
	LotNo, PartNo, ProcessName string
}

// Session is a non-deleted raw work session.
type Session struct {
	RowID        string
	Key          LotKey
	MachineCode  string
	EmployeeID   string
	EmployeeName string
	StartedAt    time.Time
	EndedAt      *time.Time
	FinishQty    *int64
	Note         *string
}

type Plan struct {
	RowID, JobNo, MachineCode, PartNo, ProcessName string
	PlanDate                                       *time.Time
	PlannedQty                                     *int64
	StdCTMin                                       *float64
}

type Interval struct {
	Start, End time.Time // half open: [Start, End)
}

type StateInterval struct {
	Interval
	// State is RUN, IDLE, MINOR_STOP, BREAKDOWN, PLANNED_BREAK, OFF or UNKNOWN;
	// the legacy STOP counts as stop time.
	State string
}

// PartStandard is one row of core.part_standards.
type PartStandard struct {
	PartNo, ProcessName, MachineCode string // MachineCode "" applies to any machine
	ValidFrom                        string // YYYY-MM-DD
	StdCTMin                         float64
}

// Issue is one A01 finding, pointing at the ERP row to fix.
type Issue struct {
	Type          domain.IssueType
	SourceTable   string
	RowID         string
	RelatedRowIDs []string
	LotNo         string
	MachineCode   string
	EmployeeID    string
	EmployeeName  string
	StartedAt     *time.Time
	Detail        string
}

// Rule detects one kind of anomaly. Rules are independent of each other.
//
//	NO_OUT_TIME  ended_at missing and started before today (Bangkok), or a
//	             session longer than the configured maximum
//	OVERLAP_MC   two sessions on one machine with intersecting [start, end);
//	             touching ends do not overlap
//	NO_QTY_NOTE  closed session with finish_qty 0 (or missing) and no note
//	DUP_JOB      a job_no on more than one plan row; every such row is listed
//	NO_MC        plan row without a machine code
type Rule interface {
	Type() domain.IssueType
	Detect(now time.Time, scope Input) []Issue
}

// Input is everything read for one recalculation of a machine day.
type Input struct {
	Day staging.MachineDay
	// MachineSessions are this machine's sessions of the day and its
	// neighbours. Only these feed the rules and the time merge.
	MachineSessions []Session
	// LotSessions are all sessions, on any machine or date, of every lot in
	// MachineSessions (those included). They feed quality allocation.
	LotSessions []Session
	// Plans are all plan rows of those lots.
	Plans []Plan
	// PartStandards are the standard cycle times of the parts in LotSessions,
	// valid on or before the day.
	PartStandards []PartStandard
	States        []StateInterval // this machine only
}

// LotQuality is one row of lot_quality_summaries.
type LotQuality struct {
	Key          LotKey
	State        QCState
	FeedQty      *int64 // MAX over rows, counted once
	NGQty        *int64 // SUM over rows; nil unless State is QCComplete
	DefectRows   int
	MainDefect   *string
	FeedConflict bool
	NGIncomplete bool
	NGOverFeed   bool // more defects than inspected pieces; not COMPLETE
}

// TimeShare is the machine time attributed to one lot on one production date.
type TimeShare struct {
	ProductionDate string
	Key            LotKey
	ERPMin         float64
	RunMin         float64
}

// Timeline is the merged machine time of one production date. Overlapping
// sessions are unioned, so no minute is counted twice:
// ERPMin = RunMin + StopMin + BreakMin + OffMin + UnknownMin. StopMin is the
// unplanned stop time (IDLE + MINOR_STOP + BREAKDOWN, and legacy STOP);
// MinorStopMin and BreakdownMin are its parts, kept for the Pareto and R01.
// BreakMin is the PLANNED_BREAK event state, not the calendar break.
type Timeline struct {
	ERPMin, RunMin, StopMin, UnknownMin float64
	MinorStopMin, BreakdownMin          float64
	BreakMin, OffMin                    float64
	RunOutsideERPMin                    float64
	PerLot                              []TimeShare // sums to ERPMin and RunMin
}

type IntervalEngine interface {
	// Merge sweeps one machine's sessions across day boundaries. A minute
	// covered by several sessions belongs to the production date of the one
	// that started first, and is split equally between their distinct lots.
	// Unclosed sessions contribute no time.
	Merge(date string, sessions []Session, states []StateInterval) Timeline
}

type OperatorShare struct {
	EmployeeID, EmployeeName string
	SessionCount             int
	WorkMin, RatedWorkMin    float64 // the operator's own intervals, unioned
	FinishQty                *int64
	RatedQty                 int64
	IdealMin                 *float64
	Solo                     bool
	QCShare                  *float64
	AllocFeedQty, AllocNGQty *float64
}

// ProductionLot is one row of production_lots with its operator breakdown.
type ProductionLot struct {
	ProductionDate string
	MachineCode    string
	Key            LotKey
	PlannedQty     *int64
	PlanStatus     string // OK, MISSING or DUPLICATE_JOB
	SessionCount   int
	UnclosedCount  int
	FinishQty      *int64
	RatedQty       int64 // output of closed sessions of a lot that has a standard
	Time           TimeShare
	RatedRunMin    float64
	StdCTMin       *float64
	IdealMin       *float64
	State          QCState
	QCShare        *float64
	FeedQty, NGQty *int64
	FirstStartedAt time.Time
	LastEndedAt    *time.Time
	Operators      []OperatorShare
}

// Standards resolves the standard cycle time, preferring the most specific
// part_standards entry valid on date, then the plan row's own value.
type Standards interface {
	StdCTMin(entries []PartStandard, key LotKey, machineCode, date string, plans []Plan) *float64
}

type LotConsolidator interface {
	// Build produces the lots of one machine day. QC quantities are allocated to
	// (date, machine) by share of the lot's total finish_qty, with largest
	// remainder rounding so the shares add back to the lot totals.
	Build(in Input, quality []LotQuality, timeline Timeline, standards Standards) []ProductionLot
}

// Result replaces the Layer 2 content of one machine day.
type Result struct {
	Day      staging.MachineDay
	Quality  []LotQuality
	Timeline Timeline
	Lots     []ProductionLot
	Issues   []Issue
}

type Store interface {
	Load(ctx context.Context, day staging.MachineDay) (Input, error)
	// RefreshQuality rewrites lot_quality_summaries for lotNos from Layer 1
	// (UpsertLotQualitySQL, the only implementation of the quality rules) and
	// returns the rows. A group without defect rows is pending, never zero.
	RefreshQuality(ctx context.Context, now time.Time, lotNos []string) ([]LotQuality, error)
	// Save upserts issues, marks issues in scope that were not
	// detected again (including those of soft-deleted rows) as RESOLVED, and
	// replaces the day's production lots.
	Save(ctx context.Context, res Result) error
}

type Engine struct {
	Store     Store
	Rules     []Rule
	Intervals IntervalEngine
	Lots      LotConsolidator
	Standards Standards
	Now       func() time.Time
}

// Reconcile recalculates Layer 2 for one machine day. It is idempotent.
func (e *Engine) Reconcile(ctx context.Context, day staging.MachineDay) (Result, error) {
	in, err := e.Store.Load(ctx, day)
	if err != nil {
		return Result{}, err
	}
	now := e.Now()
	res := Result{Day: day}
	for _, rule := range e.Rules {
		res.Issues = append(res.Issues, rule.Detect(now, in)...)
	}
	if res.Quality, err = e.Store.RefreshQuality(ctx, now, lotNumbers(in.MachineSessions)); err != nil {
		return Result{}, err
	}
	res.Timeline = e.Intervals.Merge(day.Date, in.MachineSessions, in.States)
	res.Lots = e.Lots.Build(in, res.Quality, res.Timeline, e.Standards)
	return res, e.Store.Save(ctx, res)
}

func lotNumbers(sessions []Session) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range sessions {
		if n := s.Key.LotNo; n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}
