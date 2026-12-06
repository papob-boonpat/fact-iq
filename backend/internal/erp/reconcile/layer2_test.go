package reconcile

import (
	"slices"
	"testing"
	"time"

	"factiq/internal/erp/staging"
)

// at returns a Bangkok time on 2020-03-03 plus dayOffset days.
func at(dayOffset, h, m int) time.Time {
	return time.Date(2020, 3, 3+dayOffset, h, m, 0, 0, Bangkok)
}

func ptr[T any](v T) *T { return &v }

func sess(id, lot, emp string, start time.Time, end *time.Time, qty *int64) Session {
	return Session{
		RowID: id, Key: LotKey{LotNo: lot, PartNo: "P1", ProcessName: "PR"}, MachineCode: "M1",
		EmployeeID: emp, EmployeeName: emp, StartedAt: start, EndedAt: end, FinishQty: qty,
	}
}

func day(date string) staging.MachineDay { return staging.MachineDay{MachineCode: "M1", Date: date} }

func rowIDs(is []Issue) []string {
	var out []string
	for _, i := range is {
		out = append(out, i.RowID)
	}
	slices.Sort(out)
	return out
}

// R1: an open session started today is not an issue yet; yesterday's is.
func TestR1_NoOutTime(t *testing.T) {
	now := at(1, 10, 0) // 2020-03-04
	in := Input{Day: day("2020-03-04"), MachineSessions: []Session{
		sess("today", "L1", "A", at(1, 8, 0), nil, ptr(int64(5))),
	}}
	if got := (NoOutTime{MaxDuration: DefaultMaxSession}).Detect(now, in); len(got) != 0 {
		t.Fatalf("open session started today must not be flagged, got %v", rowIDs(got))
	}
	in = Input{Day: day("2020-03-03"), MachineSessions: []Session{
		sess("yesterday", "L1", "A", at(0, 8, 0), nil, ptr(int64(5))),
		sess("long", "L1", "A", at(0, 1, 0), ptr(at(0, 23, 0)), ptr(int64(5))),
	}}
	got := rowIDs(NoOutTime{MaxDuration: DefaultMaxSession}.Detect(now, in))
	if !slices.Equal(got, []string{"long", "yesterday"}) {
		t.Fatalf("got %v", got)
	}
}

// R2: touching ends are fine; overlapping, nested and three-way rows are all listed.
func TestR2_Overlap(t *testing.T) {
	run := func(ss ...Session) []Issue {
		return OverlapMC{}.Detect(at(5, 0, 0), Input{Day: day("2020-03-03"), MachineSessions: ss})
	}
	if got := run(
		sess("a", "L1", "A", at(0, 8, 0), ptr(at(0, 10, 0)), ptr(int64(1))),
		sess("b", "L1", "B", at(0, 10, 0), ptr(at(0, 12, 0)), ptr(int64(1))),
	); len(got) != 0 {
		t.Fatalf("touching ends flagged: %v", rowIDs(got))
	}
	got := run(
		sess("a", "L1", "A", at(0, 8, 0), ptr(at(0, 12, 0)), ptr(int64(1))),
		sess("b", "L1", "B", at(0, 9, 0), ptr(at(0, 10, 0)), ptr(int64(1))), // nested
		sess("c", "L1", "C", at(0, 11, 0), ptr(at(0, 13, 0)), ptr(int64(1))),
	)
	if !slices.Equal(rowIDs(got), []string{"a", "b", "c"}) {
		t.Fatalf("each involved row must be listed once: %v", rowIDs(got))
	}
	for _, i := range got {
		if i.RowID == "a" && !slices.Equal(i.RelatedRowIDs, []string{"b", "c"}) {
			t.Fatalf("a related = %v", i.RelatedRowIDs)
		}
	}
}

// R3: zero quantity without a note; blank note counts as no note; open session not flagged.
func TestR3_NoQtyNote(t *testing.T) {
	note := func(s string) *string { return &s }
	mk := func(id string, qty *int64, n *string, closed bool) Session {
		s := sess(id, "L1", "A", at(0, 8, 0), ptr(at(0, 9, 0)), qty)
		if !closed {
			s.EndedAt = nil
		}
		s.Note = n
		return s
	}
	in := Input{Day: day("2020-03-03"), MachineSessions: []Session{
		mk("zero", ptr(int64(0)), nil, true),
		mk("zero-note", ptr(int64(0)), note("setup"), true),
		mk("zero-blank", ptr(int64(0)), note("  "), true),
		mk("null", nil, nil, true),
		mk("open", ptr(int64(0)), nil, false),
		mk("ok", ptr(int64(4)), nil, true),
	}}
	got := rowIDs(NoQtyNote{}.Detect(at(5, 0, 0), in))
	if !slices.Equal(got, []string{"null", "zero", "zero-blank"}) {
		t.Fatalf("got %v", got)
	}
}

