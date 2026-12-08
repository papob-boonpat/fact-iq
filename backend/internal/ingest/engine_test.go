package ingest

import (
	"reflect"
	"testing"
	"time"

	"factiq/internal/erp/reconcile"
)

// base is 08:00 Bangkok on 2026-12-07.
var base = time.Date(2026, 12, 7, 8, 0, 0, 0, reconcile.Bangkok)

func at(min int) time.Time { return base.Add(time.Duration(min) * time.Minute) }

func ev(min int, cat, trans string) StoredEvent {
	return StoredEvent{At: at(min), Arrived: at(min), Category: cat, Transition: trans, PartID: "P1", LotID: "L1"}
}

const day = 24 * time.Hour

func states(r Result) []string {
	var out []string
	for _, iv := range r.Intervals {
		out = append(out, iv.State)
	}
	return out
}

func minutesOf(r Result, state string) float64 {
	var m float64
	for _, iv := range r.Intervals {
		if iv.State == state {
			m += iv.End.Sub(iv.Start).Minutes()
		}
	}
	return m
}

func TestDeriveEachCategoryPairs(t *testing.T) {
	for _, cat := range []string{CatPower, CatRunning, CatMinorStop, CatBreakdown, CatPlannedBreak} {
		r := Derive("M", []StoredEvent{ev(0, cat, TransOn), ev(10, cat, TransOff)}, at(20), day)
		var own []Session // Running On also implies a Power session; look at this category only
		for _, s := range r.Sessions {
			if s.Category == cat {
				own = append(own, s)
			}
		}
		if len(own) != 1 || own[0].Status != SessClosed || *own[0].DurationSec() != 600 {
			t.Errorf("%s: %+v", cat, own)
		}
	}
}

func TestDerivePowerRunIdleOff(t *testing.T) {
	r := Derive("M", []StoredEvent{
		ev(0, CatPower, TransOn), ev(10, CatRunning, TransOn), ev(40, CatRunning, TransOff), ev(60, CatPower, TransOff),
	}, at(90), day)
	if got := states(r); !reflect.DeepEqual(got, []string{StateIdle, StateRun, StateIdle, StateOff}) {
		t.Fatalf("%v", got)
	}
	if minutesOf(r, StateRun) != 30 || minutesOf(r, StateIdle) != 30 || minutesOf(r, StateOff) != 30 {
		t.Fatalf("%+v", r.Intervals)
	}
}

func TestDerivePriority(t *testing.T) {
	cases := []struct {
		name   string
		extra  []StoredEvent
		expect string
	}{
		{"minor stop beats run", []StoredEvent{ev(5, CatMinorStop, TransOn)}, StateMinorStop},
		{"breakdown beats minor stop", []StoredEvent{ev(5, CatMinorStop, TransOn), ev(6, CatBreakdown, TransOn)}, StateBreakdown},
		{"planned break beats breakdown", []StoredEvent{ev(5, CatBreakdown, TransOn), ev(6, CatPlannedBreak, TransOn)}, StatePlannedBreak},
		{"power off beats all", []StoredEvent{ev(5, CatBreakdown, TransOn), ev(6, CatPower, TransOff)}, StateOff},
	}
	for _, c := range cases {
		evs := append([]StoredEvent{ev(0, CatPower, TransOn), ev(1, CatRunning, TransOn)}, c.extra...)
		r := Derive("M", evs, at(30), day)
		if last := r.Intervals[len(r.Intervals)-1].State; last != c.expect {
			t.Errorf("%s: got %s (%v)", c.name, last, states(r))
		}
	}
}

func TestDerivePowerOffClosesChildren(t *testing.T) {
	r := Derive("M", []StoredEvent{ev(0, CatPower, TransOn), ev(1, CatRunning, TransOn), ev(5, CatBreakdown, TransOn), ev(10, CatPower, TransOff)}, at(30), day)
	closed := 0
	for _, s := range r.Sessions {
		if s.CloseReason == ClosePowerOff {
			closed++
		}
	}
	if closed != 2 {
		t.Fatalf("children closed by power off = %d: %+v", closed, r.Sessions)
	}
}

func TestDeriveBreakdownCauseKept(t *testing.T) {
	down := ev(5, CatBreakdown, TransOn)
	r := Derive("M", []StoredEvent{ev(0, CatPower, TransOn), down, ev(15, CatBreakdown, TransOff)}, at(30), day)
	if r.Intervals[1].State != StateBreakdown || r.Intervals[1].Cause != "" {
		t.Fatalf("null cause: %+v", r.Intervals[1])
	}
	down.Cause = "ไฟตก"
	r = Derive("M", []StoredEvent{ev(0, CatPower, TransOn), down, ev(15, CatBreakdown, TransOff)}, at(30), day)
	if r.Intervals[1].Cause != "ไฟตก" || r.Sessions[len(r.Sessions)-1].Cause != "ไฟตก" && r.Sessions[0].Cause != "ไฟตก" {
		t.Fatalf("cause: %+v", r)
	}
}

