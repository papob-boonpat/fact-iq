package snapshot

import (
	"testing"

	"factiq/internal/domain"
	"factiq/internal/erp/reconcile"
	"factiq/internal/erp/staging"
	"factiq/internal/oee"
)

func ptr[T any](v T) *T { return &v }

var key = reconcile.LotKey{LotNo: "L1", PartNo: "P1", ProcessName: "PR"}

func result(lots ...reconcile.ProductionLot) reconcile.Result {
	return reconcile.Result{Day: staging.MachineDay{MachineCode: "M1", Date: "2020-03-03"}, Lots: lots,
		Timeline: reconcile.Timeline{ERPMin: 100, RunMin: 100}}
}

func lot(k reconcile.LotKey, qty int64, feed, ng *int64, state reconcile.QCState) reconcile.ProductionLot {
	l := reconcile.ProductionLot{Key: k, FinishQty: &qty, State: state, FeedQty: feed, NGQty: ng, SessionCount: 1}
	return l
}

// L1: days 100/100 and 100/300 give A = 50 %, never the 66.7 % average of percentages.
func TestL1_SumsNotAverages(t *testing.T) {
	recs := []domain.DailyRecord{
		{Date: "2020-03-03", PlannedMin: 100, RunMin: 100},
		{Date: "2020-03-04", PlannedMin: 300, RunMin: 100},
	}
	p := oee.Aggregate(recs)
	if p.Availability == nil || *p.Availability != 50 {
		t.Fatalf("A = %v, want 50", p.Availability)
	}
}

// L2: zero denominators give no value; a pending day has A x P but no Q or OEE.
func TestL2_ZeroAndPending(t *testing.T) {
	zero := oee.ComputeDaily(domain.DailyRecord{Date: "2020-03-03"})
	if zero.Availability != nil || zero.Performance != nil || zero.OEE != nil {
		t.Fatalf("zero denominators must give nil: %+v", zero)
	}
	rated := 100.0
	pending := oee.ComputeDaily(domain.DailyRecord{
		Date: "2020-03-03", PlannedMin: 100, RunMin: 80, IdealMin: 60, RatedRunMin: &rated,
		QStatus: domain.QCStatusPending,
	})
	if pending.Quality != nil || pending.OEE != nil || pending.OEEAP == nil {
		t.Fatalf("pending day: %+v", pending)
	}
}

// L3: one complete lot beside one pending lot makes a PARTIAL day with coverage below 1.
func TestL3_PartialDay(t *testing.T) {
	res := result(
		lot(key, 100, ptr(int64(100)), ptr(int64(5)), reconcile.QCComplete),
		lot(reconcile.LotKey{LotNo: "L2", PartNo: "P1", ProcessName: "PR"}, 100, nil, nil, reconcile.QCPending),
	)
	m := Calc{}.Machine(res, Calendar{PlannedMin: 100})
	if m.QCState != DayPartial || m.QCCoveredQty != 100 || m.TotalQty != 200 {
		t.Fatalf("day = %+v", m)
	}
	r := m.DailyRecord()
	c := oee.ComputeDaily(r)
	if c.Quality != nil || c.OEE != nil {
		t.Fatalf("partial day must have Q and OEE nil: %+v", c)
	}
	if r.QCCoveredQty == nil || *r.QCCoveredQty != 100 {
		t.Fatalf("coverage = %v", r.QCCoveredQty)
	}
}

// A day whose lots are all confirmed is COMPLETE and has a Q.
func TestCompleteDayHasQ(t *testing.T) {
	m := Calc{}.Machine(result(lot(key, 100, ptr(int64(100)), ptr(int64(5)), reconcile.QCComplete)), Calendar{PlannedMin: 100})
	if m.QCState != DayComplete {
		t.Fatalf("state = %s", m.QCState)
	}
	c := oee.ComputeDaily(m.DailyRecord())
	if c.Quality == nil || *c.Quality != 95 {
		t.Fatalf("Q = %v, want 95", c.Quality)
	}
}

// L4: a day with no telemetry is NONE and contributes nothing to A and P.
func TestL4_NoTelemetry(t *testing.T) {
	res := result(lot(key, 10, nil, nil, reconcile.QCPending))
	res.Timeline = reconcile.Timeline{ERPMin: 60, UnknownMin: 60}
	m := Calc{}.Machine(res, Calendar{PlannedMin: 480})
	if m.Telemetry != TelemetryNone {
		t.Fatalf("telemetry = %s", m.Telemetry)
	}
	r := m.DailyRecord()
	if r.PlannedMin != 0 || r.RunMin != 0 || r.RatedRunMin != nil {
		t.Fatalf("record should carry no time: %+v", r)
	}
}

func op(id string, qty int64, solo bool, feed, ng *float64) reconcile.OperatorShare {
	return reconcile.OperatorShare{EmployeeID: id, EmployeeName: id, SessionCount: 1, WorkMin: 60, RatedWorkMin: 60,
		FinishQty: &qty, RatedQty: qty, Solo: solo, AllocFeedQty: feed, AllocNGQty: ng}
}

// L5: mode A uses solo lots only; mode B adds the shared estimate (6 and 2, never 4 and 4).
func TestL5_SoloAndShared(t *testing.T) {
	solo := lot(key, 100, ptr(int64(100)), ptr(int64(2)), reconcile.QCComplete)
	solo.Operators = []reconcile.OperatorShare{op("A", 100, true, ptr(100.0), ptr(2.0))}
	k2 := reconcile.LotKey{LotNo: "L2", PartNo: "P1", ProcessName: "PR"}
	shared := lot(k2, 400, ptr(int64(400)), ptr(int64(8)), reconcile.QCComplete)
	shared.Operators = []reconcile.OperatorShare{op("A", 300, false, ptr(300.0), ptr(6.0)), op("B", 100, false, ptr(100.0), ptr(2.0))}

	var a *Operator
	for _, o := range (Calc{}).Operators(result(solo, shared)) {
		o := o
		if o.Key.EmployeeID == "A" {
			a = &o
		}
	}
	if a == nil {
		t.Fatal("no row for A")
	}
	if a.Solo.LotCount != 1 || *a.Solo.FeedQty != 100 || *a.Solo.NGQty != 2 {
		t.Fatalf("mode A = %+v", a.Solo)
	}
	if a.SharedEstimate.LotCount != 1 || *a.SharedEstimate.NGQty != 6 {
		t.Fatalf("mode B shared = %+v (must be 6, not an equal 4)", a.SharedEstimate)
	}
}

// L6: one operator on two parts gets two rows; pending lots stay out of the quality tallies.
func TestL6_TwoPartsTwoRows(t *testing.T) {
	k2 := reconcile.LotKey{LotNo: "L2", PartNo: "P2", ProcessName: "PR"}
	l1 := lot(key, 50, nil, nil, reconcile.QCPending)
	l1.Operators = []reconcile.OperatorShare{op("A", 50, true, nil, nil)}
	l2 := lot(k2, 70, nil, nil, reconcile.QCPending)
	l2.Operators = []reconcile.OperatorShare{op("A", 70, true, nil, nil)}
	rows := Calc{}.Operators(result(l1, l2))
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	for _, r := range rows {
		if r.Solo.FeedQty != nil || r.PendingQCQty == 0 {
			t.Fatalf("pending lot leaked into quality: %+v", r)
		}
	}
}