// R4: every row of a duplicated job is listed.
func TestR4_DupJob(t *testing.T) {
	in := Input{Plans: []Plan{
		{RowID: "p1", JobNo: "J1"}, {RowID: "p2", JobNo: "J1"}, {RowID: "p3", JobNo: "J2"}, {RowID: "p4", JobNo: ""}, {RowID: "p5", JobNo: ""},
	}}
	got := rowIDs(DupJob{}.Detect(at(5, 0, 0), in))
	if !slices.Equal(got, []string{"p1", "p2"}) {
		t.Fatalf("got %v", got)
	}
	if q, _ := consolidatePlans([]Plan{{PlannedQty: ptr(int64(10))}, {PlannedQty: ptr(int64(10))}}); q == nil {
		t.Fatal("plan consolidation lost the quantity")
	}
}

// R7: two operators overlapping 08-12 and 10-14: machine time 360, each operator 240.
func TestR7_OverlappingOperators(t *testing.T) {
	a := sess("a", "L1", "A", at(0, 8, 0), ptr(at(0, 12, 0)), ptr(int64(100)))
	b := sess("b", "L1", "B", at(0, 10, 0), ptr(at(0, 14, 0)), ptr(int64(100)))
	tl := Sweep{}.Merge("2020-03-03", []Session{a, b}, nil)
	if tl.ERPMin != 360 {
		t.Fatalf("erp_min = %v, want 360", tl.ERPMin)
	}
	in := Input{Day: day("2020-03-03"), MachineSessions: []Session{a, b}, LotSessions: []Session{a, b}}
	lots := Consolidator{}.Build(in, nil, tl, StandardResolver{})
	if len(lots) != 1 || len(lots[0].Operators) != 2 {
		t.Fatalf("lots = %+v", lots)
	}
	for _, op := range lots[0].Operators {
		if op.WorkMin != 240 {
			t.Fatalf("operator %s work = %v, want 240", op.EmployeeID, op.WorkMin)
		}
	}
}

// R8: only RUN counts as run; run + stop + unknown = erp; RUN outside sessions is not erp time.
func TestR8_RunStopUnknown(t *testing.T) {
	s := sess("a", "L1", "A", at(0, 8, 0), ptr(at(0, 12, 0)), ptr(int64(10)))
	states := []StateInterval{
		{Interval{at(0, 7, 0), at(0, 9, 0)}, "RUN"},   // 1h inside, 1h outside
		{Interval{at(0, 9, 0), at(0, 10, 0)}, "STOP"}, // 1h
		// 10:00-12:00 no signal: unknown
	}
	tl := Sweep{}.Merge("2020-03-03", []Session{s}, states)
	if tl.ERPMin != 240 || tl.RunMin != 60 || tl.StopMin != 60 || tl.UnknownMin != 120 {
		t.Fatalf("timeline = %+v", tl)
	}
	if tl.RunMin+tl.StopMin+tl.UnknownMin != tl.ERPMin {
		t.Fatal("run+stop+unknown must equal erp")
	}
	if tl.RunOutsideERPMin != 60 {
		t.Fatalf("run outside erp = %v, want 60", tl.RunOutsideERPMin)
	}
}

// R9: 22:00-02:00 plus next-day 01:00-05:00 is 420 min, and 01-02 belongs to the first date.
func TestR9_AcrossMidnight(t *testing.T) {
	a := sess("a", "L1", "A", at(0, 22, 0), ptr(at(1, 2, 0)), ptr(int64(1)))
	b := sess("b", "L1", "B", at(1, 1, 0), ptr(at(1, 5, 0)), ptr(int64(1)))
	d1 := Sweep{}.Merge("2020-03-03", []Session{a, b}, nil)
	d2 := Sweep{}.Merge("2020-03-04", []Session{a, b}, nil)
	if d1.ERPMin != 240 || d2.ERPMin != 180 || d1.ERPMin+d2.ERPMin != 420 {
		t.Fatalf("day1=%v day2=%v", d1.ERPMin, d2.ERPMin)
	}
}

// R10: an odd split of 7 defects over uneven shares adds back to 7.
func TestR10_ApportionAddsBack(t *testing.T) {
	for _, w := range [][]int64{{1, 1, 1}, {3, 3, 1}, {5, 2}, {1, 6}, {7}} {
		var total int64
		for _, x := range w {
			total += x
		}
		var sum int64
		for _, v := range apportion(7, w, total) {
			sum += v
		}
		if sum != 7 {
			t.Fatalf("weights %v sum to %d, want 7", w, sum)
		}
	}
	// Equal division is never used: 300/100 output with 8 defects is 6 and 2.
	if got := apportion(8, []int64{300, 100}, 400); got[0] != 6 || got[1] != 2 {
		t.Fatalf("got %v", got)
	}
}

