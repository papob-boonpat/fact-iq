package domain

type QCStatus string

const (
	QCStatusComplete   QCStatus = "มีผล QC"
	QCStatusPending    QCStatus = "รอผล QC"
	QCStatusOutOfRange QCStatus = "นอกช่วงรายงาน QC"
)

// DailyRecord holds the raw machine, ERP and QC inputs for one machine on one day.
type DailyRecord struct {
	Date       string  `json:"date"`        // YYYY-MM-DD
	Month      string  `json:"month"`       // YYYY-MM
	MonthLabel string  `json:"month_label"` // e.g. ก.ย. 2026
	MCCode     string  `json:"mc_code"`
	PlannedMin float64 `json:"planned_min"`
	OTMin      float64 `json:"ot_min"`
	ERPMin     float64 `json:"erp_min"`
	RunMin     float64 `json:"run_min"`
	StopMin    float64 `json:"stop_min"`
	// MinorStopMin and BreakdownMin are parts of StopMin; EventBreakMin is the
	// PLANNED_BREAK machine state (not the calendar break). Informational: A is unchanged.
	MinorStopMin  float64  `json:"minor_stop_min"`
	BreakdownMin  float64  `json:"breakdown_min"`
	EventBreakMin float64  `json:"event_break_min"`
	Qty           int      `json:"qty"`
	IdealMin      float64  `json:"ideal_min"`
	DefectQty     int      `json:"defect_qty"`
	QCReadyQty    int      `json:"qc_ready_qty"`
	QStatus       QCStatus `json:"q_status"`
	// RatedRunMin is the run time on parts that have a standard cycle time, the
	// denominator of P. nil means every run minute counts (the demo data).
	RatedRunMin *float64 `json:"rated_run_min,omitempty"`
	// QCCoveredQty is the output of the lots that have a QC result, the numerator
	// of q_coverage. nil means QCReadyQty is used (the demo data).
	QCCoveredQty *int `json:"qc_covered_qty,omitempty"`
}

// ComputedDailyOEE is the derived daily row used by M01, M02 and R01.
// A nil rate means it cannot be computed (zero denominator or QC pending).
type ComputedDailyOEE struct {
	Date          string  `json:"date"`
	MCCode        string  `json:"mc_code"`
	PlannedMin    float64 `json:"planned_min"`
	OTMin         float64 `json:"ot_min"`
	ERPMin        float64 `json:"erp_min"`
	RunMin        float64 `json:"run_min"`
	StopMin       float64 `json:"stop_min"`
	MinorStopMin  float64 `json:"minor_stop_min"`
	BreakdownMin  float64 `json:"breakdown_min"`
	EventBreakMin float64 `json:"event_break_min"`
	Qty           int     `json:"qty"`
	IdealMin      float64 `json:"ideal_min"`
	// RatedRunMin is the run time of output that has a standard cycle time: the
	// denominator of Performance.
	RatedRunMin  float64  `json:"rated_run_min"`
	Availability *float64 `json:"availability"`
	Performance  *float64 `json:"performance"`
	Quality      *float64 `json:"quality"`
	QCoverage    float64  `json:"q_coverage"`
	OEE          *float64 `json:"oee"`
	OEEAP        *float64 `json:"oee_ap"`
	QStatus      QCStatus `json:"q_status"`
}

// PeriodOEE is the aggregate of many daily records.
type PeriodOEE struct {
	Availability   *float64
	Performance    *float64
	Quality        *float64
	OEE            *float64
	OEEAP          *float64
	TotalQty       int
	WorkDays       int
	QCCompleteDays int
	PendingDays    int
}
