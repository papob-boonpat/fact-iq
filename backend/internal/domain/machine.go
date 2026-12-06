package domain

type MachineInfo struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Process   string `json:"process"`
	DateRange string `json:"date_range"`
}

// SegmentState is the state shown by one bar of the Gantt timeline.
type SegmentState string

const (
	SegmentRun  SegmentState = "RUN"
	SegmentStop SegmentState = "STOP"
	SegmentRest SegmentState = "REST"
	SegmentERP  SegmentState = "ERP"
)

type GanttSegment struct {
	StartMin int          `json:"start_min"` // minutes from 00:00 (e.g. 360 = 06:00)
	EndMin   int          `json:"end_min"`
	StartStr string       `json:"start_str"`
	EndStr   string       `json:"end_str"`
	State    SegmentState `json:"state"`
	Label    string       `json:"label"`
}

// DayTimeline pairs the machine signal with the ERP scan sessions of one day.
type DayTimeline struct {
	MachineRow []GanttSegment
	ERPRow     []GanttSegment
}

type ERPScanRow struct {
	TimeRange string `json:"time_range"`
	Operator  string `json:"operator"`
	Lot       string `json:"lot"`
	Qty       int    `json:"qty"`
	Note      string `json:"note"`
}

type ParetoReason struct {
	Reason     string     `json:"reason"`
	Minutes    int        `json:"minutes"`
	DataSource DataSource `json:"data_source"`
}

type M02DetailResponse struct {
	Date           string         `json:"date"`
	AvailableDates []string       `json:"available_dates"`
	KPIs           []KPICard      `json:"kpis"`
	MachineRow     []GanttSegment `json:"machine_row"`
	ERPRow         []GanttSegment `json:"erp_row"`
	ERPScans       []ERPScanRow   `json:"erp_scans"`
	Pareto         []ParetoReason `json:"pareto"`
	TotalStopMin   int            `json:"total_stop_min"`
}

type M03MonthlyRow struct {
	Month      string  `json:"month"`
	MonthLabel string  `json:"month_label"`
	ShortLabel string  `json:"short_label"`
	ERPMin     int     `json:"erp_min"`
	RunMin     int     `json:"run_min"`
	LostMin    int     `json:"lost_min"`
	DiffPct    float64 `json:"diff_pct"`
}

type M03ComparisonResponse struct {
	TotalERPMin  int             `json:"total_erp_min"`
	TotalRunMin  int             `json:"total_run_min"`
	TotalLostMin int             `json:"total_lost_min"`
	TotalDiffPct float64         `json:"total_diff_pct"`
	PeakMonth    string          `json:"peak_month"`
	Monthly      []M03MonthlyRow `json:"monthly"`
}
