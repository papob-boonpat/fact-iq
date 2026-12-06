// Package erp holds the TodayERP row types shared by the ingestion pipeline,
// with the cleaning rules applied while decoding them.
//
// Field names follow the sample rows in factiq_phase_1_dev_spec.md. The
// response envelope is still unconfirmed (see internal/erp/client).
package erp

import (
	"encoding/json"
	"time"
)

// WorkSession is one row of GET /api/v1/work-sessions.php.
type WorkSession struct {
	ID           OptString  `json:"id"`
	MachineCode  OptString  `json:"machine_code"`
	LotNo        OptString  `json:"lot_no"`
	JobNo        OptString  `json:"job_no"`
	PartNo       OptString  `json:"part_no"`
	PartName     OptString  `json:"part_name"`
	ProcessName  OptString  `json:"process_name"`
	LineCode     OptString  `json:"line_code"`
	Status       OptString  `json:"status"`
	WorkMin      OptDecimal `json:"work_min"`
	EmployeeID   OptString  `json:"employee_id"`
	EmployeeName OptString  `json:"employee_name"`
	StartedAt    OptTime    `json:"started_at"`
	EndedAt      OptTime    `json:"ended_at"`
	FinishQty    OptInt     `json:"finish_qty"`
	ActualCTMin  OptDecimal `json:"actual_ct_min"`
	Note         OptString  `json:"note"`

	// Payload is the row exactly as received.
	Payload json.RawMessage `json:"-"`
}

// DailyPlan is one row of GET /api/v1/daily-plans.php. Rows sharing a JobNo are
// all kept.
type DailyPlan struct {
	ID          OptString  `json:"id"`
	JobNo       OptString  `json:"job_no"`
	PlanDate    OptTime    `json:"planned_finish_on"` // date the lot is planned to finish
	MachineCode OptString  `json:"machine_code"`
	PartNo      OptString  `json:"part_no"`
	PartName    OptString  `json:"part_name"`
	ProcessName OptString  `json:"process_name"`
	PlannedQty  OptInt     `json:"planned_qty"`
	StdCTMin    OptDecimal `json:"std_ct_min"`

	Payload json.RawMessage `json:"-"`
}

// QualityResult is one defect row of GET /api/v1/quality-results.php. FeedQty
// repeats across the defect rows of a lot and is consolidated only in Layer 2.
type QualityResult struct {
	ID          OptString `json:"id"`
	LotNo       OptString `json:"lot_no"`
	PartNo      OptString `json:"part_no"`
	PartName    OptString `json:"part_name"`
	ProcessName OptString `json:"process_name"`
	DefectName  OptString `json:"defect_name"`
	FeedQty     OptInt    `json:"feed_qty"`
	NGQty       OptInt    `json:"ng_qty"`
	RecordedOn  OptTime   `json:"recorded_on"`

	Payload json.RawMessage `json:"-"`
}

// DateRange is an inclusive range of Asia/Bangkok business dates.
type DateRange struct {
	From, To time.Time
}
