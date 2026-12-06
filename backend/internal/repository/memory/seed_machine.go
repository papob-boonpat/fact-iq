package memory

import "factiq/internal/domain"

var machine = domain.MachineInfo{
	Code:      "S-TW-21",
	Name:      "เครื่องตีเกลียว",
	Process:   "ตีเกลียว",
	DateRange: "ERP 2026-01-06 → 2026-10-29",
}

// timelineDates lists the days with a timeline; the first is the default.
var timelineDates = []string{"2026-09-10", "2026-09-11", "2026-09-09"}

// dailyRecords holds deterministic raw daily records for S-TW-21.
// Aug 2026 & Sep 2026 have complete QC; Oct 2026 has pending QC (shows A*P, leaves Q & OEE nil).
var dailyRecords = []domain.DailyRecord{
	// Aug 2026 (Complete QC)
	{Date: "2026-08-03", Month: "2026-08", MonthLabel: "ส.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 560, RunMin: 432, StopMin: 168, Qty: 710, IdealMin: 340, DefectQty: 6, QCReadyQty: 710, QStatus: domain.QCStatusComplete},
	{Date: "2026-08-04", Month: "2026-08", MonthLabel: "ส.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 580, RunMin: 456, StopMin: 144, Qty: 760, IdealMin: 365, DefectQty: 4, QCReadyQty: 760, QStatus: domain.QCStatusComplete},
	{Date: "2026-08-05", Month: "2026-08", MonthLabel: "ส.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 60, ERPMin: 510, RunMin: 390, StopMin: 150, Qty: 640, IdealMin: 305, DefectQty: 5, QCReadyQty: 640, QStatus: domain.QCStatusComplete},
	{Date: "2026-08-06", Month: "2026-08", MonthLabel: "ส.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 575, RunMin: 444, StopMin: 156, Qty: 730, IdealMin: 355, DefectQty: 3, QCReadyQty: 730, QStatus: domain.QCStatusComplete},
	{Date: "2026-08-07", Month: "2026-08", MonthLabel: "ส.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 0, ERPMin: 460, RunMin: 350, StopMin: 130, Qty: 580, IdealMin: 278, DefectQty: 4, QCReadyQty: 580, QStatus: domain.QCStatusComplete},
	{Date: "2026-08-10", Month: "2026-08", MonthLabel: "ส.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 590, RunMin: 462, StopMin: 138, Qty: 790, IdealMin: 382, DefectQty: 5, QCReadyQty: 790, QStatus: domain.QCStatusComplete},
	{Date: "2026-08-11", Month: "2026-08", MonthLabel: "ส.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 150, ERPMin: 600, RunMin: 470, StopMin: 160, Qty: 780, IdealMin: 376, DefectQty: 7, QCReadyQty: 780, QStatus: domain.QCStatusComplete},

	// Sep 2026 (Mostly Complete QC, 2026-09-10 matches M02 prototype values)
	{Date: "2026-09-07", Month: "2026-09", MonthLabel: "ก.ย. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 560, RunMin: 440, StopMin: 160, Qty: 720, IdealMin: 345, DefectQty: 4, QCReadyQty: 720, QStatus: domain.QCStatusComplete},
	{Date: "2026-09-08", Month: "2026-09", MonthLabel: "ก.ย. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 570, RunMin: 450, StopMin: 150, Qty: 745, IdealMin: 360, DefectQty: 5, QCReadyQty: 745, QStatus: domain.QCStatusComplete},
	{Date: "2026-09-09", Month: "2026-09", MonthLabel: "ก.ย. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 60, ERPMin: 520, RunMin: 405, StopMin: 135, Qty: 660, IdealMin: 318, DefectQty: 6, QCReadyQty: 660, QStatus: domain.QCStatusComplete},
	{Date: "2026-09-10", Month: "2026-09", MonthLabel: "ก.ย. 2026", MCCode: "S-TW-21", PlannedMin: 484, OTMin: 150, ERPMin: 595, RunMin: 468, StopMin: 166, Qty: 750, IdealMin: 364, DefectQty: 5, QCReadyQty: 750, QStatus: domain.QCStatusComplete},
	{Date: "2026-09-11", Month: "2026-09", MonthLabel: "ก.ย. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 580, RunMin: 460, StopMin: 140, Qty: 770, IdealMin: 372, DefectQty: 3, QCReadyQty: 770, QStatus: domain.QCStatusComplete},
	{Date: "2026-09-14", Month: "2026-09", MonthLabel: "ก.ย. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 550, RunMin: 420, StopMin: 180, Qty: 690, IdealMin: 332, DefectQty: 4, QCReadyQty: 690, QStatus: domain.QCStatusComplete},
	{Date: "2026-09-15", Month: "2026-09", MonthLabel: "ก.ย. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 90, ERPMin: 540, RunMin: 430, StopMin: 140, Qty: 715, IdealMin: 344, DefectQty: 4, QCReadyQty: 715, QStatus: domain.QCStatusComplete},

	// Oct 2026 (Pending QC: Q and OEE must be nil, OEEAP shown)
	{Date: "2026-10-01", Month: "2026-10", MonthLabel: "ต.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 565, RunMin: 445, StopMin: 155, Qty: 735, IdealMin: 352, DefectQty: 0, QCReadyQty: 0, QStatus: domain.QCStatusPending},
	{Date: "2026-10-02", Month: "2026-10", MonthLabel: "ต.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 575, RunMin: 455, StopMin: 145, Qty: 760, IdealMin: 368, DefectQty: 0, QCReadyQty: 0, QStatus: domain.QCStatusPending},
	{Date: "2026-10-05", Month: "2026-10", MonthLabel: "ต.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 90, ERPMin: 530, RunMin: 418, StopMin: 152, Qty: 695, IdealMin: 334, DefectQty: 0, QCReadyQty: 0, QStatus: domain.QCStatusPending},
	{Date: "2026-10-06", Month: "2026-10", MonthLabel: "ต.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 150, ERPMin: 590, RunMin: 472, StopMin: 158, Qty: 785, IdealMin: 380, DefectQty: 0, QCReadyQty: 0, QStatus: domain.QCStatusPending},
	{Date: "2026-10-07", Month: "2026-10", MonthLabel: "ต.ค. 2026", MCCode: "S-TW-21", PlannedMin: 480, OTMin: 120, ERPMin: 560, RunMin: 438, StopMin: 162, Qty: 720, IdealMin: 348, DefectQty: 0, QCReadyQty: 0, QStatus: domain.QCStatusPending},
}

var paretoReasons = []domain.ParetoReason{
	{Reason: "ตั้งเครื่อง / ลับมีด (ERP)", Minutes: 5420, DataSource: domain.SourceReal},
	{Reason: "เปลี่ยนม้วนลวด / Setup", Minutes: 4310, DataSource: domain.SourceSimulated},
	{Reason: "สายขาด / ต่อสาย", Minutes: 3680, DataSource: domain.SourceSimulated},
	{Reason: "รอวัตถุดิบ / รอแผน", Minutes: 2590, DataSource: domain.SourceSimulated},
	{Reason: "ซ่อมบำรุงย่อย / อื่นๆ", Minutes: 1845, DataSource: domain.SourceSimulated},
}

var monthlyComparison = []domain.M03MonthlyRow{
	{Month: "2026-05", MonthLabel: "พ.ค. 2026", ShortLabel: "พ.ค.", ERPMin: 12800, RunMin: 10368, LostMin: 2432, DiffPct: 19.0},
	{Month: "2026-06", MonthLabel: "มิ.ย. 2026", ShortLabel: "มิ.ย.", ERPMin: 13400, RunMin: 10988, LostMin: 2412, DiffPct: 18.0},
	{Month: "2026-07", MonthLabel: "ก.ค. 2026", ShortLabel: "ก.ค.", ERPMin: 13950, RunMin: 11160, LostMin: 2790, DiffPct: 20.0},
	{Month: "2026-08", MonthLabel: "ส.ค. 2026", ShortLabel: "ส.ค.", ERPMin: 14800, RunMin: 11026, LostMin: 3774, DiffPct: 25.5},
	{Month: "2026-09", MonthLabel: "ก.ย. 2026", ShortLabel: "ก.ย.", ERPMin: 14150, RunMin: 10684, LostMin: 3466, DiffPct: 24.5},
	{Month: "2026-10", MonthLabel: "ต.ค. 2026", ShortLabel: "ต.ค.", ERPMin: 13200, RunMin: 10692, LostMin: 2508, DiffPct: 19.0},
}
