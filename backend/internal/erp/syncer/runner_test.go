package syncer

import (
	"testing"
	"time"

	"factiq/internal/erp"
)

var sched = []time.Duration{6*time.Hour + 30*time.Minute, 14*time.Hour + 30*time.Minute, 22*time.Hour + 30*time.Minute}

func bk(d, h, m int) time.Time { return time.Date(2020, 3, d, h, m, 0, 0, erp.Bangkok) }

func TestNextSlot(t *testing.T) {
	cases := []struct{ now, want time.Time }{
		{bk(3, 5, 0), bk(3, 6, 30)},
		{bk(3, 6, 30), bk(3, 14, 30)}, // a slot that has just started is not "next"
		{bk(3, 15, 0), bk(3, 22, 30)},
		{bk(3, 23, 0), bk(4, 6, 30)},
	}
	for _, c := range cases {
		if got := NextSlot(c.now, sched); !got.Equal(c.want) {
			t.Errorf("NextSlot(%v) = %v, want %v", c.now, got, c.want)
		}
	}
}

func TestNextSlotInUTCClock(t *testing.T) {
	// 23:00 UTC on the 2nd is 06:00 Bangkok on the 3rd.
	now := time.Date(2020, 3, 2, 23, 0, 0, 0, time.UTC)
	if got := NextSlot(now, sched); !got.Equal(bk(3, 6, 30)) {
		t.Fatalf("got %v", got)
	}
}

func TestMissedSlot(t *testing.T) {
	last := bk(3, 15, 0)
	if missedSlot(&last, bk(3, 20, 0), sched) {
		t.Error("no slot has passed since 15:00 by 20:00")
	}
	if !missedSlot(&last, bk(3, 23, 0), sched) {
		t.Error("the 22:30 slot passed")
	}
	if !missedSlot(&last, bk(5, 7, 0), sched) {
		t.Error("two days down must be recovered")
	}
	if !missedSlot(nil, bk(3, 7, 0), sched) {
		t.Error("never synced must sync at startup")
	}
}

func TestRecoveryRangeStartsSevenDaysBeforeLastSuccess(t *testing.T) {
	r := RecoveryRange(bk(20, 6, 30), bk(21, 8, 0))
	if r.From.Format(time.DateOnly) != "2020-03-13" {
		t.Fatalf("from = %v", r.From)
	}
}
