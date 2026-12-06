package domain

// Dataset names an exportable report.
type Dataset string

const (
	DatasetOEEDaily   Dataset = "oee_daily"
	DatasetERPScans   Dataset = "erp_scans"
	DatasetOperators  Dataset = "operators"
	DatasetDataIssues Dataset = "data_issues"
	DatasetQCLots     Dataset = "qc_lots"
)

// Known reports whether d is one of the defined datasets.
func (d Dataset) Known() bool {
	switch d {
	case DatasetOEEDaily, DatasetERPScans, DatasetOperators, DatasetDataIssues, DatasetQCLots:
		return true
	}
	return false
}

// Monthly reports whether the dataset's rows are dated, so that they can be
// selected by month. Operator figures are totals without a date.
func (d Dataset) Monthly() bool { return d != DatasetOperators }

// ReportColumn describes one column of a report.
type ReportColumn struct {
	Name    string `json:"name"`    // also the CSV header
	Numeric bool   `json:"numeric"` // cells hold a number or are empty
}

// ReportCompleteness counts the days still waiting for a QC result.
type ReportCompleteness struct {
	PendingDays int `json:"pending_days"`
	TotalDays   int `json:"total_days"`
}

// R01ReportResponse is one dataset as a table. The preview shows these cells
// and the export writes them, so the two cannot differ.
type R01ReportResponse struct {
	Dataset  Dataset `json:"dataset"`
	Month    string  `json:"month"`   // empty when the dataset is not monthly
	Monthly  bool    `json:"monthly"` // whether the month selects the rows
	Filename string  `json:"filename"`
	// Completeness is set for the daily OEE dataset only.
	Completeness *ReportCompleteness `json:"completeness,omitempty"`
	// Note warns about what the rows do not cover.
	Note    string         `json:"note,omitempty"`
	Columns []ReportColumn `json:"columns"`
	// Rows holds one cell per column, formatted; an empty cell is a missing value.
	Rows         [][]string `json:"rows"`
	EmptyMessage string     `json:"empty_message,omitempty"`
}
