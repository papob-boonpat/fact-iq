package memory

import (
	"fmt"

	"factiq/internal/domain"
)

// dataIssues builds a fresh copy of the issue data set.
func dataIssues() domain.A01IssuesResponse {
	summaries := []domain.IssueSummaryCard{
		{IssueType: domain.FilterAll, Label: "รายการทั้งหมด", Count: 115},
		{IssueType: domain.IssueNoMachine, Label: "ไม่มีรหัสเครื่อง", Count: 64},
		{IssueType: domain.IssueNoQtyNote, Label: "ไม่มีจำนวนและไม่มีหมายเหตุ", Count: 12},
		{IssueType: domain.IssueNoOutTime, Label: "ยังไม่ใส่เวลาออก", Count: 6},
		{IssueType: domain.IssueOverlapMC, Label: "ลงเวลาซ้อนบนเครื่องเดียว", Count: 29},
		{IssueType: domain.IssueDuplicateJob, Label: "JobNo ซ้ำในแผนผลิต", Count: 4},
	}
	rawRows := []domain.DataIssueRow{
		{ID: "ISS-001", IssueType: domain.IssueNoMachine, Lot: "LOT-261012-04", Machine: "-", Operator: "สมชาย ใจดี", StartedAt: "2026-10-12 08:15", Detail: "ไม่พบรหัสเครื่องในรายการสแกน ERP"},
		{ID: "ISS-002", IssueType: domain.IssueOverlapMC, Lot: "LOT-261011-02", Machine: "S-TW-21", Operator: "วิชัย รักงาน", StartedAt: "2026-10-11 13:00", Detail: "ลงเวลาซ้อนกับพนักงานอีกคนบนเครื่อง S-TW-21 (13:00–15:30)"},
		{ID: "ISS-003", IssueType: domain.IssueNoQtyNote, Lot: "LOT-261010-07", Machine: "S-TW-21", Operator: "ประเสริฐ มั่นคง", StartedAt: "2026-10-10 09:30", Detail: "จำนวนชิ้น = 0 และไม่มีหมายเหตุแจ้งหยุด/ตั้งเครื่อง"},
		{ID: "ISS-004", IssueType: domain.IssueNoOutTime, Lot: "LOT-261009-01", Machine: "S-TW-21", Operator: "นภา ศรีสุข", StartedAt: "2026-10-09 17:00", Detail: "สแกนเข้างานแล้ว แต่ยังไม่พบเวลาสแกนออก"},
		{ID: "ISS-005", IssueType: domain.IssueDuplicateJob, Lot: "LOT-261008-03", Machine: "S-TW-21", Operator: "กิตติพงษ์ ทองดี", StartedAt: "2026-10-08 08:00", Detail: "JobNo JOB-88421 ปรากฏซ้ำ 2 แถวในแผนผลิต"},
		{ID: "ISS-006", IssueType: domain.IssueNoMachine, Lot: "LOT-261007-05", Machine: "-", Operator: "สุภาพร วงศ์ษา", StartedAt: "2026-10-07 13:10", Detail: "ไม่พบรหัสเครื่องในรายการสแกน ERP"},
		{ID: "ISS-007", IssueType: domain.IssueOverlapMC, Lot: "LOT-261005-02", Machine: "S-TW-21", Operator: "สมชาย ใจดี", StartedAt: "2026-10-05 08:00", Detail: "ลงเวลาซ้อนบนเครื่องเดียว (08:00–11:45)"},
	}
	for i := range rawRows {
		rawRows[i].ERPRowID = fmt.Sprintf("demo-%03d", i+1)
	}
	return domain.A01IssuesResponse{
		Total:     115,
		Summaries: summaries,
		Rows:      rawRows,
	}
}

// qcStatus builds a fresh copy of the QC data set.
func qcStatus() domain.A02QCStatusResponse {
	rows := []domain.QCLotRow{
		{Lot: "LOT-261007-01", SKU: "FGI2NCN011-001", ProdDate: "2026-10-07", Qty: 720, Operators: 2, Status: domain.QCStatusPending, QCRecorded: "-", DelayDays: nil, DefectQty: nil, QualityPct: nil, MainSymptom: "-"},
		{Lot: "LOT-261006-02", SKU: "FGI2NCN008-002", ProdDate: "2026-10-06", Qty: 785, Operators: 1, Status: domain.QCStatusPending, QCRecorded: "-", DelayDays: nil, DefectQty: nil, QualityPct: nil, MainSymptom: "-"},
		{Lot: "LOT-261005-01", SKU: "FGI2NCN011-001", ProdDate: "2026-10-05", Qty: 695, Operators: 2, Status: domain.QCStatusPending, QCRecorded: "-", DelayDays: nil, DefectQty: nil, QualityPct: nil, MainSymptom: "-"},
		{Lot: "LOT-260915-01", SKU: "FGI2NCN011-001", ProdDate: "2026-09-15", Qty: 715, Operators: 1, Status: domain.QCStatusComplete, QCRecorded: "2026-09-17", DelayDays: ptrI(2), DefectQty: ptrI(4), QualityPct: ptrF(99.44), MainSymptom: "เกลียวไม่สม่ำเสมอ"},
		{Lot: "LOT-260914-01", SKU: "FGI2NCN008-002", ProdDate: "2026-09-14", Qty: 690, Operators: 2, Status: domain.QCStatusComplete, QCRecorded: "2026-09-16", DelayDays: ptrI(2), DefectQty: ptrI(4), QualityPct: ptrF(99.42), MainSymptom: "รอยขีดข่วนผิว"},
		{Lot: "LOT-260911-01", SKU: "FGI2NCN008-002", ProdDate: "2026-09-11", Qty: 770, Operators: 2, Status: domain.QCStatusComplete, QCRecorded: "2026-09-12", DelayDays: ptrI(1), DefectQty: ptrI(3), QualityPct: ptrF(99.61), MainSymptom: "หัวสายบิด"},
		{Lot: "LOT-260910-01", SKU: "FGI2NCN011-001", ProdDate: "2026-09-10", Qty: 750, Operators: 2, Status: domain.QCStatusComplete, QCRecorded: "2026-09-11", DelayDays: ptrI(1), DefectQty: ptrI(5), QualityPct: ptrF(99.33), MainSymptom: "ขนาดเกินพิกัด"},
		{Lot: "LOT-260803-01", SKU: "FGI2NCN011-001", ProdDate: "2026-08-03", Qty: 710, Operators: 1, Status: domain.QCStatusOutOfRange, QCRecorded: "2026-08-04", DelayDays: ptrI(1), DefectQty: ptrI(6), QualityPct: ptrF(99.15), MainSymptom: "รอยต่อไม่เรียบ"},
	}
	return domain.A02QCStatusResponse{
		ReadyCount:      7,
		PendingCount:    3,
		OutOfRangeCount: 14,
		Rows:            rows,
	}
}
