package domain

import "time"

// ErrUnavailable means the feature needs the PostgreSQL data store.
type unavailableError struct{}

func (unavailableError) Error() string { return "feature needs DATA_STORE=postgres" }

// ErrUnavailable is returned by stores that cannot serve admin features.
var ErrUnavailable error = unavailableError{}

// CanAdmin reports whether the user may change master data and start manual syncs.
func (u User) CanAdmin() bool { return u.Role == RoleAdmin }

// SyncRequestInput is the body of a sync request. Dates are YYYY-MM-DD.
type SyncRequestInput struct {
	Machine string `json:"machine"`
	From    string `json:"from"`
	To      string `json:"to"`
}

type SyncRequest struct {
	ID         int64      `json:"id"`
	Kind       string     `json:"kind"` // MANUAL or ON_DEMAND
	Machine    string     `json:"machine"`
	From       string     `json:"from"`
	To         string     `json:"to"`
	Status     string     `json:"status"` // QUEUED, RUNNING, DONE, FAILED
	Error      string     `json:"error,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

type SyncRun struct {
	ID           int64      `json:"id"`
	Trigger      string     `json:"trigger"`
	Status       string     `json:"status"`
	From         string     `json:"from"`
	To           string     `json:"to"`
	RowsUpserted int        `json:"rows_upserted"`
	LotsFailed   int        `json:"lots_failed"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}

// SyncStatus tells how fresh the ERP data of a machine is.
type SyncStatus struct {
	Machine       string        `json:"machine"`
	LastSuccessAt *time.Time    `json:"last_success_at"`
	LastRun       *SyncRun      `json:"last_run"`
	Queued        int           `json:"queued_requests"`
	Requests      []SyncRequest `json:"requests"`
	// MissingDays are days of the month never fully synced; a request can fetch them.
	MissingDays []string `json:"missing_days"`
}

type MachineConfig struct {
	Code                string  `json:"machine_code"`
	Name                string  `json:"machine_name"`
	Process             string  `json:"process_name"`
	Active              bool    `json:"is_active"`
	ShiftStart          string  `json:"shift_start"` // HH:MM
	ShiftEnd            string  `json:"shift_end"`
	BreakMin            float64 `json:"break_min"`
	BackfillFrom        string  `json:"backfill_from"` // YYYY-MM-DD or empty
	HeartbeatTimeoutSec int     `json:"heartbeat_timeout_sec"`
}

// CalendarDay is the planned time of a machine day. PlannedMin is already net
// of breaks. A nil OTMin means "derive from the ERP sessions".
type CalendarDay struct {
	Machine    string   `json:"machine_code"`
	Date       string   `json:"work_date"`
	PlannedMin float64  `json:"planned_min"`
	OTMin      *float64 `json:"ot_min"`
	BreakMin   float64  `json:"break_min"`
}

type PartStandard struct {
	PartNo    string  `json:"part_no"`
	Process   string  `json:"process_name"`
	Machine   string  `json:"machine_code"` // empty: any machine
	ValidFrom string  `json:"valid_from"`
	StdCTMin  float64 `json:"std_ct_min"`
}

// Device maps an IoT box (by MAC or Product.MachineID) to a machine.
type Device struct {
	Key     string `json:"device_key"`
	Kind    string `json:"key_kind"` // MAC or MACHINE_ID
	Machine string `json:"machine_code"`
	Note    string `json:"note"`
}
