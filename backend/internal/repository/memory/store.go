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

// known rejects a machine other than the one the demo data describes.
func known(machineCode string) error {
	if machineCode != machine.Code {
		return domain.ErrNotFound
	}
	return nil
}

func (Store) MachineCodes(context.Context) ([]string, error) {
	return []string{machine.Code}, nil
}

func (Store) Machine(_ context.Context, machineCode string) (domain.MachineInfo, error) {
	return machine, known(machineCode)
}

func (Store) DailyRecords(_ context.Context, machineCode string) ([]domain.DailyRecord, error) {
	return slices.Clone(dailyRecords), known(machineCode)
}

func (Store) TimelineDates(_ context.Context, machineCode string) ([]string, error) {
	return slices.Clone(timelineDates), known(machineCode)
}

func (Store) Timeline(_ context.Context, machineCode, date string) (domain.DayTimeline, error) {
	return timelineFor(date), known(machineCode)
}

func (Store) ERPScans(_ context.Context, machineCode, date string) ([]domain.ERPScanRow, error) {
	return erpScansFor(date), known(machineCode)
}

func (Store) ParetoReasons(_ context.Context, machineCode string) ([]domain.ParetoReason, error) {
	return slices.Clone(paretoReasons), known(machineCode)
}

func (Store) MonthlyComparison(_ context.Context, machineCode string) ([]domain.M03MonthlyRow, error) {
	return slices.Clone(monthlyComparison), known(machineCode)
}

// Operators serves the single demo machine whatever the filter says.
func (Store) Operators(context.Context, string) ([]domain.OperatorRecord, error) {
	return slices.Clone(operatorRecords), nil
}

func (Store) DataIssues(_ context.Context, machineCode string) (domain.A01IssuesResponse, error) {
	return dataIssues(), known(machineCode)
}

func (Store) QCStatus(_ context.Context, machineCode string) (domain.A02QCStatusResponse, error) {
	return qcStatus(), known(machineCode)
}
