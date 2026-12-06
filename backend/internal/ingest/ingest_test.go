package ingest

import (
	"testing"
	"time"
)

func tm(m, s int) time.Time { return time.Date(2020, 3, 3, 8, m, s, 0, time.UTC) }

func TestReplayIsIdempotentForDuplicateAndLateMessages(t *testing.T) {
	clean := []Observation{
		{tm(0, 0), tm(0, 1), StateRun}, {tm(0, 30), tm(0, 31), StateRun}, {tm(1, 0), tm(1, 1), StateStop}, {tm(1, 30), tm(1, 31), StateStop},
	}
	// The same readings with duplicates and a late (out-of-order) arrival.
	messy := []Observation{clean[2], clean[0], clean[0], clean[3], clean[1], clean[1]}
	a := ReplayIntervals("M1", append([]Observation(nil), clean...), time.Minute)
	b := ReplayIntervals("M1", messy, time.Minute)
	if len(a) != len(b) || len(a) != 2 {
		t.Fatalf("clean=%v messy=%v", a, b)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("interval %d differs: %v vs %v", i, a[i], b[i])
		}
	}
	if a[0].State != StateRun || a[1].State != StateStop {
		t.Fatalf("states: %v", a)
	}
}

func TestReplayMakesUnknownGapAndNeverStopOrRun(t *testing.T) {
	obs := []Observation{{tm(0, 0), tm(0, 1), StateRun}, {tm(5, 0), tm(5, 1), StateRun}}
	got := ReplayIntervals("M1", obs, time.Minute)
	if len(got) != 3 || got[0].State != StateRun || got[1].State != StateUnknown || got[2].State != StateRun {
		t.Fatalf("got %v", got)
	}
	if !got[1].Start.Equal(tm(0, 0)) || !got[1].End.Equal(tm(5, 0)) {
		t.Fatalf("gap = %v", got[1])
	}
}

func TestReplayUsesReceiveTimeWhenClockIsOff(t *testing.T) {
	skewed := Observation{ObservedAt: tm(0, 0).Add(-time.Hour), ReceivedAt: tm(0, 0), State: StateRun}
	got := ReplayIntervals("M1", []Observation{skewed}, time.Minute)
	if len(got) != 1 || !got[0].Start.Equal(tm(0, 0)) {
		t.Fatalf("got %v", got)
	}
}

func TestTrackerExportImportRollsBack(t *testing.T) {
	tr := NewTracker(time.Minute)
	tr.Observe("M1", StateRun, tm(0, 0))
	saved := tr.Export()
	tr.Observe("M1", StateStop, tm(0, 20))
	tr.Import(saved)
	c, ok := tr.Observe("M1", StateStop, tm(0, 20))
	if !ok || !c.Transition {
		t.Fatalf("after rollback the same reading must transition again: %+v ok=%v", c, ok)
	}
}

func TestMappingPrefersMAC(t *testing.T) {
	m := Mapping{"AA:BB": "S-TW-21", "BOX1": "S-CT-11"}
	if m.Resolve("AA:BB", "BOX1") != "S-TW-21" || m.Resolve("", "BOX1") != "S-CT-11" || m.Resolve("zz", "yy") != "" {
		t.Fatal("mapping resolution wrong")
	}
}

func TestParseDataIgnoresBreakdownFlag(t *testing.T) {
	r, err := ParseData([]byte(`{"data":{"timestamp":1583200000000,"MACLan1":"AA","Machine":{"Status":"OFF","Running":false,"BreakDown":true},"Product":{"MachineID":"B1"}}}`))
	if err != nil || r.State != StateStop {
		t.Fatalf("r=%+v err=%v", r, err)
	}
}

func TestParseEventBangkokTime(t *testing.T) {
	e, err := ParseEvent([]byte(`{"Event":{"MACLan1":"AA","Log":{"MachineEvent":"STOP","MachineID":"B1","TimeEvent":"2020-03-03,08:30","MachineCause":"**"}}}`))
	if err != nil || e.Cause != "" || !e.ObservedAt.Equal(time.Date(2020, 3, 3, 1, 30, 0, 0, time.UTC)) {
		t.Fatalf("e=%+v err=%v", e, err)
	}
}
