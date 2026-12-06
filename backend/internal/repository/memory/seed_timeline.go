package memory

import "factiq/internal/domain"

// timelineFor builds a fresh timeline; unknown dates get the default day.
func timelineFor(date string) domain.DayTimeline {
	var machineRow, erpRow []domain.GanttSegment
	switch date {
	case "2026-09-11":
		machineRow = []domain.GanttSegment{
			{StartMin: 360, EndMin: 480, StartStr: "06:00", EndStr: "08:00", State: domain.SegmentRest, Label: "ก่อนเริ่มกะ"},
			{StartMin: 480, EndMin: 610, StartStr: "08:00", EndStr: "10:10", State: domain.SegmentRun, Label: "เดินเครื่องปกติ"},
			{StartMin: 610, EndMin: 635, StartStr: "10:10", EndStr: "10:35", State: domain.SegmentStop, Label: "เปลี่ยนม้วนลวด"},
			{StartMin: 635, EndMin: 720, StartStr: "10:35", EndStr: "12:00", State: domain.SegmentRun, Label: "เดินเครื่องปกติ"},
			{StartMin: 720, EndMin: 780, StartStr: "12:00", EndStr: "13:00", State: domain.SegmentRest, Label: "พักเที่ยง"},
			{StartMin: 780, EndMin: 980, StartStr: "13:00", EndStr: "16:20", State: domain.SegmentRun, Label: "เดินเครื่องปกติ"},
			{StartMin: 980, EndMin: 1020, StartStr: "16:20", EndStr: "17:00", State: domain.SegmentStop, Label: "ตั้งเครื่อง / ปรับความตึง"},
			{StartMin: 1020, EndMin: 1140, StartStr: "17:00", EndStr: "19:00", State: domain.SegmentRun, Label: "OT เดินเครื่อง"},
			{StartMin: 1140, EndMin: 1320, StartStr: "19:00", EndStr: "22:00", State: domain.SegmentRest, Label: "ปิดกะ"},
		}
		erpRow = []domain.GanttSegment{
			{StartMin: 480, EndMin: 720, StartStr: "08:00", EndStr: "12:00", State: domain.SegmentERP, Label: "LOT-260911-A (380 ชิ้น)"},
			{StartMin: 780, EndMin: 1140, StartStr: "13:00", EndStr: "19:00", State: domain.SegmentERP, Label: "LOT-260911-B (390 ชิ้น)"},
		}
	case "2026-09-09":
		machineRow = []domain.GanttSegment{
			{StartMin: 360, EndMin: 480, StartStr: "06:00", EndStr: "08:00", State: domain.SegmentRest, Label: "ก่อนเริ่มกะ"},
			{StartMin: 480, EndMin: 590, StartStr: "08:00", EndStr: "09:50", State: domain.SegmentRun, Label: "เดินเครื่องปกติ"},
			{StartMin: 590, EndMin: 640, StartStr: "09:50", EndStr: "10:40", State: domain.SegmentStop, Label: "สายขาด / ต่อสาย"},
			{StartMin: 640, EndMin: 720, StartStr: "10:40", EndStr: "12:00", State: domain.SegmentRun, Label: "เดินเครื่องปกติ"},
			{StartMin: 720, EndMin: 780, StartStr: "12:00", EndStr: "13:00", State: domain.SegmentRest, Label: "พักเที่ยง"},
			{StartMin: 780, EndMin: 950, StartStr: "13:00", EndStr: "15:50", State: domain.SegmentRun, Label: "เดินเครื่องปกติ"},
			{StartMin: 950, EndMin: 1020, StartStr: "15:50", EndStr: "17:00", State: domain.SegmentStop, Label: "รอวัตถุดิบ"},
			{StartMin: 1020, EndMin: 1080, StartStr: "17:00", EndStr: "18:00", State: domain.SegmentRun, Label: "OT เดินเครื่อง"},
			{StartMin: 1080, EndMin: 1320, StartStr: "18:00", EndStr: "22:00", State: domain.SegmentRest, Label: "ปิดกะ"},
		}
		erpRow = []domain.GanttSegment{
			{StartMin: 480, EndMin: 720, StartStr: "08:00", EndStr: "12:00", State: domain.SegmentERP, Label: "LOT-260909-A (310 ชิ้น)"},
			{StartMin: 780, EndMin: 1080, StartStr: "13:00", EndStr: "18:00", State: domain.SegmentERP, Label: "LOT-260909-B (350 ชิ้น)"},
		}
	default: // 2026-09-10
		machineRow = []domain.GanttSegment{
			{StartMin: 360, EndMin: 480, StartStr: "06:00", EndStr: "08:00", State: domain.SegmentRest, Label: "ก่อนเริ่มกะ"},
			{StartMin: 480, EndMin: 600, StartStr: "08:00", EndStr: "10:00", State: domain.SegmentRun, Label: "เดินเครื่องปกติ"},
			{StartMin: 600, EndMin: 638, StartStr: "10:00", EndStr: "10:38", State: domain.SegmentStop, Label: "ตั้งเครื่อง / ลับมีด"},
			{StartMin: 638, EndMin: 720, StartStr: "10:38", EndStr: "12:00", State: domain.SegmentRun, Label: "เดินเครื่องปกติ"},
			{StartMin: 720, EndMin: 780, StartStr: "12:00", EndStr: "13:00", State: domain.SegmentRest, Label: "พักเที่ยง"},
			{StartMin: 780, EndMin: 940, StartStr: "13:00", EndStr: "15:40", State: domain.SegmentRun, Label: "เดินเครื่องปกติ"},
			{StartMin: 940, EndMin: 988, StartStr: "15:40", EndStr: "16:28", State: domain.SegmentStop, Label: "เปลี่ยนม้วนลวด"},
			{StartMin: 988, EndMin: 1020, StartStr: "16:28", EndStr: "17:00", State: domain.SegmentRun, Label: "เดินเครื่องปกติ"},
			{StartMin: 1020, EndMin: 1100, StartStr: "17:00", EndStr: "18:20", State: domain.SegmentRun, Label: "OT เดินเครื่อง"},
			{StartMin: 1100, EndMin: 1140, StartStr: "18:20", EndStr: "19:00", State: domain.SegmentStop, Label: "ทำความสะอาด / ตรวจเช็ค"},
			{StartMin: 1140, EndMin: 1170, StartStr: "19:00", EndStr: "19:30", State: domain.SegmentRun, Label: "OT เดินเครื่อง"},
			{StartMin: 1170, EndMin: 1320, StartStr: "19:30", EndStr: "22:00", State: domain.SegmentRest, Label: "ปิดกะ"},
		}
		erpRow = []domain.GanttSegment{
			{StartMin: 482, EndMin: 718, StartStr: "08:02", EndStr: "11:58", State: domain.SegmentERP, Label: "LOT-260910-01 (360 ชิ้น)"},
			{StartMin: 782, EndMin: 1015, StartStr: "13:02", EndStr: "16:55", State: domain.SegmentERP, Label: "LOT-260910-02 (240 ชิ้น)"},
			{StartMin: 1020, EndMin: 1168, StartStr: "17:00", EndStr: "19:28", State: domain.SegmentERP, Label: "LOT-260910-03 (150 ชิ้น)"},
		}
	}
	return domain.DayTimeline{MachineRow: machineRow, ERPRow: erpRow}
}

