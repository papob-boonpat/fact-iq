// Package memory is an in-memory implementation of the repository interfaces,
// seeded with deterministic demo data. Replace it with a database-backed
// package without touching the service or HTTP layers.
package memory

import (
	"context"
	"slices"

	"factiq/internal/domain"
	"factiq/internal/service"
)

// Store serves the demo data. It is safe for concurrent use because it only
// hands out copies.
type Store struct{}

var (
	_ service.AccountRepository  = Store{}
	_ service.MachineRepository  = Store{}
	_ service.OperatorRepository = Store{}
	_ service.QualityRepository  = Store{}
)

func NewStore() Store { return Store{} }

func (Store) FindByUsername(_ context.Context, username string) (domain.Account, error) {
	account, ok := demoAccounts[username]
	if !ok {
		return domain.Account{}, domain.ErrNotFound
	}
	return account, nil
}

func (Store) Machine(context.Context) (domain.MachineInfo, error) {
	return machine, nil
}

func (Store) DailyRecords(context.Context) ([]domain.DailyRecord, error) {
	return slices.Clone(dailyRecords), nil
}

func (Store) TimelineDates(context.Context) ([]string, error) {
	return slices.Clone(timelineDates), nil
}

func (Store) Timeline(_ context.Context, date string) (domain.DayTimeline, error) {
	return timelineFor(date), nil
}

func (Store) ERPScans(_ context.Context, date string) ([]domain.ERPScanRow, error) {
	return erpScansFor(date), nil
}

func (Store) ParetoReasons(context.Context) ([]domain.ParetoReason, error) {
	return slices.Clone(paretoReasons), nil
}

func (Store) MonthlyComparison(context.Context) ([]domain.M03MonthlyRow, error) {
	return slices.Clone(monthlyComparison), nil
}

func (Store) Operators(context.Context) ([]domain.OperatorRecord, error) {
	return slices.Clone(operatorRecords), nil
}

func (Store) DataIssues(context.Context) (domain.A01IssuesResponse, error) {
	return dataIssues(), nil
}

func (Store) QCStatus(context.Context) (domain.A02QCStatusResponse, error) {
	return qcStatus(), nil
}