func TestDeriveDuplicateOn(t *testing.T) {
	r := Derive("M", []StoredEvent{ev(0, CatPower, TransOn), ev(1, CatRunning, TransOn), ev(2, CatRunning, TransOn), ev(10, CatRunning, TransOff)}, at(20), day)
	if r.Counters.DuplicateOn != 1 {
		t.Fatalf("%+v", r.Counters)
	}
	for _, s := range r.Sessions {
		if s.Category == CatRunning && (!s.Start.Equal(at(1)) || *s.DurationSec() != 540) {
			t.Fatalf("first start must be kept: %+v", s)
		}
	}
}

func TestDeriveOrphanOffLeavesSpanUnknown(t *testing.T) {
	r := Derive("M", []StoredEvent{ev(0, CatRunning, TransOff)}, at(10), day)
	if r.Counters.OrphanOff != 1 || r.Sessions[0].Status != SessOrphanOff || *r.Sessions[0].DurationSec() != 0 {
		t.Fatalf("%+v", r)
	}
	if got := states(r); !reflect.DeepEqual(got, []string{StateUnknown}) || minutesOf(r, StateRun) != 0 {
		t.Fatalf("orphan Off must not create RUN: %v", got)
	}
}

func TestDeriveStaleOpenStateBecomesUnknown(t *testing.T) {
	evs := []StoredEvent{ev(0, CatPower, TransOn), ev(1, CatRunning, TransOn)}
	r := Derive("M", evs, at(1).Add(30*time.Hour), day)
	if r.Counters.StaleClosed != 1 {
		t.Fatalf("%+v", r.Counters)
	}
	last := r.Intervals[len(r.Intervals)-1]
	if last.State != StateUnknown {
		t.Fatalf("after the stale close the state must be UNKNOWN, not IDLE/RUN: %v", states(r))
	}
	var run float64
	for _, iv := range r.Intervals {
		if iv.State == StateRun {
			run += iv.End.Sub(iv.Start).Hours()
		}
	}
	if run != 24 {
		t.Fatalf("RUN counted %v h, want exactly the 24 h limit", run)
	}
	// Still within the limit: stays RUN.
	r = Derive("M", evs, at(1).Add(5*time.Hour), day)
	if r.Intervals[len(r.Intervals)-1].State != StateRun || r.Counters.StaleClosed != 0 {
		t.Fatalf("%v", states(r))
	}
}

func TestDeriveSameResultForAnyDeliveryOrder(t *testing.T) {
	clean := []StoredEvent{
		ev(0, CatPower, TransOn), ev(5, CatRunning, TransOn), ev(30, CatRunning, TransOff),
		ev(30, CatMinorStop, TransOn), ev(35, CatMinorStop, TransOff), ev(40, CatRunning, TransOn), ev(100, CatPower, TransOff),
	}
	want := Derive("M", clean, at(200), day)
	shuffled := []StoredEvent{clean[6], clean[3], clean[0], clean[5], clean[2], clean[1], clean[4]}
	for i := range shuffled {
		shuffled[i].Arrived = at(300 + i) // arrival differs, event time does not
	}
	got := Derive("M", shuffled, at(200), day)
	// Arrival time only breaks ties, so everything but those ties must match.
	if !reflect.DeepEqual(want.Intervals, got.Intervals) {
		t.Fatalf("intervals differ:\nclean    %+v\nshuffled %+v", want.Intervals, got.Intervals)
	}
	if len(want.Sessions) != len(got.Sessions) {
		t.Fatalf("sessions: %d vs %d", len(want.Sessions), len(got.Sessions))
	}
}

func TestDeriveSameMillisecondHandover(t *testing.T) {
	// Running Off and Minor Stop On at the same instant, in either arrival order.
	a := []StoredEvent{ev(0, CatPower, TransOn), ev(1, CatRunning, TransOn), ev(10, CatRunning, TransOff), ev(10, CatMinorStop, TransOn), ev(20, CatMinorStop, TransOff)}
	b := []StoredEvent{a[0], a[1], a[3], a[2], a[4]}
	ra, rb := Derive("M", a, at(30), day), Derive("M", b, at(30), day)
	if !reflect.DeepEqual(ra.Intervals, rb.Intervals) {
		t.Fatalf("%v vs %v", states(ra), states(rb))
	}
	if minutesOf(ra, StateRun) != 9 || minutesOf(ra, StateMinorStop) != 10 {
		t.Fatalf("%+v", ra.Intervals)
	}
	for i := 1; i < len(ra.Intervals); i++ {
		if ra.Intervals[i].Start.Before(ra.Intervals[i-1].End) {
			t.Fatalf("overlap: %+v", ra.Intervals)
		}
	}
}

