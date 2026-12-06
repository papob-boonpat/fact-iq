package memory

import (
	"context"
	"time"

	"factiq/internal/domain"
)

// The demo store has no master data or sync queue: every admin call reports
// that PostgreSQL is needed.

func (Store) EnqueueSync(context.Context, string, string, time.Time, time.Time, string) (domain.SyncRequest, error) {
	return domain.SyncRequest{}, domain.ErrUnavailable
}
func (Store) SyncStatus(context.Context, string, string, string) (domain.SyncStatus, error) {
	return domain.SyncStatus{}, domain.ErrUnavailable
}
func (Store) Machines(context.Context) ([]domain.MachineConfig, error) {
	return nil, domain.ErrUnavailable
}
func (Store) SaveMachine(context.Context, domain.MachineConfig) error { return domain.ErrUnavailable }
func (Store) CalendarDays(context.Context, string, string) ([]domain.CalendarDay, error) {
	return nil, domain.ErrUnavailable
}
func (Store) SaveCalendar(context.Context, []domain.CalendarDay) error { return domain.ErrUnavailable }
func (Store) PartStandards(context.Context) ([]domain.PartStandard, error) {
	return nil, domain.ErrUnavailable
}
func (Store) SavePartStandards(context.Context, []domain.PartStandard) error {
	return domain.ErrUnavailable
}
func (Store) Devices(context.Context) ([]domain.Device, error) { return nil, domain.ErrUnavailable }
func (Store) SaveDevice(context.Context, domain.Device) error  { return domain.ErrUnavailable }
func (Store) DeleteDevice(context.Context, string) error       { return domain.ErrUnavailable }