// erpScansFor builds a fresh scan list; unknown dates get the default day.
func erpScansFor(date string) []domain.ERPScanRow {
	rows := []domain.ERPScanRow{
		{TimeRange: "08:02 - 11:58", Operator: "สมชาย ใจดี", Lot: "LOT-260910-01", Qty: 360, Note: "FGI2NCN011-001 · ตั้งเครื่องช่วงเช้า"},
		{TimeRange: "13:02 - 16:55", Operator: "วิชัย รักงาน", Lot: "LOT-260910-02", Qty: 240, Note: "FGI2NCN011-001 · เปลี่ยนม้วนลวด"},
		{TimeRange: "17:00 - 19:28", Operator: "สมชาย ใจดี", Lot: "LOT-260910-03", Qty: 150, Note: "OT กะเย็น"},
	}
	if date == "2026-09-11" {
		rows = []domain.ERPScanRow{
			{TimeRange: "08:00 - 12:00", Operator: "นภา ศรีสุข", Lot: "LOT-260911-A", Qty: 380, Note: "FGI2NCN008-002"},
			{TimeRange: "13:00 - 19:00", Operator: "สมชาย ใจดี", Lot: "LOT-260911-B", Qty: 390, Note: "FGI2NCN008-002 · OT"},
		}
	} else if date == "2026-09-09" {
		rows = []domain.ERPScanRow{
			{TimeRange: "08:00 - 12:00", Operator: "ประเสริฐ มั่นคง", Lot: "LOT-260909-A", Qty: 310, Note: "สายขาด 1 ครั้ง"},
			{TimeRange: "13:00 - 18:00", Operator: "วิชัย รักงาน", Lot: "LOT-260909-B", Qty: 350, Note: "รอวัตถุดิบช่วงบ่าย"},
		}
	}
	return rows
}
