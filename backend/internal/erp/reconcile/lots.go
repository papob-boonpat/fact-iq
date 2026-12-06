package reconcile

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"factiq/internal/erp/staging"
)

// StandardResolver implements Standards.
type StandardResolver struct{}

// StdCTMin prefers the most specific part_standards entry valid on date: one
// for this machine over one for any machine, then the latest valid_from. The
// plan row's own std_ct_min is the fallback. nil means no standard.
func (StandardResolver) StdCTMin(entries []PartStandard, key LotKey, machineCode, date string, plans []Plan) *float64 {
	var best *PartStandard
	for i := range entries {
		e := &entries[i]
		if e.PartNo != key.PartNo || e.ProcessName != key.ProcessName || e.ValidFrom > date ||
			(e.MachineCode != "" && e.MachineCode != machineCode) {
			continue
		}
		if best == nil || moreSpecific(*e, *best) {
			best = e
		}
	}
	if best != nil {
		v := best.StdCTMin
		return &v
	}
	for _, p := range plans {
		if p.StdCTMin != nil && *p.StdCTMin > 0 {
			v := *p.StdCTMin
			return &v
		}
	}
	return nil
}

// moreSpecific reports whether a beats b: machine-specific first, then the
// later valid_from.
func moreSpecific(a, b PartStandard) bool {
	am, bm := a.MachineCode != "", b.MachineCode != ""
	if am != bm {
		return am
	}
	return a.ValidFrom > b.ValidFrom
}

// Consolidator implements LotConsolidator.
type Consolidator struct{}

type groupKey struct{ date, machine string }

// Build produces the production lots of one machine day, each with its
// operators. Only the sessions that started on the day belong to it; QC is
// allocated over every (date, machine) group of the lot by share of finish_qty.
func (Consolidator) Build(in Input, quality []LotQuality, timeline Timeline, standards Standards) []ProductionLot {
	byKey := map[LotKey][]Session{}
	for _, s := range in.MachineSessions {
		if s.MachineCode == in.Day.MachineCode && DateOf(s.StartedAt) == in.Day.Date {
			byKey[s.Key] = append(byKey[s.Key], s)
		}
	}
	qualityOf := map[LotKey]LotQuality{}
	for _, q := range quality {
		qualityOf[q.Key] = q
	}
	timeOf := map[LotKey]TimeShare{}
	for _, t := range timeline.PerLot {
		timeOf[t.Key] = t
	}

	keys := make([]LotKey, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y LotKey) int {
		return cmp.Or(strings.Compare(x.LotNo, y.LotNo), strings.Compare(x.PartNo, y.PartNo), strings.Compare(x.ProcessName, y.ProcessName))
	})

	lots := make([]ProductionLot, 0, len(keys))
	for _, key := range keys {
		sessions := byKey[key]
		plans := plansFor(in.Plans, key)
		std := standards.StdCTMin(in.PartStandards, key, in.Day.MachineCode, in.Day.Date, plans)

		lot := ProductionLot{
			ProductionDate: in.Day.Date, MachineCode: in.Day.MachineCode, Key: key,
			SessionCount: len(sessions), StdCTMin: std,
			Time: timeOf[key], State: QCPending,
		}
		lot.Time.ProductionDate, lot.Time.Key = in.Day.Date, key
		lot.PlannedQty, lot.PlanStatus = consolidatePlans(plans)

		lot.FirstStartedAt = sessions[0].StartedAt
		for _, s := range sessions {
			if s.StartedAt.Before(lot.FirstStartedAt) {
				lot.FirstStartedAt = s.StartedAt
			}
			if s.EndedAt == nil {
				lot.UnclosedCount++
			} else if lot.LastEndedAt == nil || s.EndedAt.After(*lot.LastEndedAt) {
				e := *s.EndedAt
				lot.LastEndedAt = &e
			}
			lot.FinishQty = addQty(lot.FinishQty, s.FinishQty)
			if s.EndedAt != nil && std != nil && s.FinishQty != nil {
				lot.RatedQty += *s.FinishQty
			}
		}
		if std != nil {
			ideal := round2(float64(lot.RatedQty) * *std)
			lot.IdealMin = &ideal
			lot.RatedRunMin = lot.Time.RunMin
		}

		q, hasQ := qualityOf[key]
		if hasQ {
			lot.State = q.State
		}
		feed, ng, share := allocateQC(in.LotSessions, key, in.Day, q, hasQ)
		lot.QCShare, lot.FeedQty, lot.NGQty = share, feed, ng

		lot.Operators = buildOperators(in, sessions, key, std, lot)
		lots = append(lots, lot)
	}
	return lots
}

