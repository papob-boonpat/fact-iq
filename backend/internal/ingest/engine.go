package ingest

import (
	"slices"
	"sort"
	"strings"
	"time"

	"factiq/internal/erp/reconcile"
)

// StoredEvent is one event as kept in iot.machine_state_events.
type StoredEvent struct {
	At         time.Time
	Arrived    time.Time // tie-break only
	Category   string
	Transition string
	PartID     string
	LotID      string
	User       string
	Cause      string
}

// Session statuses and close reasons (iot.machine_state_sessions).
const (
	SessOpen          = "OPEN"
	SessClosed        = "CLOSED"
	SessOrphanOff     = "ORPHAN_OFF"
	SessSyntheticDone = "SYNTHETIC_CLOSE"

	CloseOffEvent = "OFF_EVENT"
	ClosePowerOff = "POWER_OFF"
	CloseStale    = "STALE_OPEN"
)

// Session is one On/Off pair of one category. End is nil while open.
type Session struct {
	Machine, Category string
	Start             time.Time
	End               *time.Time
	Status            string
	CloseReason       string
	StartPart         string
	StartLot          string
	EndPart, EndLot   string
	StartUser         string
	EndUser           string
	Cause             string
}

// DurationSec is the length of a closed session.
func (s Session) DurationSec() *int {
	if s.End == nil {
		return nil
	}
	d := int(s.End.Sub(s.Start).Seconds())
	return &d
}

// Interval is a stretch of one state, never crossing Bangkok midnight. The
// last interval of a machine ends at the time of the derivation.
type Interval struct {
	Machine    string
	Start, End time.Time
	State      string
	Cause      string // BREAKDOWN / MINOR_STOP cause; stored as reason_code
	PartID     string
	LotID      string
}

// Counters report how many messages needed a repair rule.
type Counters struct {
	DuplicateOn    int
	OrphanOff      int
	ImpliedPowerOn int
	StaleClosed    int
}

// Result is what Derive returns. Both slices are ordered by start time.
type Result struct {
	Sessions  []Session
	Intervals []Interval
	Counters  Counters
}

// Derive turns one machine's events into sessions and the exclusive timeline.
// It is a pure function of its input: the live path, the stale-state sweep and
// the rebuild all call it, so late, duplicate and re-ordered deliveries give the
// same answer as a clean run.
//
//	Power Off          closes every open child at that time
//	child On twice     the first start is kept (counted)
//	Off without On     a zero-length ORPHAN_OFF session; the span stays unknown
//	Running On, no power  power is implied On
//	open longer than maxOpen (not POWER)  closed at start+maxOpen; the machine is
//	                   UNKNOWN until the next Machine On / Running On
//
// State priority: OFF > PLANNED_BREAK > BREAKDOWN > MINOR_STOP > RUN > IDLE.
// Nothing is assumed before the first event, so that span has no interval.
func Derive(machine string, events []StoredEvent, now time.Time, maxOpen time.Duration) Result {
	evs := slices.Clone(events)
	slices.SortStableFunc(evs, func(a, b StoredEvent) int {
		if c := a.At.Compare(b.At); c != 0 {
			return c
		}
		if ra, rb := transRank(a.Transition), transRank(b.Transition); ra != rb { // Off before On
			return ra - rb
		}
		if c := a.Arrived.Compare(b.Arrived); c != 0 {
			return c
		}
		return strings.Compare(a.Category, b.Category)
	})

	d := &deriver{machine: machine, maxOpen: maxOpen, open: map[string]*Session{}}
	for _, ev := range evs {
		d.expire(ev.At)
		d.apply(ev)
	}
	d.expire(now)
	return d.finish(now)
}

func transRank(t string) int {
	if t == TransOff {
		return 0
	}
	return 1
}

type deriver struct {
	machine string
	maxOpen time.Duration

	sessions []*Session
	open     map[string]*Session // by category
	// power: 0 unknown, 1 on, 2 off. stale: a child timed out, so the powered
	// state can no longer be trusted until the box speaks again.
	power int
	stale bool
	part  string
	lot   string
	cur   *Interval
	done  []Interval
	cnt   Counters
}

func (d *deriver) expire(upTo time.Time) {
	for {
		var first *Session
		for cat, s := range d.open {
			if cat == CatPower {
				continue
			}
			if !s.Start.Add(d.maxOpen).After(upTo) && (first == nil || s.Start.Before(first.Start)) {
				first = s
			}
		}
		if first == nil {
			return
		}
		at := first.Start.Add(d.maxOpen)
		d.closeSession(first, at, "", "", "", SessSyntheticDone, CloseStale)
		d.cnt.StaleClosed++
		d.stale = true
		d.transition(at)
	}
}

func (d *deriver) closeSession(s *Session, at time.Time, part, lot, user, status, reason string) {
	end := at
	s.End, s.Status, s.CloseReason = &end, status, reason
	s.EndPart, s.EndLot, s.EndUser = part, lot, user
	delete(d.open, s.Category)
}

func (d *deriver) newSession(cat string, ev StoredEvent) *Session {
	s := &Session{Machine: d.machine, Category: cat, Start: ev.At, Status: SessOpen,
		StartPart: ev.PartID, StartLot: ev.LotID, StartUser: ev.User, Cause: ev.Cause}
	d.sessions = append(d.sessions, s)
	d.open[cat] = s
	return s
}

