// Command worker runs ERP synchronisation, telemetry ingestion and snapshot
// recalculation. It is a skeleton: storage adapters are not written yet.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

// errNotImplemented keeps the skeleton from looking like a healthy worker.
var errNotImplemented = errors.New("worker not implemented: see backend/docs/erp-ingestion-plan.md")

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		logger.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

// run is the future composition root. Start order:
//
//  1. load config, open PostgreSQL, Redis and MQTT
//  2. mark RUNNING sync runs ABANDONED and requeue their requests
//  3. start the telemetry consumer and the recompute processor
//  4. per active machine: resume backfill, then a recovery sync
//  5. start the scheduler (three runs a day) and the request consumer
func run(context.Context) error {
	return errNotImplemented
}
