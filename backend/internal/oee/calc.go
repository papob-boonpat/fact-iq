// Package oee implements the OEE and operator-rate calculations.
// All functions are pure: no I/O, no shared state.
package oee

import (
	"math"

	"factiq/internal/domain"
)

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// SafeDivPct computes (num / den) * 100, returning nil when den <= 0.
func SafeDivPct(num, den float64) *float64 {
	if den <= 0 {
		return nil
	}
	v := round2((num / den) * 100.0)
	return &v
}

// productPct multiplies percentages and returns a percentage, or nil if any
// factor is missing.
func productPct(round func(float64) float64, factors ...*float64) *float64 {
	v := 1.0
	for _, f := range factors {
		if f == nil {
			return nil
		}
		v *= *f / 100.0
	}
	v = round(v * 100.0)
	return &v
}

// ratedRun is the P denominator of a record: the rated run time when the record
// carries one, else the whole run time.
func ratedRun(r domain.DailyRecord) float64 {
	if r.RatedRunMin != nil {
		return *r.RatedRunMin
	}
	return r.RunMin
}

func hasQCResult(r domain.DailyRecord) bool {
	return r.QStatus == domain.QCStatusComplete && r.QCReadyQty > 0
}

// ComputeDaily derives A, P, Q, OEE and A×P from one raw daily record.
// While QC is pending (or QCReadyQty is 0) Quality and OEE are nil, but A×P is
// still computed.
func ComputeDaily(r domain.DailyRecord) domain.ComputedDailyOEE {
	avail := SafeDivPct(r.RunMin, r.PlannedMin+r.OTMin)
	perf := SafeDivPct(r.IdealMin, ratedRun(r))
	oeeAP := productPct(round2, avail, perf)

	var qCov float64
	if r.Qty > 0 {
		covered := r.QCReadyQty
		if r.QCCoveredQty != nil {
			covered = *r.QCCoveredQty
		}
		qCov = round2(float64(covered) / float64(r.Qty))
	}

	var qual, oee *float64
	if hasQCResult(r) {
		qual = SafeDivPct(float64(r.QCReadyQty-r.DefectQty), float64(r.QCReadyQty))
		// Deliberately multiplies the already-rounded A×P by Q.
		oee = productPct(round2, oeeAP, qual)
	}

	return domain.ComputedDailyOEE{
		Date:          r.Date,
		MCCode:        r.MCCode,
		PlannedMin:    r.PlannedMin,
		OTMin:         r.OTMin,
		ERPMin:        r.ERPMin,
		RunMin:        r.RunMin,
		StopMin:       r.StopMin,
		MinorStopMin:  r.MinorStopMin,
		BreakdownMin:  r.BreakdownMin,
		EventBreakMin: r.EventBreakMin,
		Qty:           r.Qty,
		IdealMin:      r.IdealMin,
		RatedRunMin:   ratedRun(r),
		Availability:  avail,
		Performance:   perf,
		Quality:       qual,
		QCoverage:     qCov,
		OEE:           oee,
		OEEAP:         oeeAP,
		QStatus:       r.QStatus,
	}
}

// Aggregate computes period rates as sum-of-numerators over
// sum-of-denominators, never as an average of daily percentages.
func Aggregate(records []domain.DailyRecord) domain.PeriodOEE {
	var out domain.PeriodOEE
	var sumRun, sumRated, sumPlanOT, sumIdeal float64
	var sumQCQty, sumQCDefect int

	for _, r := range records {
		if r.PlannedMin+r.OTMin > 0 || r.Qty > 0 {
			out.WorkDays++
		}
		sumRun += r.RunMin
		sumRated += ratedRun(r)
		sumPlanOT += r.PlannedMin + r.OTMin
		sumIdeal += r.IdealMin
		out.TotalQty += r.Qty

		if hasQCResult(r) {
			out.QCCompleteDays++
			sumQCQty += r.QCReadyQty
			sumQCDefect += r.DefectQty
		} else if r.Qty > 0 {
			out.PendingDays++
		}
	}

	out.Availability = SafeDivPct(sumRun, sumPlanOT)
	out.Performance = SafeDivPct(sumIdeal, sumRated)
	out.OEEAP = productPct(round1, out.Availability, out.Performance)
	if sumQCQty > 0 {
		out.Quality = SafeDivPct(float64(sumQCQty-sumQCDefect), float64(sumQCQty))
		out.OEE = productPct(round1, out.Availability, out.Performance, out.Quality)
	}
	return out
}

// OperatorRates computes pieces per minute and percent of standard, returning
// nils when there is no worked time.
func OperatorRates(totalQty int, totalIdealMin, totalWorkMin float64) (piecesPerMin, stdPct *float64) {
	if totalWorkMin <= 0 {
		return nil, nil
	}
	p := round2(float64(totalQty) / totalWorkMin)
	s := round1((totalIdealMin / totalWorkMin) * 100.0)
	return &p, &s
}
