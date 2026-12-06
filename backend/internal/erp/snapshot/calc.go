package snapshot

import (
	"cmp"
	"slices"
	"strings"

	"factiq/internal/erp/reconcile"
)

// Calc implements Calculator. It stores sums only; rates are computed on read.
type Calc struct{}

// Machine rolls the lots of one machine day into the daily_machine_oee row.
func (Calc) Machine(res reconcile.Result, cal Calendar) MachineDay {
	m := MachineDay{Day: res.Day, Calendar: cal, Timeline: res.Timeline}

	var rated, covered int64
	var feed, ng int64
	var haveQC, anyPending, anyOut bool
	for _, lot := range res.Lots {
		var qty int64
		if lot.FinishQty != nil {
			qty = *lot.FinishQty
		}
		m.TotalQty += qty
		rated += lot.RatedQty
		m.SessionCount += lot.SessionCount
		m.UnclosedCount += lot.UnclosedCount
		m.RatedRunMin += lot.RatedRunMin
		if lot.IdealMin != nil {
			m.IdealMin += *lot.IdealMin
		}
		if lot.FeedQty != nil && lot.NGQty != nil {
			haveQC = true
			feed += *lot.FeedQty
			ng += *lot.NGQty
			covered += qty
			continue
		}
		if lot.State == reconcile.QCOutOfRange {
			anyOut = true
		} else {
			anyPending = true
		}
	}
	m.UnratedQty = m.TotalQty - rated
	m.QCCoveredQty = covered
	if haveQC {
		good := feed - ng
		m.FeedQty, m.NGQty, m.GoodQty = &feed, &ng, &good
	}
	switch {
	case m.TotalQty == 0:
		m.QCState = DayNoOutput
	case covered >= m.TotalQty && !anyPending && !anyOut:
		m.QCState = DayComplete
	case covered > 0:
		m.QCState = DayPartial
	case anyPending:
		m.QCState = DayPending
	default:
		m.QCState = DayOutOfRange
	}

	t := res.Timeline
	switch {
	case t.ERPMin == 0 && t.RunOutsideERPMin == 0:
		m.Telemetry = TelemetryNone
	case t.ERPMin > 0 && t.UnknownMin >= t.ERPMin:
		m.Telemetry = TelemetryNone
	case t.UnknownMin > 0:
		m.Telemetry = TelemetryPartial
	default:
		m.Telemetry = TelemetryComplete
	}
	return m
}

// Operators rolls the lots into one row per (operator, part, process, machine).
// Mode (A) sums lots with a single operator; mode (B) adds an estimate for the
// shared ones. Pieces and minutes are never mixed across parts.
func (Calc) Operators(res reconcile.Result) []Operator {
	rows := map[OperatorKey]*Operator{}
	for _, lot := range res.Lots {
		for _, op := range lot.Operators {
			key := OperatorKey{
				Date: res.Day.Date, EmployeeID: op.EmployeeID,
				PartNo: lot.Key.PartNo, ProcessName: lot.Key.ProcessName, MachineCode: res.Day.MachineCode,
			}
			row := rows[key]
			if row == nil {
				row = &Operator{Key: key, EmployeeName: op.EmployeeName}
				rows[key] = row
			}
			row.SessionCount += op.SessionCount
			row.LotCount++
			row.WorkMin += op.WorkMin
			row.RatedWorkMin += op.RatedWorkMin
			row.RatedQty += op.RatedQty
			var qty int64
			if op.FinishQty != nil {
				qty = *op.FinishQty
			}
			row.TotalQty += qty
			if op.IdealMin != nil {
				row.IdealMin += *op.IdealMin
			}
			if op.AllocFeedQty == nil || op.AllocNGQty == nil {
				row.PendingQCQty += qty
				continue
			}
			tally := &row.SharedEstimate
			if op.Solo {
				tally = &row.Solo
			}
			tally.LotCount++
			tally.FeedQty = addFloat(tally.FeedQty, *op.AllocFeedQty)
			tally.NGQty = addFloat(tally.NGQty, *op.AllocNGQty)
		}
	}
	out := make([]Operator, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b Operator) int {
		return cmp.Or(strings.Compare(a.Key.EmployeeID, b.Key.EmployeeID),
			strings.Compare(a.Key.PartNo, b.Key.PartNo), strings.Compare(a.Key.ProcessName, b.Key.ProcessName))
	})
	return out
}

func addFloat(sum *float64, v float64) *float64 {
	if sum == nil {
		return &v
	}
	x := *sum + v
	return &x
}
