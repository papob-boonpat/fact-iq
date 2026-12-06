package service

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"factiq/internal/domain"
)

// Limits on sync requests, in days.
const (
	MaxOnDemandDays = 31
	MaxManualDays   = 366
	// MaxImportRows bounds one CSV or JSON import.
	MaxImportRows = 5000
)

var (
	datePattern  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	monthPattern = regexp.MustCompile(`^\d{4}-\d{2}$`)
	clockPattern = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	bangkok      = time.FixedZone("Asia/Bangkok", 7*3600)
)

// Admin holds the sync-request and master-data use cases. Who may call them is
// decided by the router, not here.
type Admin struct {
	repo     AdminRepository
	machines MachineRepository
	now      func() time.Time
}

func NewAdmin(repo AdminRepository, machines MachineRepository) *Admin {
	return &Admin{repo: repo, machines: machines, now: time.Now}
}

func bad(field, message string) error { return &domain.InputError{Field: field, Message: message} }

func parseDate(field, v string) (time.Time, error) {
	if !datePattern.MatchString(v) {
		return time.Time{}, bad(field, field+" ต้องอยู่ในรูปแบบ YYYY-MM-DD")
	}
	t, err := time.ParseInLocation(time.DateOnly, v, bangkok)
	if err != nil {
		return time.Time{}, bad(field, field+" ไม่ใช่วันที่ที่ถูกต้อง")
	}
	return t, nil
}

