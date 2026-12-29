package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("record not found")

type Store struct {
	DB    *sql.DB
	CarID int64
}

func (s *Store) carID() int64 {
	if s.CarID <= 0 {
		return 1
	}
	return s.CarID
}

// OpenReadOnly opens an initialized SQLite garage database for car 1.
func OpenReadOnly(ctx context.Context, path string) (*Store, error) {
	return OpenReadOnlyForCar(ctx, path, 1)
}

// OpenReadOnlyForCar opens an initialized SQLite garage database for read-only
// queries scoped to a single car.
func OpenReadOnlyForCar(ctx context.Context, path string, carID int64) (*Store, error) {
	if carID <= 0 {
		return nil, fmt.Errorf("car id must be positive, got %d", carID)
	}
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := openSQLite(path, "mode=ro")
	if err != nil {
		return nil, err
	}
	var tables int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sqlite_schema WHERE type = 'table'
		AND name IN ('expenses', 'maintenance_items', 'car_issues', 'service_logs', 'attachments')`).Scan(&tables); err != nil {
		db.Close()
		return nil, fmt.Errorf("inspect garage database: %w", err)
	}
	if tables != 5 {
		db.Close()
		return nil, errors.New("garage database is not initialized; run checkin serve first")
	}
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cars WHERE id = ?)`, carID).Scan(&exists); err != nil {
		db.Close()
		return nil, fmt.Errorf("inspect garage database: %w", err)
	}
	if !exists {
		db.Close()
		return nil, fmt.Errorf("car %d not found in garage database", carID)
	}
	return &Store{DB: db, CarID: carID}, nil
}

// OpenReadOnlyPostgres opens an initialized PostgreSQL garage database for
// read-only queries scoped to car 1. The DSN must use the postgres:// or
// postgresql:// scheme. It enforces default_transaction_read_only=on via pgx
// runtime parameters and verifies the setting on every newly established
// connection.
func OpenReadOnlyPostgres(ctx context.Context, dsn string) (*Store, error) {
	return OpenReadOnlyPostgresForCar(ctx, dsn, 1)
}

// OpenReadOnlyPostgresForCar opens an initialized PostgreSQL garage database
// for read-only queries scoped to a single car.
func OpenReadOnlyPostgresForCar(ctx context.Context, dsn string, carID int64) (*Store, error) {
	if carID <= 0 {
		return nil, fmt.Errorf("car id must be positive, got %d", carID)
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres dsn: %w", err)
	}
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = map[string]string{}
	}
	// PostgreSQL applies direct startup parameters after options, so set the
	// runtime parameter directly and strip any options override.
	if opts, ok := cfg.RuntimeParams["options"]; ok {
		if cleaned := stripReadOnlyOption(opts); cleaned == "" {
			delete(cfg.RuntimeParams, "options")
		} else {
			cfg.RuntimeParams["options"] = cleaned
		}
	}
	cfg.RuntimeParams["default_transaction_read_only"] = "on"

	baseConnector := stdlib.GetConnector(*cfg, stdlib.OptionAfterConnect(func(ctx context.Context, conn *pgx.Conn) error {
		var ro string
		if err := conn.QueryRow(ctx, "SHOW default_transaction_read_only").Scan(&ro); err != nil {
			return fmt.Errorf("verify read-only session: %w", err)
		}
		if strings.ToLower(strings.TrimSpace(ro)) != "on" {
			return fmt.Errorf("postgres session is not read-only (default_transaction_read_only=%q)", ro)
		}
		return nil
	}))
	db := sql.OpenDB(&pgRebindConnector{
		connector: baseConnector,
		drv:       pgRebindDriver{base: stdlib.GetDefaultDriver()},
	})
	db.SetMaxOpenConns(1)
	var tables int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'
		AND table_name IN ('cars', 'expenses', 'maintenance_items', 'car_issues', 'service_logs', 'attachments')`).Scan(&tables); err != nil {
		db.Close()
		return nil, fmt.Errorf("inspect garage database: %w", err)
	}
	if tables != 6 {
		db.Close()
		return nil, errors.New("garage database is not initialized; run checkin serve first")
	}
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cars WHERE id = ?)`, carID).Scan(&exists); err != nil {
		db.Close()
		return nil, fmt.Errorf("inspect garage database: %w", err)
	}
	if !exists {
		db.Close()
		return nil, fmt.Errorf("car %d not found in garage database", carID)
	}
	return &Store{DB: db, CarID: carID}, nil
}

func stripReadOnlyOption(options string) string {
	fields := strings.Fields(options)
	out := make([]string, 0, len(fields))
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		lower := strings.ToLower(f)
		if lower == "-c" && i+1 < len(fields) && strings.HasPrefix(strings.ToLower(fields[i+1]), "default_transaction_read_only=") {
			i++
			continue
		}
		if strings.HasPrefix(lower, "-cdefault_transaction_read_only=") || strings.HasPrefix(lower, "--default_transaction_read_only=") {
			continue
		}
		out = append(out, f)
	}
	return strings.Join(out, " ")
}

func openSQLite(path, options string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dsn := url.URL{
		Scheme:   "file",
		Path:     filepath.ToSlash(absolute),
		RawQuery: "_pragma=busy_timeout(5000)&" + options,
	}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	// Serialize short repository transactions and session writes inside this process.
	db.SetMaxOpenConns(1)
	return db, nil
}
