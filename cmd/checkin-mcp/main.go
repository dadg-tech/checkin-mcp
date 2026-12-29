package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/dadg-tech/checkin-mcp/internal/garagemcp"
	"github.com/dadg-tech/checkin-mcp/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("checkin-mcp", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	if len(os.Args) != 1 {
		return errors.New("usage: DATA_DIR=/path/to/garage-data checkin-mcp (SQLite) or DATABASE_URL=postgres://... checkin-mcp (PostgreSQL)")
	}
	carID, err := parseCarID(os.Getenv("CHECKIN_CAR_ID"))
	if err != nil {
		return err
	}
	var db *store.Store
	if databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); databaseURL != "" {
		if !strings.HasPrefix(databaseURL, "postgres://") && !strings.HasPrefix(databaseURL, "postgresql://") {
			return errors.New("DATABASE_URL must use the postgres:// or postgresql:// scheme")
		}
		db, err = store.OpenReadOnlyPostgresForCar(ctx, databaseURL, carID)
		if err != nil {
			return fmt.Errorf("open garage database: %w", err)
		}
	} else {
		dataDir := os.Getenv("DATA_DIR")
		if dataDir == "" {
			return errors.New("set DATABASE_URL for PostgreSQL or DATA_DIR for the directory containing checkin.sqlite")
		}
		db, err = store.OpenReadOnlyForCar(ctx, filepath.Join(dataDir, "checkin.sqlite"), carID)
		if err != nil {
			return fmt.Errorf("open garage database: %w", err)
		}
	}
	defer db.DB.Close()
	return garagemcp.RunStdio(ctx, db)
}

func parseCarID(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 1, nil
	}
	carID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || carID <= 0 {
		return 0, fmt.Errorf("CHECKIN_CAR_ID must be a positive integer, got %q", raw)
	}
	return carID, nil
}