func (a *Admin) knownMachine(ctx context.Context, code string) error {
	codes, err := a.machines.MachineCodes(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(codes, code) {
		return bad("machine", "ไม่พบเครื่องนี้")
	}
	return nil
}

// RequestSync queues an on-demand (any user) or manual (admin) sync.
func (a *Admin) RequestSync(ctx context.Context, kind string, user domain.User, in domain.SyncRequestInput) (domain.SyncRequest, error) {
	from, err := parseDate("from", in.From)
	if err != nil {
		return domain.SyncRequest{}, err
	}
	to, err := parseDate("to", in.To)
	if err != nil {
		return domain.SyncRequest{}, err
	}
	limit := MaxOnDemandDays
	if kind == "MANUAL" {
		limit = MaxManualDays
	}
	switch {
	case to.Before(from):
		return domain.SyncRequest{}, bad("to", "วันสิ้นสุดต้องไม่ก่อนวันเริ่มต้น")
	case int(to.Sub(from).Hours()/24)+1 > limit:
		return domain.SyncRequest{}, bad("to", fmt.Sprintf("ช่วงวันที่ยาวเกิน %d วัน", limit))
	case to.After(a.now().In(bangkok)):
		return domain.SyncRequest{}, bad("to", "ไม่สามารถซิงก์วันที่ในอนาคต")
	}
	if err := a.knownMachine(ctx, in.Machine); err != nil {
		return domain.SyncRequest{}, err
	}
	return a.repo.EnqueueSync(ctx, kind, in.Machine, from, to, user.Username)
}

func (a *Admin) SyncStatus(ctx context.Context, user domain.User, machine, month string) (domain.SyncStatus, error) {
	if month == "" {
		month = a.now().In(bangkok).Format("2006-01")
	}
	if !monthPattern.MatchString(month) {
		return domain.SyncStatus{}, bad("month", "month ต้องอยู่ในรูปแบบ YYYY-MM")
	}
	if err := a.knownMachine(ctx, machine); err != nil {
		return domain.SyncStatus{}, err
	}
	return a.repo.SyncStatus(ctx, machine, month, user.Username)
}

func (a *Admin) Machines(ctx context.Context) ([]domain.MachineConfig, error) {
	return a.repo.Machines(ctx)
}

func (a *Admin) SaveMachine(ctx context.Context, m domain.MachineConfig) error {
	m.Code = strings.TrimSpace(m.Code)
	switch {
	case m.Code == "" || len(m.Code) > 64:
		return bad("machine_code", "ต้องระบุรหัสเครื่อง (ไม่เกิน 64 ตัวอักษร)")
	case !clockPattern.MatchString(m.ShiftStart) || !clockPattern.MatchString(m.ShiftEnd) || m.ShiftEnd <= m.ShiftStart:
		return bad("shift", "เวลากะต้องเป็น HH:MM และเวลาเลิกต้องหลังเวลาเริ่ม")
	case m.BreakMin < 0 || m.BreakMin > 480:
		return bad("break_min", "เวลาพักต้องอยู่ระหว่าง 0–480 นาที")
	case m.HeartbeatTimeoutSec < 5 || m.HeartbeatTimeoutSec > 3600:
		return bad("heartbeat_timeout_sec", "ต้องอยู่ระหว่าง 5–3600 วินาที")
	}
	if m.BackfillFrom != "" {
		if _, err := parseDate("backfill_from", m.BackfillFrom); err != nil {
			return err
		}
	}
	return a.repo.SaveMachine(ctx, m)
}

func (a *Admin) Calendar(ctx context.Context, machine, month string) ([]domain.CalendarDay, error) {
	if !monthPattern.MatchString(month) {
		return nil, bad("month", "month ต้องอยู่ในรูปแบบ YYYY-MM")
	}
	if err := a.knownMachine(ctx, machine); err != nil {
		return nil, err
	}
	return a.repo.CalendarDays(ctx, machine, month)
}

// SaveCalendar validates every row first; nothing is saved if one is wrong.
func (a *Admin) SaveCalendar(ctx context.Context, rows []domain.CalendarDay) (int, error) {
	if len(rows) == 0 || len(rows) > MaxImportRows {
		return 0, bad("rows", fmt.Sprintf("ต้องมี 1–%d แถว", MaxImportRows))
	}
	known, err := a.machines.MachineCodes(ctx)
	if err != nil {
		return 0, err
	}
	for i, r := range rows {
		line := fmt.Sprintf("แถว %d: ", i+1)
		if !slices.Contains(known, r.Machine) {
			return 0, bad("machine_code", line+"ไม่พบเครื่อง "+r.Machine)
		}
		if _, err := parseDate("work_date", r.Date); err != nil {
			return 0, bad("work_date", line+"วันที่ต้องเป็น YYYY-MM-DD")
		}
		if r.PlannedMin < 0 || r.PlannedMin > 1440 || r.BreakMin < 0 || r.BreakMin > 1440 || (r.OTMin != nil && (*r.OTMin < 0 || *r.OTMin > 1440)) {
			return 0, bad("minutes", line+"planned_min, ot_min และ break_min ต้องอยู่ระหว่าง 0–1440")
		}
	}
	return len(rows), a.repo.SaveCalendar(ctx, rows)
}

func (a *Admin) PartStandards(ctx context.Context) ([]domain.PartStandard, error) {
	return a.repo.PartStandards(ctx)
}

func (a *Admin) SavePartStandards(ctx context.Context, rows []domain.PartStandard) (int, error) {
	if len(rows) == 0 || len(rows) > MaxImportRows {
		return 0, bad("rows", fmt.Sprintf("ต้องมี 1–%d แถว", MaxImportRows))
	}
	for i, r := range rows {
		line := fmt.Sprintf("แถว %d: ", i+1)
		if strings.TrimSpace(r.PartNo) == "" || strings.TrimSpace(r.Process) == "" {
			return 0, bad("part_no", line+"ต้องมี part_no และ process_name")
		}
		if _, err := parseDate("valid_from", r.ValidFrom); err != nil {
			return 0, bad("valid_from", line+"valid_from ต้องเป็น YYYY-MM-DD")
		}
		if !(r.StdCTMin > 0) || r.StdCTMin > 100000 {
			return 0, bad("std_ct_min", line+"std_ct_min ต้องมากกว่า 0")
		}
	}
	return len(rows), a.repo.SavePartStandards(ctx, rows)
}

func (a *Admin) Devices(ctx context.Context) ([]domain.Device, error) { return a.repo.Devices(ctx) }

func (a *Admin) SaveDevice(ctx context.Context, d domain.Device) error {
	d.Key = strings.TrimSpace(d.Key)
	if d.Key == "" || len(d.Key) > 128 {
		return bad("device_key", "ต้องระบุ MAC หรือ MachineID ของกล่อง")
	}
	if d.Kind != "MAC" && d.Kind != "MACHINE_ID" {
		return bad("key_kind", "key_kind ต้องเป็น MAC หรือ MACHINE_ID")
	}
	if err := a.knownMachine(ctx, d.Machine); err != nil {
		return err
	}
	return a.repo.SaveDevice(ctx, d)
}

func (a *Admin) DeleteDevice(ctx context.Context, key string) error {
	return a.repo.DeleteDevice(ctx, key)
}