func (d *deriver) orphan(cat string, ev StoredEvent) {
	end := ev.At
	d.sessions = append(d.sessions, &Session{Machine: d.machine, Category: cat, Start: ev.At, End: &end, Status: SessOrphanOff,
		StartPart: ev.PartID, StartLot: ev.LotID, StartUser: ev.User, EndPart: ev.PartID, EndLot: ev.LotID, EndUser: ev.User, Cause: ev.Cause})
	d.cnt.OrphanOff++
}

func (d *deriver) apply(ev StoredEvent) {
	d.part, d.lot = ev.PartID, ev.LotID
	cat := ev.Category
	switch {
	case cat == CatPower && ev.Transition == TransOn:
		d.stale = false
		if s := d.open[CatPower]; s != nil {
			d.cnt.DuplicateOn++
			break
		}
		d.power = 1
		d.newSession(CatPower, ev)
	case cat == CatPower: // Off: every open child ends with the power
		for _, c := range []string{CatRunning, CatMinorStop, CatBreakdown, CatPlannedBreak} {
			if s := d.open[c]; s != nil {
				d.closeSession(s, ev.At, ev.PartID, ev.LotID, ev.User, SessClosed, ClosePowerOff)
			}
		}
		if s := d.open[CatPower]; s != nil {
			d.closeSession(s, ev.At, ev.PartID, ev.LotID, ev.User, SessClosed, CloseOffEvent)
		} else {
			d.orphan(CatPower, ev)
		}
		d.power, d.stale = 2, false
	case ev.Transition == TransOn:
		if cat == CatRunning {
			d.stale = false
			if d.open[CatPower] == nil || d.power != 1 { // a running machine is powered
				d.cnt.ImpliedPowerOn++
				d.power = 1
				if d.open[CatPower] == nil {
					d.newSession(CatPower, ev)
				}
			}
		}
		if s := d.open[cat]; s != nil {
			d.cnt.DuplicateOn++
			if s.Cause == "" {
				s.Cause = ev.Cause
			}
			break
		}
		d.newSession(cat, ev)
	default: // child Off
		if s := d.open[cat]; s != nil {
			if s.Cause == "" {
				s.Cause = ev.Cause
			}
			d.closeSession(s, ev.At, ev.PartID, ev.LotID, ev.User, SessClosed, CloseOffEvent)
		} else {
			d.orphan(cat, ev)
		}
	}
	d.transition(ev.At)
}

// effective resolves the open flags into one state.
func (d *deriver) effective() (state, cause string) {
	switch {
	case d.power == 2:
		return StateOff, ""
	case d.open[CatPlannedBreak] != nil:
		return StatePlannedBreak, ""
	case d.open[CatBreakdown] != nil:
		return StateBreakdown, d.open[CatBreakdown].Cause
	case d.open[CatMinorStop] != nil:
		return StateMinorStop, d.open[CatMinorStop].Cause
	case d.open[CatRunning] != nil:
		return StateRun, ""
	case d.power == 1 && !d.stale:
		return StateIdle, ""
	}
	return StateUnknown, ""
}

// transition closes the current interval and opens a new one when the state,
// its cause or the part/lot changed at time t.
func (d *deriver) transition(t time.Time) {
	state, cause := d.effective()
	if d.cur != nil && d.cur.State == state && d.cur.Cause == cause && d.cur.PartID == d.part && d.cur.LotID == d.lot {
		return
	}
	if d.cur != nil {
		if t.After(d.cur.Start) {
			d.cur.End = t
			d.done = append(d.done, *d.cur)
		}
	}
	d.cur = &Interval{Machine: d.machine, Start: t, State: state, Cause: cause, PartID: d.part, LotID: d.lot}
}

func (d *deriver) finish(now time.Time) Result {
	ivs := d.done
	if d.cur != nil {
		end := now
		if end.Before(d.cur.Start) {
			end = d.cur.Start
		}
		d.cur.End = end
		ivs = append(ivs, *d.cur)
	}
	var out []Interval
	for _, iv := range ivs {
		out = append(out, splitAtMidnight(iv)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })

	sessions := make([]Session, len(d.sessions))
	for i, s := range d.sessions {
		sessions[i] = *s
	}
	sort.SliceStable(sessions, func(i, j int) bool { return sessions[i].Start.Before(sessions[j].Start) })
	return Result{Sessions: sessions, Intervals: out, Counters: d.cnt}
}

// splitAtMidnight cuts an interval at every Asia/Bangkok midnight, so a day is
// always covered by intervals that start within a day of it. Zero-length
// pieces are dropped.
func splitAtMidnight(iv Interval) []Interval {
	var out []Interval
	for iv.End.After(iv.Start) {
		local := iv.Start.In(reconcile.Bangkok)
		next := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, reconcile.Bangkok)
		piece := iv
		if next.Before(iv.End) {
			piece.End = next
		}
		out = append(out, piece)
		if !next.Before(iv.End) {
			break
		}
		iv.Start = next
	}
	return out
}