// plansFor selects the plan rows of a lot: the job_no equals lot_no, narrowed
// by part and process when the plan row has them.
func plansFor(all []Plan, key LotKey) []Plan {
	var out []Plan
	for _, p := range all {
		if p.JobNo != key.LotNo {
			continue
		}
		if p.PartNo != "" && p.PartNo != key.PartNo {
			continue
		}
		if p.ProcessName != "" && p.ProcessName != key.ProcessName {
			continue
		}
		out = append(out, p)
	}
	return out
}

// consolidatePlans counts plan rows identical in date, machine, part, process
// and quantity once and sums the differing ones. More than one row marks the
// lot DUPLICATE_JOB.
func consolidatePlans(plans []Plan) (*int64, string) {
	if len(plans) == 0 {
		return nil, "MISSING"
	}
	seen := map[string]bool{}
	var total int64
	var any bool
	for _, p := range plans {
		d := ""
		if p.PlanDate != nil {
			d = p.PlanDate.Format(time.DateOnly)
		}
		q := "nil"
		if p.PlannedQty != nil {
			q = strconv.FormatInt(*p.PlannedQty, 10)
		}
		id := strings.Join([]string{d, p.MachineCode, p.PartNo, p.ProcessName, q}, "|")
		if seen[id] {
			continue
		}
		seen[id] = true
		if p.PlannedQty != nil {
			total += *p.PlannedQty
			any = true
		}
	}
	status := "OK"
	if len(plans) > 1 {
		status = "DUPLICATE_JOB"
	}
	if !any {
		return nil, status
	}
	return &total, status
}

func addQty(sum, v *int64) *int64 {
	if v == nil {
		return sum
	}
	if sum == nil {
		x := *v
		return &x
	}
	x := *sum + *v
	return &x
}

// allocateQC splits a COMPLETE lot's feed and defects over all its (date,
// machine) groups by share of finish_qty, with largest remainder rounding so
// the parts add back to the lot totals. It returns nothing when the lot is not
// complete or its total finish_qty is 0 or unknown.
func allocateQC(all []Session, key LotKey, day staging.MachineDay, q LotQuality, hasQ bool) (feed, ng *int64, share *float64) {
	if !hasQ || q.State != QCComplete || q.FeedQty == nil || q.NGQty == nil {
		return nil, nil, nil
	}
	groups := map[groupKey]int64{}
	var total int64
	for _, s := range all {
		if s.Key != key {
			continue
		}
		var n int64
		if s.FinishQty != nil {
			n = *s.FinishQty
		}
		groups[groupKey{DateOf(s.StartedAt), s.MachineCode}] += n
		total += n
	}
	if total <= 0 {
		return nil, nil, nil
	}
	own := groupKey{day.Date, day.MachineCode}
	if _, ok := groups[own]; !ok {
		return nil, nil, nil
	}
	order := make([]groupKey, 0, len(groups))
	for g := range groups {
		order = append(order, g)
	}
	slices.SortFunc(order, func(x, y groupKey) int {
		return cmp.Or(strings.Compare(x.date, y.date), strings.Compare(x.machine, y.machine))
	})
	weights := make([]int64, len(order))
	for i, g := range order {
		weights[i] = groups[g]
	}
	idx := slices.Index(order, own)
	f := apportion(*q.FeedQty, weights, total)[idx]
	n := apportion(*q.NGQty, weights, total)[idx]
	if n > f { // rounding must never make defects exceed the inspected pieces
		n = f
	}
	sh := float64(groups[own]) / float64(total)
	return &f, &n, &sh
}

