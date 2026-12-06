package domain

// IssueType classifies an ERP data problem.
type IssueType string

const (
	IssueNoMachine    IssueType = "NO_MC"
	IssueNoQtyNote    IssueType = "NO_QTY_NOTE"
	IssueNoOutTime    IssueType = "NO_OUT_TIME"
	IssueOverlapMC    IssueType = "OVERLAP_MC"
	IssueDuplicateJob IssueType = "DUP_JOB"
)

// Known reports whether t is one of the defined issue types.
func (t IssueType) Known() bool {
	switch t {
	case IssueNoMachine, IssueNoQtyNote, IssueNoOutTime, IssueOverlapMC, IssueDuplicateJob:
		return true
	}
	return false
}

type IssueSummaryCard struct {
	IssueType IssueType `json:"issue_type"`
	Label     string    `json:"label"`
	Count     int       `json:"count"`
}

type DataIssueRow struct {
	ID string `json:"id"`
	// ERPRowID is the TodayERP row to fix.
	ERPRowID  string    `json:"erp_row_id"`
	IssueType IssueType `json:"issue_type"`
	Lot       string    `json:"lot"`
	Machine   string    `json:"machine"`
	Operator  string    `json:"operator"`
	StartedAt string    `json:"started_at"`
	Detail    string    `json:"detail"`
}

type A01IssuesResponse struct {
	Total     int                `json:"total"`
	Summaries []IssueSummaryCard `json:"summaries"`
	Rows      []DataIssueRow     `json:"rows"`
}

type QCLotRow struct {
	Lot         string   `json:"lot"`
	SKU         string   `json:"sku"`
	ProdDate    string   `json:"prod_date"`
	Qty         int      `json:"qty"`
	Operators   int      `json:"operators"`
	Status      QCStatus `json:"status"`
	QCRecorded  string   `json:"qc_recorded"`
	DelayDays   *int     `json:"delay_days"`
	DefectQty   *int     `json:"defect_qty"`
	QualityPct  *float64 `json:"quality_pct"`
	MainSymptom string   `json:"main_symptom"`
}

type A02QCStatusResponse struct {
	ReadyCount      int        `json:"ready_count"`
	PendingCount    int        `json:"pending_count"`
	OutOfRangeCount int        `json:"out_of_range_count"`
	Rows            []QCLotRow `json:"rows"`
}
