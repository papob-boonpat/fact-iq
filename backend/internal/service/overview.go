package service

import (
	"context"
	"fmt"
	"slices"

	"factiq/internal/domain"
	"factiq/internal/oee"
)

const (
	defaultOverviewMonth = "2026-09"
	bottomOperatorCount  = 3
)

// Overview composes the landing dashboard (M01) from the other use cases.
type Overview struct {
	repo      MachineRepository
	machines  *Machines
	operators *Operators
	quality   *Quality
}

func NewOverview(repo MachineRepository, machines *Machines, operators *Operators, quality *Quality) *Overview {
	return &Overview{repo: repo, machines: machines, operators: operators, quality: quality}
}

// Get returns period KPIs, the daily bars of month and the preview cards. An
// empty month selects the default; a month without records yields no bars.
func (s *Overview) Get(ctx context.Context, machineCode, month string, viewer domain.User) (domain.M01OverviewResponse, error) {
	var none domain.M01OverviewResponse
	if month != "" {
		if err := domain.ValidateMonth(month); err != nil {
			return none, err
		}
	}

	machine, err := s.repo.Machine(ctx, machineCode)
	if err != nil {
		return none, fmt.Errorf("load machine: %w", err)
	}
	records, err := s.repo.DailyRecords(ctx, machineCode)
	if err != nil {
		return none, fmt.Errorf("load daily records: %w", err)
	}
	month = pickMonth(month, defaultOverviewMonth, records)
	previews, err := s.quickPreviews(ctx, machineCode, records, viewer)
	if err != nil {
		return none, err
	}

	dailyBars := []domain.ComputedDailyOEE{}
	for _, rec := range records {
		if rec.Month == month {
			dailyBars = append(dailyBars, oee.ComputeDaily(rec))
		}
	}
	months, monthlyTable := summarizeByMonth(records)
	total := oee.Aggregate(records)

	return domain.M01OverviewResponse{
		Machine: machine,
		StatusBadges: []string{
			"ข้อมูลครบ",
			fmt.Sprintf("รอ QC %d วัน", total.PendingDays),
			"รอ ERP",
		},
		HeroOEE: domain.KPICard{
			Key:        "oee",
			Label:      "OEE เฉลี่ย",
			Value:      formatPct(total.OEE),
			Note:       fmt.Sprintf("%d วันที่มีผล QC · เฉพาะวันที่มีผล QC ครบ", total.QCCompleteDays),
			DataSource: domain.SourceSimulated,
		},
		KPIs: []domain.KPICard{
			{Key: "a", Label: "A · เดินเครื่อง", Value: formatPct(total.Availability), Note: "เวลาเดิน ÷ เวลาตามแผน", DataSource: domain.SourceSimulated},
			{Key: "p", Label: "P · ความเร็ว", Value: formatPct(total.Performance), Note: "เทียบเวลามาตรฐาน", DataSource: domain.SourceSimulated},
			{Key: "q", Label: "Q · คุณภาพ", Value: formatPct(total.Quality), Note: "ของดี ÷ ยอดผลิตชุดเดียวกัน", DataSource: domain.SourceReal},
			{Key: "days", Label: "วันที่มีงาน", Value: fmt.Sprintf("%d", total.WorkDays), Note: fmt.Sprintf("%d วันรอผล QC", total.PendingDays), DataSource: domain.SourceReal},
		},
		AvailableMonths: months,
		SelectedMonth:   month,
		DailyBars:       dailyBars,
		MonthlyTable:    monthlyTable,
		QuickPreviews:   previews,
	}, nil
}

// summarizeByMonth expects records ordered by date.
func summarizeByMonth(records []domain.DailyRecord) ([]string, []domain.MonthlySummary) {
	months := []string{}
	byMonth := map[string][]domain.DailyRecord{}
	for _, rec := range records {
		if _, seen := byMonth[rec.Month]; !seen {
			months = append(months, rec.Month)
		}
		byMonth[rec.Month] = append(byMonth[rec.Month], rec)
	}

	table := make([]domain.MonthlySummary, 0, len(months))
	for _, m := range months {
		recs := byMonth[m]
		agg := oee.Aggregate(recs)
		status := "มีผล QC ครบ"
		if agg.PendingDays > 0 {
			status = fmt.Sprintf("รอผล QC (%d วัน)", agg.PendingDays)
		}
		table = append(table, domain.MonthlySummary{
			Month:       m,
			MonthLabel:  recs[0].MonthLabel,
			WorkDays:    agg.WorkDays,
			Qty:         agg.TotalQty,
			A:           agg.Availability,
			P:           agg.Performance,
			Q:           agg.Quality,
			OEE:         agg.OEE,
			OEEAP:       agg.OEEAP,
			QStatus:     status,
			PendingDays: agg.PendingDays,
		})
	}
	return months, table
}

