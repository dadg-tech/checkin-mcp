package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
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
	var db *store.Store
	var err error
	if databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); databaseURL != "" {
		if !strings.HasPrefix(databaseURL, "postgres://") && !strings.HasPrefix(databaseURL, "postgresql://") {
			return errors.New("DATABASE_URL must use the postgres:// or postgresql:// scheme")
		}
		db, err = store.OpenReadOnlyPostgres(ctx, databaseURL)
		if err != nil {
			return fmt.Errorf("open garage database: %w", err)
		}
	} else {
		dataDir := os.Getenv("DATA_DIR")
		if dataDir == "" {
			return errors.New("set DATABASE_URL for PostgreSQL or DATA_DIR for the directory containing checkin.sqlite")
		}
		db, err = store.OpenReadOnly(ctx, filepath.Join(dataDir, "checkin.sqlite"))
		if err != nil {
			return fmt.Errorf("open garage database: %w", err)
		}
	}
	defer db.DB.Close()
	return garagemcp.RunStdio(ctx, db)
}
