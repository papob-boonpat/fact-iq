package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"factiq/internal/domain"
	"factiq/internal/oee"
	"factiq/internal/privacy"
)

type Machines struct {
	repo MachineRepository
}

func NewMachines(repo MachineRepository) *Machines {
	return &Machines{repo: repo}
}

// Resolve returns the machine a request is about: code when given and known,
// otherwise the default machine.
func (s *Machines) Resolve(ctx context.Context, code string) (string, error) {
	codes, err := s.repo.MachineCodes(ctx)
	if err != nil {
		return "", fmt.Errorf("load machines: %w", err)
	}
	if len(codes) == 0 {
		return "", errors.New("no machines configured")
	}
	if code == "" {
		return codes[0], nil
	}
	if !slices.Contains(codes, code) {
		return "", &domain.InputError{Field: "machine", Message: "ไม่รู้จักเครื่องที่เลือก"}
	}
	return code, nil
}

// Detail returns the daily view (M02). An empty date selects the default day;
// any other date must be one of the days that have a timeline.
func (s *Machines) Detail(ctx context.Context, machine, date string, viewer domain.User) (domain.M02DetailResponse, error) {
	var none domain.M02DetailResponse
	if date != "" {
		if err := domain.ValidateDate(date); err != nil {
			return none, err
		}
	}

	records, err := s.repo.DailyRecords(ctx, machine)
	if err != nil {
		return none, fmt.Errorf("load daily records: %w", err)
	}
	dates, err := s.repo.TimelineDates(ctx, machine)
	if err != nil {
		return none, fmt.Errorf("load timeline dates: %w", err)
	}
	if len(dates) == 0 {
		// A machine with no recorded days yet is an empty page, not a fault.
		return domain.M02DetailResponse{
			AvailableDates: []string{}, KPIs: []domain.KPICard{}, MachineRow: []domain.GanttSegment{},
			ERPRow: []domain.GanttSegment{}, ERPScans: []domain.ERPScanRow{}, Pareto: []domain.ParetoReason{},
		}, nil
	}

	if date == "" {
		date = dates[0]
	} else if !slices.Contains(dates, date) {
		return none, &domain.InputError{Field: "date", Message: "ไม่มีข้อมูลไทม์ไลน์ของวันที่เลือก"}
	}
	// A listed day without a record is a data fault, not a caller error.
	record, ok := findByDate(records, date)
	if !ok {
		return none, fmt.Errorf("daily record %s: %w", date, domain.ErrNotFound)
	}

	timeline, err := s.repo.Timeline(ctx, machine, record.Date)
	if err != nil {
		return none, fmt.Errorf("load timeline: %w", err)
	}
	scans, err := s.repo.ERPScans(ctx, machine, record.Date)
	if err != nil {
		return none, fmt.Errorf("load ERP scans: %w", err)
	}
	for i := range scans {
		scans[i].Operator = privacy.MaskThaiName(scans[i].Operator, viewer.CanViewPII)
	}
	pareto, err := s.repo.ParetoReasons(ctx, machine)
	if err != nil {
		return none, fmt.Errorf("load stop reasons: %w", err)
	}
	totalStop := 0
	for _, p := range pareto {
		totalStop += p.Minutes
	}

	day := oee.ComputeDaily(record)
	plannedMin := day.PlannedMin + day.OTMin

	// Until the QC result is complete, the note says why instead of the formula.
	qualityNote := string(day.QStatus)
	if day.QStatus == domain.QCStatusComplete {
		qualityNote = "ของดี ÷ ยอดผลิต"
	}
	// Some days have a quantity but no scan details; "0 scans" would mislead.
	qtyNote := "ยอดสแกนจาก Today ERP"
	if len(scans) > 0 {
		qtyNote = fmt.Sprintf("%d รอบสแกน", len(scans))
	}

	return domain.M02DetailResponse{
		Date:           record.Date,
		AvailableDates: dates,
		KPIs: []domain.KPICard{
			{Key: "a", Label: "A · เดินเครื่อง", Value: formatPct(day.Availability), Note: "เวลาเดิน ÷ เวลาตามแผน", DataSource: domain.SourceSimulated},
			{Key: "p", Label: "P · ความเร็ว", Value: formatPct(day.Performance), Note: "เทียบเวลามาตรฐาน", DataSource: domain.SourceSimulated},
			{Key: "q", Label: "Q · คุณภาพ", Value: formatPct(day.Quality), Note: qualityNote, DataSource: domain.SourceReal},
			{Key: "run", Label: "นาทีเดิน / ตามแผน", Value: fmt.Sprintf("%.0f / %.0f", day.RunMin, plannedMin), Note: fmt.Sprintf("รวม OT %.0f นาที", day.OTMin), DataSource: domain.SourceSimulated},
			{Key: "qty", Label: "ชิ้นจาก ERP", Value: fmt.Sprintf("%d", day.Qty), Note: qtyNote, DataSource: domain.SourceReal},
		},
		MachineRow:   timeline.MachineRow,
		ERPRow:       timeline.ERPRow,
		ERPScans:     scans,
		Pareto:       pareto,
		TotalStopMin: totalStop,
	}, nil
}

// Comparison returns ERP time versus machine run time (M03).
func (s *Machines) Comparison(ctx context.Context, machine string) (domain.M03ComparisonResponse, error) {
	monthly, err := s.repo.MonthlyComparison(ctx, machine)
	if err != nil {
		return domain.M03ComparisonResponse{}, fmt.Errorf("load monthly comparison: %w", err)
	}

	resp := domain.M03ComparisonResponse{Monthly: monthly}
	for _, m := range monthly {
		resp.TotalERPMin += m.ERPMin
		resp.TotalRunMin += m.RunMin
		resp.TotalLostMin += m.LostMin
	}
	if resp.TotalERPMin > 0 {
		// Truncated (not rounded) to 1 decimal.
		resp.TotalDiffPct = float64(int(float64(resp.TotalLostMin)/float64(resp.TotalERPMin)*1000)) / 10.0
	}
	if len(monthly) > 0 {
		peak := slices.MaxFunc(monthly, func(a, b domain.M03MonthlyRow) int {
			return cmp.Compare(a.DiffPct, b.DiffPct)
		})
		resp.PeakMonth = fmt.Sprintf("สูงสุด %s %.1f%%", peak.ShortLabel, peak.DiffPct)
	}
	return resp, nil
}

func findByDate(records []domain.DailyRecord, date string) (domain.DailyRecord, bool) {
	i := slices.IndexFunc(records, func(r domain.DailyRecord) bool { return r.Date == date })
	if i < 0 {
		return domain.DailyRecord{}, false
	}
	return records[i], true
}