// apportion divides amount over weights (summing to total) by the largest
// remainder method; the result adds back to amount.
func apportion(amount int64, weights []int64, total int64) []int64 {
	out := make([]int64, len(weights))
	type rem struct {
		i int
		r int64
	}
	rems := make([]rem, len(weights))
	var given int64
	for i, w := range weights {
		out[i] = amount * w / total
		given += out[i]
		rems[i] = rem{i, amount * w % total}
	}
	slices.SortStableFunc(rems, func(a, b rem) int { return cmp.Compare(b.r, a.r) })
	for k := int64(0); k < amount-given; k++ {
		out[rems[k].i]++
	}
	return out
}

// buildOperators breaks one lot row down by operator. Each operator keeps the
// full length of their own intervals, so concurrent operators are not reduced.
func buildOperators(in Input, sessions []Session, key LotKey, std *float64, lot ProductionLot) []OperatorShare {
	people := map[string]bool{}
	var lotTotal int64
	for _, s := range in.LotSessions {
		if s.Key != key {
			continue
		}
		people[s.EmployeeID] = true
		if s.FinishQty != nil {
			lotTotal += *s.FinishQty
		}
	}
	solo := len(people) <= 1

	byEmp := map[string][]Session{}
	for _, s := range sessions {
		byEmp[s.EmployeeID] = append(byEmp[s.EmployeeID], s)
	}
	ids := make([]string, 0, len(byEmp))
	for id := range byEmp {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	var groupFinish int64
	if lot.FinishQty != nil {
		groupFinish = *lot.FinishQty
	}
	ops := make([]OperatorShare, 0, len(ids))
	for _, id := range ids {
		ss := byEmp[id]
		op := OperatorShare{EmployeeID: id, EmployeeName: ss[0].EmployeeName, Solo: solo}
		var spans []span
		var finish int64 // every session of the operator: the share of the lot's QC
		for _, s := range ss {
			if s.FinishQty != nil {
				finish += *s.FinishQty
			}
			// Operator metrics use only closed sessions with output and time.
			if !countsForOperator(s) {
				continue
			}
			op.SessionCount++
			op.FinishQty = addQty(op.FinishQty, s.FinishQty)
			spans = append(spans, span{s.StartedAt, *s.EndedAt})
			if std != nil {
				op.RatedQty += *s.FinishQty
			}
		}
		if op.SessionCount == 0 {
			continue
		}
		op.WorkMin = round2(unionSeconds(spans) / 60)
		if std != nil {
			op.RatedWorkMin = op.WorkMin
			ideal := round2(float64(op.RatedQty) * *std)
			op.IdealMin = &ideal
		}
		if lotTotal > 0 {
			sh := float64(finish) / float64(lotTotal)
			op.QCShare = &sh
		}
		if lot.FeedQty != nil && lot.NGQty != nil && groupFinish > 0 {
			f := float64(*lot.FeedQty) * float64(finish) / float64(groupFinish)
			n := float64(*lot.NGQty) * float64(finish) / float64(groupFinish)
			op.AllocFeedQty, op.AllocNGQty = &f, &n
		}
		ops = append(ops, op)
	}
	return ops
}

// countsForOperator reports whether a session enters the operator metrics: it
// is closed, has a positive duration and reported a positive quantity.
func countsForOperator(s Session) bool {
	return s.EndedAt != nil && s.EndedAt.After(s.StartedAt) && s.FinishQty != nil && *s.FinishQty > 0
}

// unionSeconds is the length of the union of the spans.
func unionSeconds(spans []span) float64 {
	slices.SortFunc(spans, func(x, y span) int { return x.a.Compare(y.a) })
	var total float64
	var cur *span
	for i := range spans {
		s := spans[i]
		if cur != nil && !s.a.After(cur.b) {
			cur.b = maxTime(cur.b, s.b)
			continue
		}
		if cur != nil {
			total += cur.b.Sub(cur.a).Seconds()
		}
		c := s
		cur = &c
	}
	if cur != nil {
		total += cur.b.Sub(cur.a).Seconds()
	}
	return math.Max(0, total)
}
