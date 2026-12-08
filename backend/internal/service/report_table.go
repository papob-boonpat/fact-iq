package service

import (
	"fmt"
	"strconv"

	"factiq/internal/domain"
)

// reportColumn ties a column's header to how its cell is read from a row.
type reportColumn[T any] struct {
	name    string
	numeric bool
	cell    func(T) string
}

func textColumn[T any](name string, cell func(T) string) reportColumn[T] {
	return reportColumn[T]{name: name, cell: cell}
}

func numberColumn[T any](name string, cell func(T) string) reportColumn[T] {
	return reportColumn[T]{name: name, numeric: true, cell: cell}
}

// tabulate fills resp with the table of rows under columns.
func tabulate[T any](resp *domain.R01ReportResponse, columns []reportColumn[T], rows []T) {
	resp.Columns = make([]domain.ReportColumn, len(columns))
	for i, c := range columns {
		resp.Columns[i] = domain.ReportColumn{Name: c.name, Numeric: c.numeric}
	}
	resp.Rows = make([][]string, len(rows)) // encodes as [] rather than null
	for i, row := range rows {
		cells := make([]string, len(columns))
		for j, c := range columns {
			cells[j] = c.cell(row)
		}
		resp.Rows[i] = cells
	}
}

func fixed(v float64, decimals int) string {
	return strconv.FormatFloat(v, 'f', decimals, 64)
}

// optionalFixed and optionalInt leave missing values blank instead of writing 0.
func optionalFixed(v *float64, decimals int) string {
	if v == nil {
		return ""
	}
	return fixed(*v, decimals)
}

func optionalInt(v *int) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%d", *v)
}

type oeeRow = domain.ComputedDailyOEE

var oeeColumns = []reportColumn[oeeRow]{
	textColumn("date", func(r oeeRow) string { return r.Date }),
	textColumn("mc_code", func(r oeeRow) string { return r.MCCode }),
	numberColumn("planned_min", func(r oeeRow) string { return fixed(r.PlannedMin, 0) }),
	numberColumn("ot_min", func(r oeeRow) string { return fixed(r.OTMin, 0) }),
	numberColumn("erp_min", func(r oeeRow) string { return fixed(r.ERPMin, 0) }),
	numberColumn("run_min", func(r oeeRow) string { return fixed(r.RunMin, 0) }),
	numberColumn("stop_min", func(r oeeRow) string { return fixed(r.StopMin, 0) }),
	numberColumn("minor_stop_min", func(r oeeRow) string { return fixed(r.MinorStopMin, 0) }),
	numberColumn("breakdown_min", func(r oeeRow) string { return fixed(r.BreakdownMin, 0) }),
	numberColumn("event_break_min", func(r oeeRow) string { return fixed(r.EventBreakMin, 0) }),
	numberColumn("qty", func(r oeeRow) string { return strconv.Itoa(r.Qty) }),
	numberColumn("ideal_min", func(r oeeRow) string { return fixed(r.IdealMin, 0) }),
	numberColumn("rated_run_min", func(r oeeRow) string { return fixed(r.RatedRunMin, 0) }),
	numberColumn("availability", func(r oeeRow) string { return optionalFixed(r.Availability, 2) }),
	numberColumn("performance", func(r oeeRow) string { return optionalFixed(r.Performance, 2) }),
	numberColumn("quality", func(r oeeRow) string { return optionalFixed(r.Quality, 2) }),
	numberColumn("q_coverage", func(r oeeRow) string { return fixed(r.QCoverage, 2) }),
	numberColumn("oee", func(r oeeRow) string { return optionalFixed(r.OEE, 2) }),
	numberColumn("oee_ap", func(r oeeRow) string { return optionalFixed(r.OEEAP, 2) }),
	textColumn("q_status", func(r oeeRow) string { return string(r.QStatus) }),
}

// scanRow is an ERP scan with the day and machine it belongs to.
type scanRow struct {
	date, mcCode string
	domain.ERPScanRow
}

