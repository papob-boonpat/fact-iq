// Package service contains the application use cases. It depends on the
// repository interfaces below, never on a concrete data store.
package service

import (
	"context"

	"factiq/internal/domain"
)

// AccountRepository looks up login accounts.
type AccountRepository interface {
	// FindByUsername returns domain.ErrNotFound when there is no such account.
	FindByUsername(ctx context.Context, username string) (domain.Account, error)
}

// MachineRepository provides machine, signal and ERP data.
// Implementations must return slices that callers may modify.
type MachineRepository interface {
	Machine(ctx context.Context) (domain.MachineInfo, error)
	// DailyRecords returns all records ordered by date ascending.
	DailyRecords(ctx context.Context) ([]domain.DailyRecord, error)
	// TimelineDates lists the days offered by the detail view, default first.
	TimelineDates(ctx context.Context) ([]string, error)
	Timeline(ctx context.Context, date string) (domain.DayTimeline, error)
	ERPScans(ctx context.Context, date string) ([]domain.ERPScanRow, error)
	ParetoReasons(ctx context.Context) ([]domain.ParetoReason, error)
	// MonthlyComparison returns ERP-versus-run time ordered by month ascending.
	MonthlyComparison(ctx context.Context) ([]domain.M03MonthlyRow, error)
}

// OperatorRepository provides raw operator totals.
type OperatorRepository interface {
	Operators(ctx context.Context) ([]domain.OperatorRecord, error)
}

// QualityRepository provides data-issue and QC information.
type QualityRepository interface {
	// DataIssues returns all issue summaries and the sample rows.
	DataIssues(ctx context.Context) (domain.A01IssuesResponse, error)
	QCStatus(ctx context.Context) (domain.A02QCStatusResponse, error)
}
