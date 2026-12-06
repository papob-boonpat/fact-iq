package oee

import (
	"testing"

	"factiq/internal/domain"
)

func TestComputeDaily_PendingQCLeavesQAndOEENil(t *testing.T) {
	rec := domain.DailyRecord{
		Date:       "2026-10-05",
		MCCode:     "S-TW-21",
		PlannedMin: 480,
		OTMin:      120,
		RunMin:     450,
		StopMin:    150,
		Qty:        800,
		IdealMin:   360,
		QCReadyQty: 0,
		QStatus:    domain.QCStatusPending,
	}
	res := ComputeDaily(rec)
	if res.Availability == nil || *res.Availability != 75.0 {
		t.Fatalf("expected Availability=75.0, got %v", res.Availability)
	}
	if res.Performance == nil || *res.Performance != 80.0 {
		t.Fatalf("expected Performance=80.0, got %v", res.Performance)
	}
	if res.OEEAP == nil || *res.OEEAP != 60.0 {
		t.Fatalf("expected OEEAP=60.0, got %v", res.OEEAP)
	}
	if res.Quality != nil {
		t.Fatalf("expected Quality=nil when QC pending, got %v", *res.Quality)
	}
	if res.OEE != nil {
		t.Fatalf("expected OEE=nil when QC pending, got %v", *res.OEE)
	}
}

func TestComputeDaily_ZeroDenominatorGuard(t *testing.T) {
	rec := domain.DailyRecord{
		Date:       "2026-10-06",
		MCCode:     "S-TW-21",
		PlannedMin: 0,
		OTMin:      0,
		RunMin:     0,
		IdealMin:   0,
		Qty:        0,
		QStatus:    domain.QCStatusPending,
	}
	res := ComputeDaily(rec)
	if res.Availability != nil || res.Performance != nil || res.OEEAP != nil || res.OEE != nil {
		t.Fatalf("expected all rates nil on zero denominator, got %+v", res)
	}
}

func TestAggregate_SumOfNumeratorOverSumOfDenominator(t *testing.T) {
	// Day 1: Run 100 / Plan 100 (100%), Ideal 100 / Run 100 (100%)
	// Day 2: Run 100 / Plan 300 (33.33%), Ideal 50 / Run 100 (50%)
	// Sum-based A = 200 / 400 = 50.0% (NOT avg(100, 33.33) = 66.67%)
	// Sum-based P = 150 / 200 = 75.0% (NOT avg(100, 50) = 75%)
	recs := []domain.DailyRecord{
		{PlannedMin: 100, RunMin: 100, IdealMin: 100, Qty: 100, QCReadyQty: 100, DefectQty: 0, QStatus: domain.QCStatusComplete},
		{PlannedMin: 300, RunMin: 100, IdealMin: 50, Qty: 100, QCReadyQty: 100, DefectQty: 20, QStatus: domain.QCStatusComplete},
	}
	got := Aggregate(recs)
	a, p, q, oee := got.Availability, got.Performance, got.Quality, got.OEE
	if a == nil || *a != 50.0 {
		t.Fatalf("expected sum-based A=50.0, got %v", a)
	}
	if p == nil || *p != 75.0 {
		t.Fatalf("expected sum-based P=75.0, got %v", p)
	}
	if q == nil || *q != 90.0 {
		t.Fatalf("expected sum-based Q=90.0, got %v", q)
	}
	if oee == nil || *oee != 33.8 {
		t.Fatalf("expected OEE=33.8, got %v", oee)
	}
}
