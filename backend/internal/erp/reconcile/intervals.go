package reconcile

import (
	"cmp"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// Sweep implements IntervalEngine.
type Sweep struct{}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

type span struct{ a, b time.Time }

// Merge sweeps the closed sessions of one machine across day boundaries. Each
// elementary segment between two session boundaries is owned by the covering
// session that started first (ties by row id); it counts for the date of that
// session only. Within a segment, time is split equally between the distinct
// lots covering it, so no minute is counted twice.
func (Sweep) Merge(date string, sessions []Session, states []StateInterval) Timeline {
	closed := make([]Session, 0, len(sessions))
	for _, s := range sessions {
		if s.EndedAt != nil && s.EndedAt.After(s.StartedAt) {
			closed = append(closed, s)
		}
	}
	// Owner order: earliest start first, then row id.
	slices.SortFunc(closed, func(x, y Session) int {
		if c := x.StartedAt.Compare(y.StartedAt); c != 0 {
			return c
		}
		return strings.Compare(x.RowID, y.RowID)
	})

	var points []time.Time
	for _, s := range closed {
		points = append(points, s.StartedAt, *s.EndedAt)
	}
	sort.Slice(points, func(i, j int) bool { return points[i].Before(points[j]) })
	points = slices.CompactFunc(points, func(a, b time.Time) bool { return a.Equal(b) })

	type acc struct{ erp, run float64 }
	perLot := map[LotKey]*acc{}
	var erpSec, runSec, stopSec, minorSec, downSec, breakSec, offSec float64

	for i := 0; i+1 < len(points); i++ {
		a, b := points[i], points[i+1]
		var owner *Session
		lots := map[LotKey]bool{}
		for k := range closed {
			s := &closed[k]
			if s.StartedAt.After(a) || !s.EndedAt.After(a) { // does not cover [a, b)
				continue
			}
			if owner == nil {
				owner = s
			}
			lots[s.Key] = true
		}
		if owner == nil || DateOf(owner.StartedAt) != date {
			continue
		}
		seg := b.Sub(a).Seconds()
		run := overlapSeconds(states, "RUN", a, b)
		minor := overlapSeconds(states, "MINOR_STOP", a, b)
		down := overlapSeconds(states, "BREAKDOWN", a, b)
		stop := overlapSeconds(states, "STOP", a, b) + overlapSeconds(states, "IDLE", a, b) + minor + down
		erpSec += seg
		runSec += run
		stopSec += stop
		minorSec += minor
		downSec += down
		breakSec += overlapSeconds(states, "PLANNED_BREAK", a, b)
		offSec += overlapSeconds(states, "OFF", a, b)
		share := float64(len(lots))
		for key := range lots {
			t := perLot[key]
			if t == nil {
				t = &acc{}
				perLot[key] = t
			}
			t.erp += seg / share
			t.run += run / share
		}
	}

	tl := Timeline{
		ERPMin:  round2(erpSec / 60),
		RunMin:  round2(runSec / 60),
		StopMin: round2(stopSec / 60),

		MinorStopMin: round2(minorSec / 60),
		BreakdownMin: round2(downSec / 60),
		BreakMin:     round2(breakSec / 60),
		OffMin:       round2(offSec / 60),
	}
	tl.UnknownMin = math.Max(0, round2(tl.ERPMin-tl.RunMin-tl.StopMin-tl.BreakMin-tl.OffMin))
	tl.RunOutsideERPMin = round2(runOutsideSeconds(date, closed, states) / 60)

	keys := make([]LotKey, 0, len(perLot))
	for k := range perLot {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y LotKey) int {
		return cmp.Or(strings.Compare(x.LotNo, y.LotNo), strings.Compare(x.PartNo, y.PartNo), strings.Compare(x.ProcessName, y.ProcessName))
	})
	for _, k := range keys {
		tl.PerLot = append(tl.PerLot, TimeShare{
			ProductionDate: date, Key: k,
			ERPMin: round2(perLot[k].erp / 60), RunMin: round2(perLot[k].run / 60),
		})
	}
	return tl
}

// overlapSeconds is the time of [a, b) covered by intervals of one state.
func overlapSeconds(states []StateInterval, state string, a, b time.Time) float64 {
	var total float64
	for _, s := range states {
		if s.State != state {
			continue
		}
		lo, hi := maxTime(s.Start, a), minTime(s.End, b)
		if hi.After(lo) {
			total += hi.Sub(lo).Seconds()
		}
	}
	return total
}

// runOutsideSeconds is RUN time inside the Bangkok day that no closed session
// covers.
func runOutsideSeconds(date string, closed []Session, states []StateInterval) float64 {
	day, err := time.ParseInLocation(time.DateOnly, date, Bangkok)
	if err != nil {
		return 0
	}
	dayEnd := day.AddDate(0, 0, 1)
	var covered []span
	for _, s := range closed {
		covered = append(covered, span{s.StartedAt, *s.EndedAt})
	}
	slices.SortFunc(covered, func(x, y span) int { return x.a.Compare(y.a) })
	var union []span
	for _, c := range covered {
		if n := len(union); n > 0 && !c.a.After(union[n-1].b) {
			union[n-1].b = maxTime(union[n-1].b, c.b)
			continue
		}
		union = append(union, c)
	}
	var total float64
	for _, s := range states {
		if s.State != "RUN" {
			continue
		}
		lo, hi := maxTime(s.Start, day), minTime(s.End, dayEnd)
		if !hi.After(lo) {
			continue
		}
		total += hi.Sub(lo).Seconds()
		for _, u := range union {
			l, h := maxTime(lo, u.a), minTime(hi, u.b)
			if h.After(l) {
				total -= h.Sub(l).Seconds()
			}
		}
	}
	return math.Max(0, total)
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
