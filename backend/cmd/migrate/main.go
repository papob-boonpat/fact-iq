// Command migrate applies the SQL files in backend/migrations in order.
//
//	migrate            apply every pending *.up.sql
//	migrate status     list applied and pending versions, change nothing
//
// There is deliberately no "down": on a shared database it drops data. Run the
// *.down.sql files by hand when you mean it.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"factiq/internal/config"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run() error {
	if _, err := config.LoadDotEnv(); err != nil {
		return err
	}
	cfg, err := config.LoadWorker()
	if err != nil {
		return err
	}
	dir := "migrations"
	if v := os.Getenv("MIGRATIONS_DIR"); v != "" {
		dir = v
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.up.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return fmt.Errorf("no *.up.sql files in %s (run from backend/ or set MIGRATIONS_DIR)", dir)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		// pgx errors can echo the connection string; keep the user and host only.
		return fmt.Errorf("connect to database: %s", redact(err.Error(), cfg.DatabaseURL))
	}
	defer conn.Close(ctx)

	// One migrator at a time.
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(7461001)`); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS core`); err != nil {
		return fmt.Errorf("create schema core: %w", err)
	}
	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS core.schema_migrations (
		version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	applied := map[string]bool{}
	rows, err := conn.Query(ctx, `SELECT version FROM core.schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return err
		}
		applied[v] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	statusOnly := len(os.Args) > 1 && os.Args[1] == "status"
	for _, f := range files {
		version := strings.TrimSuffix(filepath.Base(f), ".up.sql")
		if applied[version] {
			fmt.Println("applied  ", version)
			continue
		}
		if statusOnly {
			fmt.Println("PENDING  ", version)
			continue
		}
		sqlText, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		// Each file carries its own BEGIN/COMMIT; the version row is written after.
		if _, err := conn.Exec(ctx, string(sqlText)); err != nil {
			return fmt.Errorf("%s: %w", version, err)
		}
		if _, err := conn.Exec(ctx, `INSERT INTO core.schema_migrations (version) VALUES ($1)`, version); err != nil {
			return fmt.Errorf("record %s: %w", version, err)
		}
		fmt.Println("migrated ", version)
	}
	return nil
}

func redact(msg, dsn string) string {
	if i := strings.Index(dsn, "://"); i >= 0 {
		if at := strings.LastIndex(dsn, "@"); at > i {
			msg = strings.ReplaceAll(msg, dsn[i+3:at], "***")
		}
	}
	return msg
}