var scanColumns = []reportColumn[scanRow]{
	textColumn("date", func(r scanRow) string { return r.date }),
	textColumn("mc_code", func(r scanRow) string { return r.mcCode }),
	textColumn("time_range", func(r scanRow) string { return r.TimeRange }),
	textColumn("operator", func(r scanRow) string { return r.Operator }),
	textColumn("lot", func(r scanRow) string { return r.Lot }),
	numberColumn("qty", func(r scanRow) string { return strconv.Itoa(r.Qty) }),
	textColumn("note", func(r scanRow) string { return r.Note }),
}

// operatorRow joins the performance (U01–U03) and quality (U04) figures.
type operatorRow struct {
	domain.OperatorMetric
	quality domain.OperatorQualityRow
}

var operatorColumns = []reportColumn[operatorRow]{
	textColumn("operator_id", func(r operatorRow) string { return r.OperatorID }),
	textColumn("name", func(r operatorRow) string { return r.Name }),
	textColumn("machine", func(r operatorRow) string { return r.Machine }),
	textColumn("sku", func(r operatorRow) string { return r.SKU }),
	numberColumn("rounds", func(r operatorRow) string { return strconv.Itoa(r.Rounds) }),
	numberColumn("hours", func(r operatorRow) string { return fixed(r.Hours, 1) }),
	numberColumn("qty", func(r operatorRow) string { return strconv.Itoa(r.Qty) }),
	numberColumn("pieces_per_min", func(r operatorRow) string { return optionalFixed(r.PiecesPerMin, 2) }),
	numberColumn("std_pct", func(r operatorRow) string { return optionalFixed(r.StdPct, 1) }),
	numberColumn("lots", func(r operatorRow) string { return strconv.Itoa(r.Lots) }),
	numberColumn("solo_quality_pct", func(r operatorRow) string { return optionalFixed(r.quality.SoloQualityPct, 1) }),
	numberColumn("solo_lot_count", func(r operatorRow) string { return strconv.Itoa(r.quality.SoloLotCount) }),
	numberColumn("est_quality_pct", func(r operatorRow) string { return optionalFixed(r.quality.EstQualityPct, 1) }),
	numberColumn("shared_lot_count", func(r operatorRow) string { return strconv.Itoa(r.quality.SharedLotCount) }),
}

type issueRow = domain.DataIssueRow

var issueColumns = []reportColumn[issueRow]{
	textColumn("id", func(r issueRow) string { return r.ID }),
	textColumn("erp_row_id", func(r issueRow) string { return r.ERPRowID }),
	textColumn("issue_type", func(r issueRow) string { return string(r.IssueType) }),
	textColumn("lot", func(r issueRow) string { return r.Lot }),
	textColumn("machine", func(r issueRow) string { return r.Machine }),
	textColumn("operator", func(r issueRow) string { return r.Operator }),
	textColumn("started_at", func(r issueRow) string { return r.StartedAt }),
	textColumn("detail", func(r issueRow) string { return r.Detail }),
}

type lotRow = domain.QCLotRow

var lotColumns = []reportColumn[lotRow]{
	textColumn("lot", func(r lotRow) string { return r.Lot }),
	textColumn("sku", func(r lotRow) string { return r.SKU }),
	textColumn("prod_date", func(r lotRow) string { return r.ProdDate }),
	numberColumn("qty", func(r lotRow) string { return strconv.Itoa(r.Qty) }),
	numberColumn("operators", func(r lotRow) string { return strconv.Itoa(r.Operators) }),
	textColumn("status", func(r lotRow) string { return string(r.Status) }),
	textColumn("qc_recorded", func(r lotRow) string { return r.QCRecorded }),
	numberColumn("delay_days", func(r lotRow) string { return optionalInt(r.DelayDays) }),
	numberColumn("defect_qty", func(r lotRow) string { return optionalInt(r.DefectQty) }),
	numberColumn("quality_pct", func(r lotRow) string { return optionalFixed(r.QualityPct, 2) }),
	textColumn("main_symptom", func(r lotRow) string { return r.MainSymptom }),
}
