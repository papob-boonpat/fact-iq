package memory

import "factiq/internal/domain"

func ptrF(v float64) *float64 { return &v }
func ptrI(v int) *int         { return &v }

var operatorRecords = []domain.OperatorRecord{
	{ID: "OP-01", Name: "สมชาย ใจดี", Rounds: 68, WorkMin: 19200, Qty: 16200, IdealMin: 20736, Lots: 24, Machine: "S-TW-21", SKU: "FGI2NCN011-001", SoloQ: ptrF(99.5), SoloLots: 16, EstQ: ptrF(99.3), SharedLots: 8},
	{ID: "OP-02", Name: "นภา ศรีสุข", Rounds: 62, WorkMin: 17400, Qty: 14100, IdealMin: 17922, Lots: 21, Machine: "S-TW-21", SKU: "FGI2NCN011-001", SoloQ: ptrF(99.2), SoloLots: 14, EstQ: ptrF(99.0), SharedLots: 7},
	{ID: "OP-03", Name: "วิชัย รักงาน", Rounds: 55, WorkMin: 15600, Qty: 11850, IdealMin: 14508, Lots: 19, Machine: "S-TW-21", SKU: "FGI2NCN011-001", SoloQ: ptrF(98.8), SoloLots: 12, EstQ: ptrF(98.6), SharedLots: 7},
	{ID: "OP-04", Name: "ประเสริฐ มั่นคง", Rounds: 49, WorkMin: 13800, Qty: 9420, IdealMin: 10902, Lots: 17, Machine: "S-TW-21", SKU: "FGI2NCN008-002", SoloQ: ptrF(98.1), SoloLots: 10, EstQ: ptrF(97.9), SharedLots: 7},
	{ID: "OP-05", Name: "กิตติพงษ์ ทองดี", Rounds: 44, WorkMin: 12600, Qty: 8190, IdealMin: 9576, Lots: 15, Machine: "S-TW-21", SKU: "FGI2NCN008-002", SoloQ: nil, SoloLots: 0, EstQ: ptrF(97.5), SharedLots: 15},
	{ID: "OP-06", Name: "สุภาพร วงศ์ษา", Rounds: 38, WorkMin: 10800, Qty: 6480, IdealMin: 7992, Lots: 13, Machine: "S-TW-21", SKU: "FGI2NCN011-001", SoloQ: ptrF(99.0), SoloLots: 8, EstQ: ptrF(98.8), SharedLots: 5},
}
