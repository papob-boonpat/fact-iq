package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"factiq/internal/domain"
	"factiq/internal/oee"
	"factiq/internal/privacy"
)

const defaultReportMonth = "2026-10"

// Reports builds the R01 datasets. It reads operator and quality data through
// their services, so that those figures and their masking match the other views.
type Reports struct {
	machines  MachineRepository
	operators *Operators
	quality   *Quality
}

func NewReports(machines MachineRepository, operators *Operators, quality *Quality) *Reports {
	return &Reports{machines: machines, operators: operators, quality: quality}
}

// Build returns one dataset as a table, with operator names masked according to
// the viewer's permissions. An empty dataset or month selects the default. A
// month without records yields no rows; datasets that are not monthly ignore the
// month, though it must still be well formed.
func (s *Reports) Build(ctx context.Context, machineCode, dataset, month string, viewer domain.User) (domain.R01ReportResponse, error) {
	var none domain.R01ReportResponse
	selected := domain.Dataset(cmp.Or(dataset, string(domain.DatasetOEEDaily)))
	if !selected.Known() {
		return none, &domain.InputError{Field: "dataset", Message: "ไม่รู้จักชุดข้อมูลที่เลือก"}
	}
	if month != "" {
		if err := domain.ValidateMonth(month); err != nil {
			return none, err
		}
	}

	machine, err := s.machines.Machine(ctx, machineCode)
	if err != nil {
		return none, fmt.Errorf("load machine: %w", err)
	}
	if month == "" {
		records, err := s.machines.DailyRecords(ctx, machineCode)
		if err != nil {
			return none, fmt.Errorf("load daily records: %w", err)
		}
		month = pickMonth("", defaultReportMonth, records)
	}

	resp := domain.R01ReportResponse{Dataset: selected, Month: month, Monthly: selected.Monthly()}
	period := month
	if !resp.Monthly {
		resp.Month, period = "", "all"
	}
	resp.Filename = fmt.Sprintf("factiq_%s_%s_%s.csv", selected, machine.Code, period)

	switch selected {
	case domain.DatasetOEEDaily:
		err = s.oeeDaily(ctx, machine.Code, &resp)
	case domain.DatasetERPScans:
		err = s.erpScans(ctx, &resp, machine.Code, viewer)
	case domain.DatasetOperators:
		err = s.operatorTotals(ctx, machine.Code, &resp, viewer)
	case domain.DatasetDataIssues:
		err = s.dataIssues(ctx, machine.Code, &resp, viewer)
	case domain.DatasetQCLots:
		err = s.qcLots(ctx, machine.Code, &resp)
	default:
		err = fmt.Errorf("no builder for dataset %q", selected)
	}
	if err != nil {
		return none, err
	}
	if len(resp.Rows) == 0 {
		resp.EmptyMessage = "ไม่มีข้อมูลในเดือนที่เลือก — ปุ่มดาวน์โหลดถูกปิดไว้"
	}
	return resp, nil
}

func (s *Reports) oeeDaily(ctx context.Context, machineCode string, resp *domain.R01ReportResponse) error {
	records, err := s.machines.DailyRecords(ctx, machineCode)
	if err != nil {
		return fmt.Errorf("load daily records: %w", err)
	}
	var rows []oeeRow
	completeness := domain.ReportCompleteness{}
	for _, rec := range records {
		if rec.Month != resp.Month {
			continue
		}
		row := oee.ComputeDaily(rec)
		rows = append(rows, row)
		if row.QStatus == domain.QCStatusPending {
			completeness.PendingDays++
		}
	}
	completeness.TotalDays = len(rows)
	resp.Completeness = &completeness
	tabulate(resp, oeeColumns, rows)
	return nil
}

// erpScans reads only the days that have scan data: the repository's answer for
// any other date is not that day's data.
func (s *Reports) erpScans(ctx context.Context, resp *domain.R01ReportResponse, mcCode string, viewer domain.User) error {
	dates, err := s.machines.TimelineDates(ctx, mcCode)
	if err != nil {
		return fmt.Errorf("load timeline dates: %w", err)
	}
	slices.Sort(dates)

	var rows []scanRow
	for _, date := range dates {
		if !inMonth(date, resp.Month) {
			continue
		}
		scans, err := s.machines.ERPScans(ctx, mcCode, date)
		if err != nil {
			return fmt.Errorf("load ERP scans for %s: %w", date, err)
		}
		for _, scan := range scans {
			scan.Operator = privacy.MaskThaiName(scan.Operator, viewer.CanViewPII)
			rows = append(rows, scanRow{date: date, mcCode: mcCode, ERPScanRow: scan})
		}
	}
	if len(dates) > 0 {
		resp.Note = "มีรายละเอียดรอบสแกนเฉพาะวันที่ " + strings.Join(dates, ", ")
	}
	tabulate(resp, scanColumns, rows)
	return nil
}

func (s *Reports) operatorTotals(ctx context.Context, machineCode string, resp *domain.R01ReportResponse, viewer domain.User) error {
	list, err := s.operators.List(ctx, domain.OperatorFilter{Machine: machineCode}, viewer)
	if err != nil {
		return err
	}
	quality := make(map[string]domain.OperatorQualityRow, len(list.Quality))
	for _, q := range list.Quality {
		quality[q.RowKey] = q
	}
	rows := make([]operatorRow, 0, len(list.Operators))
	for _, metric := range list.Operators {
		rows = append(rows, operatorRow{OperatorMetric: metric, quality: quality[metric.RowKey]})
	}
	resp.Note = "ผลงานรายพนักงานเป็นยอดรวมทั้งช่วง ไม่แยกรายเดือน — ตัวเลือกเดือนไม่มีผล"
	tabulate(resp, operatorColumns, rows)
	return nil
}

func (s *Reports) dataIssues(ctx context.Context, machineCode string, resp *domain.R01ReportResponse, viewer domain.User) error {
	issues, err := s.quality.Issues(ctx, machineCode, "", viewer)
	if err != nil {
		return err
	}
	if len(issues.Rows) < issues.Total {
		resp.Note = fmt.Sprintf("ระบบมีรายละเอียดเพียง %d จากทั้งหมด %d รายการ (นับรวมทุกเดือน)", len(issues.Rows), issues.Total)
	}
	rows := slices.DeleteFunc(issues.Rows, func(r issueRow) bool { return !inMonth(r.StartedAt, resp.Month) })
	slices.SortStableFunc(rows, func(a, b issueRow) int { return cmp.Compare(a.StartedAt, b.StartedAt) })
	tabulate(resp, issueColumns, rows)
	return nil
}

func (s *Reports) qcLots(ctx context.Context, machineCode string, resp *domain.R01ReportResponse) error {
	status, err := s.quality.QCStatus(ctx, machineCode)
	if err != nil {
		return err
	}
	total := status.ReadyCount + status.PendingCount + status.OutOfRangeCount
	if len(status.Rows) < total {
		resp.Note = fmt.Sprintf("ระบบมีรายละเอียดเพียง %d จากทั้งหมด %d Lot (นับรวมทุกเดือน)", len(status.Rows), total)
	}
	rows := slices.DeleteFunc(status.Rows, func(r lotRow) bool { return !inMonth(r.ProdDate, resp.Month) })
	slices.SortStableFunc(rows, func(a, b lotRow) int { return cmp.Compare(a.ProdDate, b.ProdDate) })
	tabulate(resp, lotColumns, rows)
	return nil
}

// inMonth reports whether a date or timestamp starting YYYY-MM-DD falls in month.
func inMonth(date, month string) bool {
	return strings.HasPrefix(date, month+"-")
}
