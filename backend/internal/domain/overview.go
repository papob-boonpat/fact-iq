package domain

type MonthlySummary struct {
	Month       string   `json:"month"`
	MonthLabel  string   `json:"month_label"`
	WorkDays    int      `json:"work_days"`
	Qty         int      `json:"qty"`
	A           *float64 `json:"a"`
	P           *float64 `json:"p"`
	Q           *float64 `json:"q"`
	OEE         *float64 `json:"oee"`
	OEEAP       *float64 `json:"oee_ap"`
	QStatus     string   `json:"q_status"`
	PendingDays int      `json:"pending_days"`
}

type QuickPreviews struct {
	M02Date     string           `json:"m02_date"`
	M02A        *float64         `json:"m02_a"`
	M02P        *float64         `json:"m02_p"`
	M02Q        *float64         `json:"m02_q"`
	M02RunPlan  string           `json:"m02_run_plan"`
	M02Qty      int              `json:"m02_qty"`
	M02Segments []GanttSegment   `json:"m02_segments"`
	M03DiffPct  float64          `json:"m03_diff_pct"`
	M03Summary  string           `json:"m03_summary"`
	U01Bottom3  []OperatorMetric `json:"u01_bottom3"`
	A01Total    int              `json:"a01_total"`
	A01NoMC     int              `json:"a01_no_mc"` // kept for older clients; the card is hidden
	A01NoQty    int              `json:"a01_no_qty_note"`
	A01Overlap  int              `json:"a01_overlap"`
	A02Ready    int              `json:"a02_ready"`
	A02Pending  int              `json:"a02_pending"`
}

type M01OverviewResponse struct {
	Machine         MachineInfo        `json:"machine"`
	StatusBadges    []string           `json:"status_badges"`
	HeroOEE         KPICard            `json:"hero_oee"`
	KPIs            []KPICard          `json:"kpis"`
	AvailableMonths []string           `json:"available_months"`
	SelectedMonth   string             `json:"selected_month"`
	DailyBars       []ComputedDailyOEE `json:"daily_bars"`
	MonthlyTable    []MonthlySummary   `json:"monthly_table"`
	QuickPreviews   QuickPreviews      `json:"quick_previews"`
}