// R10/R11: a lot across two machines is allocated by finish share; zero total allocates nothing.
func TestR10_R11_AllocateQC(t *testing.T) {
	key := LotKey{LotNo: "L1", PartNo: "P1", ProcessName: "PR"}
	mk := func(id, machine string, d int, qty *int64) Session {
		s := sess(id, "L1", "A", at(d, 8, 0), ptr(at(d, 9, 0)), qty)
		s.MachineCode = machine
		return s
	}
	q := LotQuality{Key: key, State: QCComplete, FeedQty: ptr(int64(100)), NGQty: ptr(int64(7))}
	all := []Session{mk("a", "M1", 0, ptr(int64(30))), mk("b", "M1", 1, ptr(int64(30))), mk("c", "M2", 0, ptr(int64(40)))}
	var fed, ng int64
	for _, g := range []struct {
		d staging.MachineDay
	}{{staging.MachineDay{MachineCode: "M1", Date: "2020-03-03"}}, {staging.MachineDay{MachineCode: "M1", Date: "2020-03-04"}}, {staging.MachineDay{MachineCode: "M2", Date: "2020-03-03"}}} {
		f, n, _ := allocateQC(all, key, g.d, q, true)
		if f == nil || n == nil {
			t.Fatalf("no allocation for %+v", g.d)
		}
		fed += *f
		ng += *n
	}
	if fed != 100 || ng != 7 {
		t.Fatalf("allocated feed=%d ng=%d, want 100 and 7", fed, ng)
	}
	zero := []Session{mk("a", "M1", 0, ptr(int64(0))), mk("b", "M1", 0, nil)}
	if f, n, s := allocateQC(zero, key, staging.MachineDay{MachineCode: "M1", Date: "2020-03-03"}, q, true); f != nil || n != nil || s != nil {
		t.Fatal("lot with zero or null finish must not be allocated")
	}
	pending := LotQuality{Key: key, State: QCPending}
	if f, _, _ := allocateQC(all, key, staging.MachineDay{MachineCode: "M1", Date: "2020-03-03"}, pending, true); f != nil {
		t.Fatal("pending lot must not be allocated")
	}
}

// R12: output without a standard is left out of P on both sides.
func TestR12_UnratedExcluded(t *testing.T) {
	rated := sess("a", "L1", "A", at(0, 8, 0), ptr(at(0, 10, 0)), ptr(int64(100)))
	unrated := sess("b", "L2", "B", at(0, 10, 0), ptr(at(0, 12, 0)), ptr(int64(50)))
	unrated.Key.PartNo = "P2"
	ss := []Session{rated, unrated}
	states := []StateInterval{{Interval{at(0, 8, 0), at(0, 12, 0)}, "RUN"}}
	tl := Sweep{}.Merge("2020-03-03", ss, states)
	in := Input{Day: day("2020-03-03"), MachineSessions: ss, LotSessions: ss,
		PartStandards: []PartStandard{{PartNo: "P1", ProcessName: "PR", ValidFrom: "2020-01-01", StdCTMin: 1}}}
	lots := Consolidator{}.Build(in, nil, tl, StandardResolver{})
	var ideal, ratedRun float64
	var qty, ratedQty int64
	for _, l := range lots {
		if l.IdealMin != nil {
			ideal += *l.IdealMin
		}
		ratedRun += l.RatedRunMin
		qty += *l.FinishQty
		ratedQty += l.RatedQty
	}
	if ideal != 100 || ratedRun != 120 || qty != 150 || ratedQty != 100 {
		t.Fatalf("ideal=%v ratedRun=%v qty=%d ratedQty=%d", ideal, ratedRun, qty, ratedQty)
	}
}

// R14: time of a lot on another machine is not in this machine's erp_min, yet QC is shared.
func TestR14_LotOnSecondMachine(t *testing.T) {
	mine := sess("a", "L1", "A", at(0, 8, 0), ptr(at(0, 10, 0)), ptr(int64(60)))
	other := sess("b", "L1", "B", at(0, 8, 0), ptr(at(0, 12, 0)), ptr(int64(40)))
	other.MachineCode = "M2"
	tl := Sweep{}.Merge("2020-03-03", []Session{mine}, nil)
	if tl.ERPMin != 120 {
		t.Fatalf("erp_min = %v, want 120 (M2 time excluded)", tl.ERPMin)
	}
	q := []LotQuality{{Key: mine.Key, State: QCComplete, FeedQty: ptr(int64(100)), NGQty: ptr(int64(10))}}
	in := Input{Day: day("2020-03-03"), MachineSessions: []Session{mine}, LotSessions: []Session{mine, other}}
	lots := Consolidator{}.Build(in, q, tl, StandardResolver{})
	if *lots[0].FeedQty != 60 || *lots[0].NGQty != 6 {
		t.Fatalf("shared QC feed=%d ng=%d, want 60 and 6", *lots[0].FeedQty, *lots[0].NGQty)
	}
}

// Back-attribution: QC goes to the production date, not the date it was recorded.
func TestQCBackAttribution(t *testing.T) {
	s := sess("a", "L1", "A", at(0, 8, 0), ptr(at(0, 10, 0)), ptr(int64(50)))
	q := []LotQuality{{Key: s.Key, State: QCComplete, FeedQty: ptr(int64(50)), NGQty: ptr(int64(1))}}
	in := Input{Day: day("2020-03-03"), MachineSessions: []Session{s}, LotSessions: []Session{s}}
	lots := Consolidator{}.Build(in, q, Timeline{}, StandardResolver{})
	if len(lots) != 1 || lots[0].ProductionDate != "2020-03-03" || lots[0].FeedQty == nil {
		t.Fatalf("QC not attached to production date: %+v", lots)
	}
}
