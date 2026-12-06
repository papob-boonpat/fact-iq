// Package service contains the application use cases. It depends on the
// repository interfaces below, never on a concrete data store.
package service

import (
	"context"
	"time"

	"factiq/internal/domain"
)

// AccountRepository looks up login accounts.
type AccountRepository interface {
	// FindByUsername returns domain.ErrNotFound when there is no such account.
	FindByUsername(ctx context.Context, username string) (domain.Account, error)
}

// MachineRepository provides machine, signal and ERP data of one machine.
// machineCode is always a code returned by MachineCodes; dates are Asia/Bangkok
// business dates written YYYY-MM-DD.
// Implementations must return slices that callers may modify.
type MachineRepository interface {
	// MachineCodes lists the active machines, default first.
	MachineCodes(ctx context.Context) ([]string, error)
	Machine(ctx context.Context, machineCode string) (domain.MachineInfo, error)
	// DailyRecords returns all records ordered by date ascending.
	DailyRecords(ctx context.Context, machineCode string) ([]domain.DailyRecord, error)
	// TimelineDates lists the days offered by the detail view, default first.
	TimelineDates(ctx context.Context, machineCode string) ([]string, error)
	Timeline(ctx context.Context, machineCode, date string) (domain.DayTimeline, error)
	ERPScans(ctx context.Context, machineCode, date string) ([]domain.ERPScanRow, error)
	ParetoReasons(ctx context.Context, machineCode string) ([]domain.ParetoReason, error)
	// MonthlyComparison returns ERP-versus-run time ordered by month ascending.
	MonthlyComparison(ctx context.Context, machineCode string) ([]domain.M03MonthlyRow, error)
}

// OperatorRepository provides raw operator totals.
type OperatorRepository interface {
	// Operators returns the totals per operator, part and machine. An empty
	// machineCode means every machine.
	Operators(ctx context.Context, machineCode string) ([]domain.OperatorRecord, error)
}

// QualityRepository provides data-issue and QC information of one machine.
type QualityRepository interface {
	// DataIssues returns all issue summaries and the issue rows. Issues that
	// name no machine are included for every machine.
	DataIssues(ctx context.Context, machineCode string) (domain.A01IssuesResponse, error)
	QCStatus(ctx context.Context, machineCode string) (domain.A02QCStatusResponse, error)
}

// AdminRepository serves sync requests and the master data the calculations
// depend on. Saving calendar, standard or machine rows queues the days they
// change for recalculation.
type AdminRepository interface {
	EnqueueSync(ctx context.Context, kind, machineCode string, from, to time.Time, requestedBy string) (domain.SyncRequest, error)
	SyncStatus(ctx context.Context, machineCode, month, requestedBy string) (domain.SyncStatus, error)
	Machines(ctx context.Context) ([]domain.MachineConfig, error)
	SaveMachine(ctx context.Context, m domain.MachineConfig) error
	CalendarDays(ctx context.Context, machineCode, month string) ([]domain.CalendarDay, error)
	SaveCalendar(ctx context.Context, rows []domain.CalendarDay) error
	PartStandards(ctx context.Context) ([]domain.PartStandard, error)
	SavePartStandards(ctx context.Context, rows []domain.PartStandard) error
	Devices(ctx context.Context) ([]domain.Device, error)
	SaveDevice(ctx context.Context, d domain.Device) error
	DeleteDevice(ctx context.Context, key string) error
}