func TestDeriveSplitsOnPartOrLotChange(t *testing.T) {
	e2 := ev(10, CatRunning, TransOn)
	e2.LotID = "L2"
	evs := []StoredEvent{ev(0, CatPower, TransOn), ev(5, CatRunning, TransOn), e2, ev(20, CatRunning, TransOff)}
	r := Derive("M", evs, at(30), day)
	var runs []Interval
	for _, iv := range r.Intervals {
		if iv.State == StateRun {
			runs = append(runs, iv)
		}
	}
	if len(runs) != 2 || runs[0].LotID != "L1" || runs[1].LotID != "L2" || !runs[0].End.Equal(at(10)) || !runs[1].Start.Equal(at(10)) {
		t.Fatalf("%+v", runs)
	}
	// The session itself is one pair, started under L1.
	var n int
	for _, s := range r.Sessions {
		if s.Category == CatRunning {
			n++
			if s.StartLot != "L1" || s.EndLot != "L1" && s.EndLot != "" {
				t.Fatalf("%+v", s)
			}
		}
	}
	if n != 1 {
		t.Fatalf("running sessions = %d", n)
	}
}

func TestDeriveRunningImpliesPower(t *testing.T) {
	r := Derive("M", []StoredEvent{ev(0, CatPower, TransOff), ev(10, CatRunning, TransOn), ev(20, CatRunning, TransOff)}, at(30), day)
	if r.Counters.ImpliedPowerOn != 1 {
		t.Fatalf("%+v", r.Counters)
	}
	if got := states(r); !reflect.DeepEqual(got, []string{StateOff, StateRun, StateIdle}) {
		t.Fatalf("%v", got)
	}
}

func TestDeriveSplitsAtBangkokMidnight(t *testing.T) {
	// Power On Friday 18:00, Off Monday 07:00: the weekend must be cut at each midnight.
	fri := time.Date(2026, 12, 4, 18, 0, 0, 0, reconcile.Bangkok)
	mon := time.Date(2026, 12, 7, 7, 0, 0, 0, reconcile.Bangkok)
	evs := []StoredEvent{
		{At: fri, Arrived: fri, Category: CatPower, Transition: TransOn},
		{At: mon, Arrived: mon, Category: CatPower, Transition: TransOff},
	}
	r := Derive("M", evs, mon.Add(time.Hour), 7*day)
	for _, iv := range r.Intervals {
		a, b := iv.Start.In(reconcile.Bangkok), iv.End.In(reconcile.Bangkok)
		if reconcile.DateOf(a) != reconcile.DateOf(b.Add(-time.Nanosecond)) {
			t.Fatalf("interval crosses midnight: %v - %v", a, b)
		}
	}
	if minutesOf(r, StateIdle) != 61*60 {
		t.Fatalf("idle minutes = %v", minutesOf(r, StateIdle))
	}
	if r.Intervals[0].Start != fri {
		t.Fatalf("%v", r.Intervals[0])
	}
}

func TestDeriveNoEventsNoIntervals(t *testing.T) {
	r := Derive("M", nil, at(10), day)
	if len(r.Intervals) != 0 || len(r.Sessions) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestDayAccountingIdentity(t *testing.T) {
	// K1 shape: the minutes of each state add up to the span covered.
	evs := []StoredEvent{
		ev(0, CatPower, TransOn), ev(20, CatRunning, TransOn), ev(120, CatRunning, TransOff),
		ev(120, CatMinorStop, TransOn), ev(130, CatMinorStop, TransOff), ev(130, CatRunning, TransOn),
		ev(200, CatRunning, TransOff), ev(200, CatBreakdown, TransOn), ev(230, CatBreakdown, TransOff),
		ev(230, CatPlannedBreak, TransOn), ev(290, CatPlannedBreak, TransOff), ev(300, CatPower, TransOff),
	}
	r := Derive("M", evs, at(360), day)
	total := 0.0
	for _, s := range []string{StateRun, StateIdle, StateMinorStop, StateBreakdown, StatePlannedBreak, StateOff, StateUnknown} {
		total += minutesOf(r, s)
	}
	if total != 360 || minutesOf(r, StateRun) != 170 || minutesOf(r, StateBreakdown) != 30 || minutesOf(r, StatePlannedBreak) != 60 || minutesOf(r, StateOff) != 60 {
		t.Fatalf("total %v: %+v", total, r.Intervals)
	}
}
