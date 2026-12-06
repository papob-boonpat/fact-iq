package reconcile

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"factiq/internal/domain"
)

const (
	sessionsTable = "erp_raw_work_sessions"
	plansTable    = "erp_raw_daily_plans"

	// DefaultMaxSession is the longest believable session; a longer one is
	// reported as a missing clock-out.
	DefaultMaxSession = 16 * time.Hour
)

// DefaultRules returns the five A01 rules.
func DefaultRules() []Rule {
	return []Rule{
		NoOutTime{MaxDuration: DefaultMaxSession},
		OverlapMC{},
		NoQtyNote{},
		DupJob{},
		NoMC{},
	}
}

// onDay reports whether the session belongs to the production date of day.
func onDay(s Session, date string) bool { return DateOf(s.StartedAt) == date }

func startedPtr(t time.Time) *time.Time { return &t }

func sessionIssue(t domain.IssueType, s Session, detail string) Issue {
	return Issue{
		Type: t, SourceTable: sessionsTable, RowID: s.RowID,
		LotNo: s.Key.LotNo, MachineCode: s.MachineCode,
		EmployeeID: s.EmployeeID, EmployeeName: s.EmployeeName,
		StartedAt: startedPtr(s.StartedAt), Detail: detail,
	}
}

// NoOutTime flags a session with no clock-out that started before today
// (Bangkok), or one that lasted longer than MaxDuration.
type NoOutTime struct{ MaxDuration time.Duration }

func (NoOutTime) Type() domain.IssueType { return domain.IssueNoOutTime }

func (r NoOutTime) Detect(now time.Time, in Input) []Issue {
	today := DateOf(now)
	var out []Issue
	for _, s := range in.MachineSessions {
		if !onDay(s, in.Day.Date) {
			continue
		}
		switch {
		case s.EndedAt == nil && DateOf(s.StartedAt) < today:
			out = append(out, sessionIssue(r.Type(), s, "สแกนเข้างานแล้ว แต่ยังไม่พบเวลาสแกนออก"))
		case s.EndedAt != nil && r.MaxDuration > 0 && s.EndedAt.Sub(s.StartedAt) > r.MaxDuration:
			out = append(out, sessionIssue(r.Type(), s,
				fmt.Sprintf("ระยะเวลาสแกนยาวผิดปกติ %.1f ชั่วโมง (เกิน %.0f ชั่วโมง)",
					s.EndedAt.Sub(s.StartedAt).Hours(), r.MaxDuration.Hours())))
		}
	}
	return out
}

// OverlapMC flags closed sessions on one machine whose [start, end) intersect.
// Touching ends do not overlap. Every involved row is reported once, with the
// rows it collides with in RelatedRowIDs.
type OverlapMC struct{}

func (OverlapMC) Type() domain.IssueType { return domain.IssueOverlapMC }

func (r OverlapMC) Detect(_ time.Time, in Input) []Issue {
	var out []Issue
	for i, a := range in.MachineSessions {
		if a.EndedAt == nil || !onDay(a, in.Day.Date) {
			continue
		}
		var related []string
		for j, b := range in.MachineSessions {
			if i == j || b.EndedAt == nil {
				continue
			}
			if a.StartedAt.Before(*b.EndedAt) && b.StartedAt.Before(*a.EndedAt) {
				related = append(related, b.RowID)
			}
		}
		if len(related) == 0 {
			continue
		}
		slices.Sort(related)
		issue := sessionIssue(r.Type(), a, fmt.Sprintf("ลงเวลาซ้อนบนเครื่องเดียว (%s–%s) ซ้อนกับอีก %d รายการ",
			a.StartedAt.In(Bangkok).Format("15:04"), a.EndedAt.In(Bangkok).Format("15:04"), len(related)))
		issue.RelatedRowIDs = related
		out = append(out, issue)
	}
	return out
}

// NoQtyNote flags a closed session with a zero or missing quantity and no note.
type NoQtyNote struct{}

func (NoQtyNote) Type() domain.IssueType { return domain.IssueNoQtyNote }

func (r NoQtyNote) Detect(_ time.Time, in Input) []Issue {
	var out []Issue
	for _, s := range in.MachineSessions {
		if s.EndedAt == nil || !onDay(s, in.Day.Date) {
			continue
		}
		if (s.FinishQty == nil || *s.FinishQty == 0) && (s.Note == nil || strings.TrimSpace(*s.Note) == "") {
			out = append(out, sessionIssue(r.Type(), s, "จำนวนชิ้น = 0 และไม่มีหมายเหตุแจ้งหยุด/ตั้งเครื่อง"))
		}
	}
	return out
}

// DupJob lists every plan row of a job_no that appears on more than one row.
type DupJob struct{}

func (DupJob) Type() domain.IssueType { return domain.IssueDuplicateJob }

func (r DupJob) Detect(_ time.Time, in Input) []Issue {
	byJob := map[string][]Plan{}
	for _, p := range in.Plans {
		if p.JobNo != "" {
			byJob[p.JobNo] = append(byJob[p.JobNo], p)
		}
	}
	var out []Issue
	for job, rows := range byJob {
		if len(rows) < 2 {
			continue
		}
		for _, p := range rows {
			var related []string
			for _, o := range rows {
				if o.RowID != p.RowID {
					related = append(related, o.RowID)
				}
			}
			slices.Sort(related)
			out = append(out, Issue{
				Type: r.Type(), SourceTable: plansTable, RowID: p.RowID, RelatedRowIDs: related,
				LotNo: job, MachineCode: p.MachineCode,
				StartedAt: p.PlanDate,
				Detail:    fmt.Sprintf("JobNo %s ปรากฏซ้ำ %d แถวในแผนผลิต", job, len(rows)),
			})
		}
	}
	slices.SortFunc(out, func(a, b Issue) int { return strings.Compare(a.RowID, b.RowID) })
	return out
}

// NoMC flags plan rows that carry no machine code.
type NoMC struct{}

func (NoMC) Type() domain.IssueType { return domain.IssueNoMachine }

func (r NoMC) Detect(_ time.Time, in Input) []Issue {
	var out []Issue
	for _, p := range in.Plans {
		if p.MachineCode == "" {
			out = append(out, Issue{
				Type: r.Type(), SourceTable: plansTable, RowID: p.RowID,
				LotNo: p.JobNo, StartedAt: p.PlanDate,
				Detail: "ไม่พบรหัสเครื่องในแผนผลิต ERP",
			})
		}
	}
	return out
}
