/** JSON contract of the Go API. Keep in sync with backend/internal/domain. */

export type DataSource = 'จริง' | 'จำลอง' | 'สมมติ';

export type QCStatus = 'มีผล QC' | 'รอผล QC' | 'นอกช่วงรายงาน QC';

export type IssueType = 'NO_MC' | 'NO_QTY_NOTE' | 'NO_OUT_TIME' | 'OVERLAP_MC' | 'DUP_JOB';

export type IssueFilter = IssueType | 'ALL';

export interface User {
  username: string;
  display_name: string;
  initials: string;
  role: 'admin' | 'viewer';
  role_label: string;
  can_view_pii: boolean;
  /** Derived by the server from the role; the server also enforces it. */
  can_export: boolean;
}

/** The token itself arrives in an HttpOnly cookie, not in the body. */
export interface LoginResponse {
  user: User;
}

export interface MachineInfo {
  code: string;
  name: string;
  process: string;
  date_range: string;
}

export interface KPICard {
  key: string;
  label: string;
  value: string;
  note: string;
  data_source: DataSource;
}

export interface ComputedDailyOEE {
  date: string;
  mc_code: string;
  planned_min: number;
  ot_min: number;
  erp_min: number;
  run_min: number;
  stop_min: number;
  /** Parts of stop_min, and the PLANNED_BREAK machine state (not the calendar break). */
  minor_stop_min: number;
  breakdown_min: number;
  event_break_min: number;
  qty: number;
  ideal_min: number;
  /** Run minutes of output that has a standard cycle time (the divisor of P). */
  rated_run_min: number;
  availability: number | null;
  performance: number | null;
  quality: number | null;
  q_coverage: number;
  oee: number | null;
  oee_ap: number | null;
  q_status: QCStatus;
}

export interface MonthlySummary {
  month: string;
  month_label: string;
  work_days: number;
  qty: number;
  a: number | null;
  p: number | null;
  q: number | null;
  oee: number | null;
  oee_ap: number | null;
  q_status: string;
  pending_days: number;
}

export interface GanttSegment {
  start_min: number;
  end_min: number;
  start_str: string;
  end_str: string;
  state: 'RUN' | 'STOP' | 'REST' | 'ERP';
  label: string;
}

export interface OperatorMetric {
  /** One row per operator, part, process and machine. */
  row_key: string;
  operator_id: string;
  name: string;
  rounds: number;
  hours: number;
  qty: number;
  pieces_per_min: number | null;
  std_pct: number | null;
  lots: number;
  machine: string;
  sku: string;
  process: string;
}

export interface QuickPreviews {
  m02_date: string;
  m02_a: number | null;
  m02_p: number | null;
  m02_q: number | null;
  m02_run_plan: string;
  m02_qty: number;
  m02_segments: GanttSegment[];
  m03_diff_pct: number;
  m03_summary: string;
  u01_bottom3: OperatorMetric[];
  a01_total: number;
  a01_no_mc: number;
  a01_no_qty_note: number;
  a01_overlap: number;
  a02_ready: number;
  a02_pending: number;
}

export interface M01OverviewResponse {
  machine: MachineInfo;
  status_badges: string[];
  hero_oee: KPICard;
  kpis: KPICard[];
  available_months: string[];
  selected_month: string;
  daily_bars: ComputedDailyOEE[];
  monthly_table: MonthlySummary[];
  quick_previews: QuickPreviews;
}

export interface ERPScanRow {
  time_range: string;
  operator: string;
  lot: string;
  qty: number;
  note: string;
}

export interface ParetoReason {
  reason: string;
  minutes: number;
  data_source: DataSource;
}

export interface M02DetailResponse {
  date: string;
  available_dates: string[];
  kpis: KPICard[];
  machine_row: GanttSegment[];
  erp_row: GanttSegment[];
  erp_scans: ERPScanRow[];
  pareto: ParetoReason[];
  total_stop_min: number;
}

export interface M03MonthlyRow {
  month: string;
  month_label: string;
  short_label: string;
  erp_min: number;
  run_min: number;
  lost_min: number;
  diff_pct: number;
}

export interface M03ComparisonResponse {
  total_erp_min: number;
  total_run_min: number;
  total_lost_min: number;
  total_diff_pct: number;
  peak_month: string;
  monthly: M03MonthlyRow[];
}

export interface OperatorQualityRow {
  row_key: string;
  operator_id: string;
  name: string;
  solo_quality_pct: number | null;
  solo_lot_count: number;
  est_quality_pct: number | null;
  shared_lot_count: number;
  sku: string;
  process: string;
  machine: string;
}

export interface U01OperatorsResponse {
  operators: OperatorMetric[];
  quality: OperatorQualityRow[];
  skus: string[];
  machines: string[];
}

export interface IssueSummaryCard {
  issue_type: IssueFilter;
  label: string;
  count: number;
}

export interface DataIssueRow {
  id: string;
  /** The TodayERP row to fix. */
  erp_row_id: string;
  issue_type: IssueType;
  lot: string;
  machine: string;
  operator: string;
  started_at: string;
  detail: string;
}

export interface A01IssuesResponse {
  total: number;
  summaries: IssueSummaryCard[];
  rows: DataIssueRow[];
}

export interface QCLotRow {
  lot: string;
  sku: string;
  prod_date: string;
  qty: number;
  operators: number;
  status: QCStatus;
  qc_recorded: string;
  delay_days: number | null;
  defect_qty: number | null;
  quality_pct: number | null;
  main_symptom: string;
}

export interface A02QCStatusResponse {
  ready_count: number;
  pending_count: number;
  out_of_range_count: number;
  rows: QCLotRow[];
}

export type ReportDataset = 'oee_daily' | 'erp_scans' | 'operators' | 'data_issues' | 'qc_lots';

export interface ReportColumn {
  /** Also the CSV header. */
  name: string;
  /** Cells hold a number or are empty. */
  numeric: boolean;
}

export interface R01ReportResponse {
  dataset: ReportDataset;
  /** Empty when the dataset is not monthly. */
  month: string;
  /** Whether the month selects the rows. */
  monthly: boolean;
  filename: string;
  /** Daily OEE dataset only. */
  completeness?: { pending_days: number; total_days: number };
  /** Warns about what the rows do not cover. */
  note?: string;
  columns: ReportColumn[];
  /** One cell per column, formatted as in the CSV; empty means no value. */
  rows: string[][];
  empty_message?: string;
}
