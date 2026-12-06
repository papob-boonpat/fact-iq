package ingest

import (
	"sync"
	"time"
)

// Interval is a stretch of one state. An open interval has End at the last
// moment the machine was heard from (or, for UNKNOWN, the last check).
type Interval struct {
	MachineCode string
	Start, End  time.Time
	State       string
}

// MaxClockSkew is how far a device clock may differ from ours before its
// timestamps are replaced by the receive time.
const MaxClockSkew = 5 * time.Minute

// Tracker keeps the open interval of every machine in memory and decides, from messages and from silence, where intervals start and
// end. It does no I/O: it returns what must be persisted.
//
//	state change          close the open interval, open the new one at the message time
//	silence > timeout     close at the last heartbeat, open UNKNOWN from there
//	message after silence close UNKNOWN at the message time, open the new one
//
// Time not covered by any interval is UNKNOWN, and RUN/STOP are never assumed
// across a gap.
type Tracker struct {
	mu      sync.Mutex
	timeout time.Duration
	open    map[string]*Interval
}

func NewTracker(timeout time.Duration) *Tracker {
	return &Tracker{timeout: timeout, open: map[string]*Interval{}}
}

// Restore seeds the open interval of a machine after a restart.
func (t *Tracker) Restore(iv Interval) {
	t.mu.Lock()
	defer t.mu.Unlock()
	cp := iv
	t.open[iv.MachineCode] = &cp
}

// Export copies the open intervals, so a failed write can be undone with Import.
func (t *Tracker) Export() map[string]Interval {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make(map[string]Interval, len(t.open))
	for k, v := range t.open {
		out[k] = *v
	}
	return out
}

// Import replaces the open intervals with a copy made by Export.
func (t *Tracker) Import(saved map[string]Interval) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.open = make(map[string]*Interval, len(saved))
	for k, v := range saved {
		iv := v
		t.open[k] = &iv
	}
}

// Change lists the intervals to write: Closed are final, Open is the one now in
// progress (upsert it, its End moves forward).
type Change struct {
	Closed []Interval
	Open   *Interval
	// Transition is true when the machine switched state, for machine_state_events.
	Transition bool
}

// Observe records a heartbeat with its state. at must already be corrected for
// clock skew. A reading older than the open interval's end is out of order: it
// changes nothing and ok is false (its raw row is still stored by the caller).
func (t *Tracker) Observe(machine string, state string, at time.Time) (c Change, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	cur := t.open[machine]
	if cur == nil {
		t.open[machine] = &Interval{MachineCode: machine, Start: at, End: at, State: state}
		return Change{Open: copyOf(t.open[machine]), Transition: true}, true
	}
	if at.Before(cur.End) {
		return Change{}, false
	}
	// Silence since the last heartbeat that this reading ends.
	if cur.State != StateUnknown && at.Sub(cur.End) > t.timeout {
		closed := *cur
		c.Closed = append(c.Closed, closed, Interval{MachineCode: machine, Start: cur.End, End: at, State: StateUnknown})
		*cur = Interval{MachineCode: machine, Start: at, End: at, State: state}
		c.Open, c.Transition = copyOf(cur), true
		return c, true
	}
	if cur.State == StateUnknown {
		c.Closed = append(c.Closed, Interval{MachineCode: machine, Start: cur.Start, End: at, State: StateUnknown})
		*cur = Interval{MachineCode: machine, Start: at, End: at, State: state}
		c.Open, c.Transition = copyOf(cur), true
		return c, true
	}
	if cur.State != state {
		c.Closed = append(c.Closed, Interval{MachineCode: machine, Start: cur.Start, End: at, State: cur.State})
		*cur = Interval{MachineCode: machine, Start: at, End: at, State: state}
		c.Open, c.Transition = copyOf(cur), true
		return c, true
	}
	cur.End = at
	c.Open = copyOf(cur)
	return c, true
}

// Sweep is called on a timer. Every machine silent for longer than the timeout
// moves to UNKNOWN from its last heartbeat; machines already UNKNOWN have their
// open interval extended to now.
func (t *Tracker) Sweep(now time.Time) []Change {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []Change
	for machine, cur := range t.open {
		switch {
		case cur.State == StateUnknown:
			if now.After(cur.End) {
				cur.End = now
				out = append(out, Change{Open: copyOf(cur)})
			}
		case now.Sub(cur.End) > t.timeout:
			closed := *cur
			*cur = Interval{MachineCode: machine, Start: closed.End, End: now, State: StateUnknown}
			out = append(out, Change{Closed: []Interval{closed}, Open: copyOf(cur), Transition: true})
		}
	}
	return out
}

func copyOf(iv *Interval) *Interval { c := *iv; return &c }
