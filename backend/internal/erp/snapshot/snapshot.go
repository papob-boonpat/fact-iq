// Package snapshot builds Layer 3: daily numerators and denominators for
// machines and operators. It stores no percentages.
package snapshot

import (
	"context"
	"time"

	"factiq/internal/domain"
	"factiq/internal/erp/reconcile"
	"factiq/internal/erp/staging"
)

// CalcVersion is stored on every row; bump it to find rows needing a rebuild.
const CalcVersion = 2 // 2: break, off, minor-stop and breakdown minutes added

type DayQCState string

const (
	DayComplete   DayQCState = "COMPLETE"
	DayPartial    DayQCState = "PARTIAL"
	DayPending    DayQCState = "PENDING_QC"
	DayOutOfRange DayQCState = "OUT_OF_RANGE"
	DayNoOutput   DayQCState = "NO_OUTPUT"
)

type TelemetryState string

const (
	TelemetryComplete TelemetryState = "COMPLETE"
	TelemetryPartial  TelemetryState = "PARTIAL"
	TelemetryNone     TelemetryState = "NONE"
)

// Calendar is the planned time of a machine day, from machine_calendar or the
// shift template. PlannedMin is net of BreakMin. A day without sessions or a
// calendar row has no planned time.
type Calendar struct {
	PlannedMin, OTMin, BreakMin float64
}

// MachineDay is one row of daily_machine_oee_snapshots.
type MachineDay struct {
	Day                     staging.MachineDay
	Calendar                Calendar
	Timeline                reconcile.Timeline
	TotalQty                int64
	IdealMin, RatedRunMin   float64
	UnratedQty              int64
	FeedQty, GoodQty, NGQty *int64
	QCCoveredQty            int64
	QCState                 DayQCState
	Telemetry               TelemetryState
	SessionCount            int
	UnclosedCount           int
}

// DailyRecord adapts a snapshot row to the existing internal/oee calculations.
// Only a COMPLETE day offers a Q result. A day without telemetry contributes no
// time to A and P. P divides IdealMin by RatedRunMin, so output without a
// standard cycle time does not lower it.
func (m MachineDay) DailyRecord() domain.DailyRecord {
	r := domain.DailyRecord{
		Date:    m.Day.Date,
		MCCode:  m.Day.MachineCode,
		Qty:     int(m.TotalQty),
		QStatus: domain.QCStatusPending,
	}
	if len(m.Day.Date) >= 7 {
		r.Month = m.Day.Date[:7]
	}
	if m.Telemetry != TelemetryNone {
		r.PlannedMin, r.OTMin = m.Calendar.PlannedMin, m.Calendar.OTMin
		r.ERPMin, r.RunMin, r.StopMin = m.Timeline.ERPMin, m.Timeline.RunMin, m.Timeline.StopMin
		r.MinorStopMin, r.BreakdownMin, r.EventBreakMin = m.Timeline.MinorStopMin, m.Timeline.BreakdownMin, m.Timeline.BreakMin
		r.IdealMin = m.IdealMin
		rated := m.RatedRunMin
		r.RatedRunMin = &rated
	}
	covered := int(m.QCCoveredQty)
	r.QCCoveredQty = &covered
	switch m.QCState {
	case DayComplete:
		if m.FeedQty != nil && m.NGQty != nil {
			r.QStatus = domain.QCStatusComplete
			r.QCReadyQty, r.DefectQty = int(*m.FeedQty), int(*m.NGQty)
		}
	case DayOutOfRange:
		r.QStatus = domain.QCStatusOutOfRange
	}
	return r
}

// OperatorKey is the grain of daily_operator_snapshots. Efficiency is never
// averaged across parts.
type OperatorKey struct {
	Date, EmployeeID, PartNo, ProcessName, MachineCode string
}

// QualityTally is a feed/defect pair; nil pointers mean no QC result.
type QualityTally struct {
	LotCount       int
	FeedQty, NGQty *float64
}

// Operator is one row of daily_operator_snapshots. U04 mode (A) reads Solo;
// mode (B) reads Solo plus SharedEstimate and must be labelled "ประมาณการ".
type Operator struct {
	Key                    OperatorKey
	EmployeeName           string
	SessionCount, LotCount int
	WorkMin, RatedWorkMin  float64
	TotalQty, RatedQty     int64
	IdealMin               float64
	Solo, SharedEstimate   QualityTally
	PendingQCQty           int64
}

type Calculator interface {
	Machine(res reconcile.Result, cal Calendar) MachineDay
	Operators(res reconcile.Result) []Operator
}

type Calendars interface {
	Calendar(ctx context.Context, day staging.MachineDay, timeline reconcile.Timeline) (Calendar, error)
}

type Store interface {
	// Replace upserts the machine row and swaps all operator rows of the day in
	// one transaction, so removed sessions leave nothing behind.
	Replace(ctx context.Context, machine MachineDay, operators []Operator) error
}

// Task is a claimed recompute_queue entry.
type Task struct {
	Day        staging.MachineDay
	Generation int64
}

type Queue interface {
	// Claim uses FOR UPDATE SKIP LOCKED; stale claims become claimable again.
	Claim(ctx context.Context, limit int) ([]Task, error)
	// Done removes the entry only if its generation is unchanged, so a change
	// that arrived during the calculation is processed again.
	Done(ctx context.Context, t Task) error
	Fail(ctx context.Context, t Task, cause error) error
}

type Reconciler interface {
	Reconcile(ctx context.Context, day staging.MachineDay) (reconcile.Result, error)
}

// Processor drains the dirty queue: Layer 2, then Layer 3, per machine day.
type Processor struct {
	Queue      Queue
	Reconciler Reconciler
	Calendars  Calendars
	Calculator Calculator
	Store      Store
}

// ProcessBatch handles up to limit days and reports how many it claimed.
func (p *Processor) ProcessBatch(ctx context.Context, limit int) (int, error) {
	tasks, err := p.Queue.Claim(ctx, limit)
	if err != nil {
		return 0, err
	}
	for _, t := range tasks {
		if err := p.process(ctx, t.Day); err != nil {
			if ferr := p.Queue.Fail(ctx, t, err); ferr != nil {
				return len(tasks), ferr
			}
			continue
		}
		if err := p.Queue.Done(ctx, t); err != nil {
			return len(tasks), err
		}
	}
	return len(tasks), nil
}

func (p *Processor) process(ctx context.Context, day staging.MachineDay) error {
	res, err := p.Reconciler.Reconcile(ctx, day)
	if err != nil {
		return err
	}
	cal, err := p.Calendars.Calendar(ctx, day, res.Timeline)
	if err != nil {
		return err
	}
	return p.Store.Replace(ctx, p.Calculator.Machine(res, cal), p.Calculator.Operators(res))
}

// Run drains the dirty queue until ctx ends: batches back to back while there
// is work, otherwise it waits for wake or the poll interval.
func (p *Processor) Run(ctx context.Context, poll time.Duration, wake <-chan struct{}, onError func(error)) {
	for ctx.Err() == nil {
		n, err := p.ProcessBatch(ctx, 20)
		if err != nil && ctx.Err() == nil && onError != nil {
			onError(err)
		}
		if n > 0 && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-wake:
		case <-time.After(poll):
		}
	}
}