// quickPreviews summarises the other screens using their own use cases, so the
// preview figures cannot drift from the full pages.
func (s *Overview) quickPreviews(ctx context.Context, machineCode string, records []domain.DailyRecord, viewer domain.User) (domain.QuickPreviews, error) {
	var none domain.QuickPreviews

	dates, err := s.repo.TimelineDates(ctx, machineCode)
	if err != nil {
		return none, fmt.Errorf("load timeline dates: %w", err)
	}
	var previews domain.QuickPreviews
	if len(dates) > 0 {
		record, _ := findByDate(records, dates[0])
		day := oee.ComputeDaily(record)
		timeline, err := s.repo.Timeline(ctx, machineCode, dates[0])
		if err != nil {
			return none, fmt.Errorf("load timeline: %w", err)
		}
		previews.M02Date = dates[0]
		previews.M02A = day.Availability
		previews.M02P = day.Performance
		previews.M02Q = day.Quality
		previews.M02RunPlan = fmt.Sprintf("%.0f / %.0f (OT %.0f)", day.RunMin, day.PlannedMin+day.OTMin, day.OTMin)
		previews.M02Qty = day.Qty
		previews.M02Segments = timeline.MachineRow
	}

	comparison, err := s.machines.Comparison(ctx, machineCode)
	if err != nil {
		return none, err
	}
	if i := slices.IndexFunc(comparison.Monthly, func(m domain.M03MonthlyRow) bool { return m.Month == defaultOverviewMonth }); i >= 0 {
		m := comparison.Monthly[i]
		previews.M03DiffPct = m.DiffPct
		previews.M03Summary = fmt.Sprintf("ส่วนต่าง %s · %s vs %s นาที", m.MonthLabel, formatThousands(m.ERPMin), formatThousands(m.RunMin))
	}

	operators, err := s.operators.List(ctx, domain.OperatorFilter{Machine: machineCode}, viewer)
	if err != nil {
		return none, err
	}
	// Operators are sorted best first; show the weakest, lowest first.
	bottom := make([]domain.OperatorMetric, 0, bottomOperatorCount)
	// Operators without a percentage (no standard cycle time) are not "weakest".
	for i := len(operators.Operators) - 1; i >= 0 && len(bottom) < bottomOperatorCount; i-- {
		if operators.Operators[i].StdPct != nil {
			bottom = append(bottom, operators.Operators[i])
		}
	}
	previews.U01Bottom3 = bottom

	issues, err := s.quality.Issues(ctx, machineCode, domain.FilterAll, viewer)
	if err != nil {
		return none, err
	}
	previews.A01Total = issues.Total
	for _, summary := range issues.Summaries {
		switch summary.IssueType {
		case domain.IssueNoMachine:
			previews.A01NoMC = summary.Count
		case domain.IssueNoQtyNote:
			previews.A01NoQty = summary.Count
		case domain.IssueOverlapMC:
			previews.A01Overlap = summary.Count
		}
	}

	qc, err := s.quality.QCStatus(ctx, machineCode)
	if err != nil {
		return none, err
	}
	previews.A02Ready = qc.ReadyCount
	previews.A02Pending = qc.PendingCount

	return previews, nil
}

// pickMonth returns requested when given. Otherwise it is preferred if the
// records cover it, else the latest month with records, else preferred.
func pickMonth(requested, preferred string, records []domain.DailyRecord) string {
	if requested != "" {
		return requested
	}
	if len(records) == 0 || slices.ContainsFunc(records, func(r domain.DailyRecord) bool { return r.Month == preferred }) {
		return preferred
	}
	return records[len(records)-1].Month
}
