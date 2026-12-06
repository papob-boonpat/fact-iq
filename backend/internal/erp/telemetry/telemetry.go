// Package telemetry turns MQTT machine state messages into state intervals.
package telemetry

import (
	"context"
	"time"

	"factiq/internal/erp/reconcile"
	"factiq/internal/erp/staging"
)

// Topic is subscribed as a shared subscription; the wildcard is the machine code.
const Topic = "$share/factiq_workers/factiq/v1/machines/+/state"

// Event is one decoded message.
type Event struct {
	MachineCode string
	ObservedAt  time.Time
	State       string // RUN, STOP or UNKNOWN
	ReasonCode  string
	Seq         *int64
}

// Buffer is a Redis stream between the broker and the database. A message is
// acknowledged to MQTT only after Add succeeds.
type Buffer interface {
	Add(ctx context.Context, e Event) error
	Read(ctx context.Context, max int) (events []Event, ack func(context.Context) error, err error)
}

// IntervalBuilder rebuilds intervals from ordered events, so late or repeated
// messages give the same result. A silence longer than heartbeat ends the
// current interval; the gap is UNKNOWN. Intervals are split at Bangkok
// midnight, so overlap queries can bound started_at and skip old chunks.
type IntervalBuilder interface {
	Build(events []Event, heartbeat time.Duration) []reconcile.StateInterval
}

type Store interface {
	// InsertEvents ignores duplicates of (machine_code, observed_at).
	InsertEvents(ctx context.Context, events []Event) error
	// Rebuild recalculates the intervals around the given span and returns the
	// machine days to recompute, including the previous production date.
	Rebuild(ctx context.Context, machineCode string, span reconcile.Interval, b IntervalBuilder) ([]staging.MachineDay, error)
}
