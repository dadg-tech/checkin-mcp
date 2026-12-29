package store

import (
	"context"
	"database/sql"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dadg-tech/checkin-mcp/internal/domain"
)

var sqliteFixtureSchema = []string{
	`CREATE TABLE cars (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		spec TEXT NOT NULL,
		odometer_km INTEGER NOT NULL,
		odometer_updated_at TEXT
	)`,
	`CREATE TABLE expenses (
		id INTEGER PRIMARY KEY,
		car_id INTEGER NOT NULL,
		entry_date TEXT NOT NULL,
		category TEXT NOT NULL,
		amount_kopecks INTEGER NOT NULL,
		liters_ml INTEGER,
		odometer_km INTEGER,
		comment TEXT NOT NULL,
		source TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE maintenance_items (
		id INTEGER PRIMARY KEY,
		car_id INTEGER NOT NULL,
		kind TEXT NOT NULL,
		title TEXT NOT NULL,
		notes TEXT NOT NULL,
		interval_months INTEGER,
		interval_km INTEGER,
		last_done_date TEXT,
		last_done_odometer_km INTEGER,
		due_date TEXT,
		due_odometer_km INTEGER,
		remind_days_before INTEGER NOT NULL,
		remind_km_before INTEGER NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE car_issues (
		id INTEGER PRIMARY KEY,
		car_id INTEGER NOT NULL,
		title TEXT NOT NULL,
		description TEXT NOT NULL,
		severity TEXT NOT NULL,
		status TEXT NOT NULL,
		reported_date TEXT NOT NULL,
		reported_odometer_km INTEGER,
		maintenance_item_id INTEGER,
		resolved_at TEXT,
		resolved_log_id INTEGER,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE service_logs (
		id INTEGER PRIMARY KEY,
		car_id INTEGER NOT NULL,
		kind TEXT NOT NULL,
		title TEXT NOT NULL,
		done_date TEXT NOT NULL,
		odometer_km INTEGER,
		amount_kopecks INTEGER,
		comment TEXT NOT NULL,
		maintenance_item_id INTEGER,
		issue_id INTEGER,
		expense_id INTEGER,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE attachments (
		id INTEGER PRIMARY KEY,
		car_id INTEGER NOT NULL,
		expense_id INTEGER,
		service_log_id INTEGER,
		deleted_at TEXT
	)`,
}

var postgresFixtureSchema = []string{
	`CREATE TABLE cars (
		id BIGINT PRIMARY KEY,
		name TEXT NOT NULL,
		spec TEXT NOT NULL,
		odometer_km BIGINT NOT NULL,
		odometer_updated_at TEXT
	)`,
	`CREATE TABLE expenses (
		id BIGINT PRIMARY KEY,
		car_id BIGINT NOT NULL,
		entry_date TEXT NOT NULL,
		category TEXT NOT NULL,
		amount_kopecks BIGINT NOT NULL,
		liters_ml BIGINT,
		odometer_km BIGINT,
		comment TEXT NOT NULL,
		source TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE maintenance_items (
		id BIGINT PRIMARY KEY,
		car_id BIGINT NOT NULL,
		kind TEXT NOT NULL,
		title TEXT NOT NULL,
		notes TEXT NOT NULL,
		interval_months BIGINT,
		interval_km BIGINT,
		last_done_date TEXT,
		last_done_odometer_km BIGINT,
		due_date TEXT,
		due_odometer_km BIGINT,
		remind_days_before BIGINT NOT NULL,
		remind_km_before BIGINT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE car_issues (
		id BIGINT PRIMARY KEY,
		car_id BIGINT NOT NULL,
		title TEXT NOT NULL,
		description TEXT NOT NULL,
		severity TEXT NOT NULL,
		status TEXT NOT NULL,
		reported_date TEXT NOT NULL,
		reported_odometer_km BIGINT,
		maintenance_item_id BIGINT,
		resolved_at TEXT,
		resolved_log_id BIGINT,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE service_logs (
		id BIGINT PRIMARY KEY,
		car_id BIGINT NOT NULL,
		kind TEXT NOT NULL,
		title TEXT NOT NULL,
		done_date TEXT NOT NULL,
		odometer_km BIGINT,
		amount_kopecks BIGINT,
		comment TEXT NOT NULL,
		maintenance_item_id BIGINT,
		issue_id BIGINT,
		expense_id BIGINT,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE attachments (
		id BIGINT PRIMARY KEY,
		car_id BIGINT NOT NULL,
		expense_id BIGINT,
		service_log_id BIGINT,
		deleted_at TEXT
	)`,
}

var fixtureSeed = []string{
	`INSERT INTO cars (id, name, spec, odometer_km, odometer_updated_at) VALUES
		(1, 'Lada Vesta', '1.6 MT', 15200, '2026-03-10')`,
	`INSERT INTO expenses (id, car_id, entry_date, category, amount_kopecks, liters_ml, odometer_km, comment, source, created_at, updated_at) VALUES
		(1, 1, '2026-03-01', 'fuel', 520000, 40000, 14800, 'АЗС Лукойл полный бак', 'manual', '2026-03-01T09:00:00', '2026-03-01T09:00:00'),
		(2, 1, '2026-03-05', 'fuel', 390000, 30000, 15200, 'АЗС Газпром', 'manual', '2026-03-05T09:00:00', '2026-03-05T09:00:00'),
		(3, 1, '2026-02-14', 'service', 1200000, NULL, 14000, 'Замена масла', 'manual', '2026-02-14T09:00:00', '2026-02-14T09:00:00'),
		(4, 1, '2026-03-08', 'wash', 300000, NULL, NULL, 'Мойка кузова', 'manual', '2026-03-08T09:00:00', '2026-03-08T09:00:00')`,
	`INSERT INTO maintenance_items (id, car_id, kind, title, notes, interval_months, interval_km, last_done_date, last_done_odometer_km, due_date, due_odometer_km, remind_days_before, remind_km_before, created_at, updated_at) VALUES
		(1, 1, 'service', 'Замена масла', '', 12, 10000, '2025-09-01', 10000, '2026-09-01', 20000, 14, 1000, '2025-09-01T09:00:00', '2025-09-01T09:00:00'),
		(2, 1, 'service', 'Тормозные колодки', '', NULL, NULL, NULL, NULL, '2026-03-15', 15250, 10, 200, '2025-10-01T09:00:00', '2025-10-01T09:00:00'),
		(3, 1, 'document', 'ОСАГО', '', 12, NULL, NULL, NULL, '2026-03-01', NULL, 14, 0, '2025-03-01T09:00:00', '2025-03-01T09:00:00')`,
	`INSERT INTO car_issues (id, car_id, title, description, severity, status, reported_date, reported_odometer_km, maintenance_item_id, resolved_at, resolved_log_id, created_at, updated_at) VALUES
		(1, 1, 'Стук в подвеске', 'Спереди справа', 'high', 'open', '2026-03-08', 15000, NULL, NULL, NULL, '2026-03-08T09:00:00', '2026-03-08T09:00:00'),
		(2, 1, 'Скрип тормозов', 'При торможении', 'low', 'resolved', '2026-01-10', 13000, NULL, '2026-02-01', 1, '2026-01-10T09:00:00', '2026-02-01T09:00:00')`,
	`INSERT INTO service_logs (id, car_id, kind, title, done_date, odometer_km, amount_kopecks, comment, maintenance_item_id, issue_id, expense_id, created_at, updated_at) VALUES
		(1, 1, 'repair', 'Замена колодок', '2026-02-01', 13200, 650000, 'Передние колодки', NULL, 2, 3, '2026-02-01T09:00:00', '2026-02-01T09:00:00'),
		(2, 1, 'service', 'Плановое ТО', '2026-03-06', 15000, NULL, 'ТО-2', 1, 1, NULL, '2026-03-06T09:00:00', '2026-03-06T09:00:00')`,
	`INSERT INTO attachments (id, car_id, expense_id, service_log_id, deleted_at) VALUES
		(1, 1, 2, NULL, NULL),
		(2, 1, NULL, 1, NULL),
		(3, 1, 2, NULL, '2026-03-09T09:00:00')`,
}

var multiCarSeed = []string{
	`INSERT INTO cars (id, name, spec, odometer_km, odometer_updated_at) VALUES
		(2, 'Toyota Camry', '2.5 AT', 5000, '2026-03-21')`,
	`INSERT INTO expenses (id, car_id, entry_date, category, amount_kopecks, liters_ml, odometer_km, comment, source, created_at, updated_at) VALUES
		(101, 2, '2026-03-20', 'fuel', 250000, 45000, 5000, 'Car2 fuel entry', 'manual', '2026-03-20T09:00:00', '2026-03-20T09:00:00'),
		(102, 2, '2026-03-21', 'service', 999900, NULL, 5000, 'Car2 service entry', 'manual', '2026-03-21T09:00:00', '2026-03-21T09:00:00')`,
	`INSERT INTO maintenance_items (id, car_id, kind, title, notes, interval_months, interval_km, last_done_date, last_done_odometer_km, due_date, due_odometer_km, remind_days_before, remind_km_before, created_at, updated_at) VALUES
		(101, 2, 'service', 'Car2 filter', '', NULL, NULL, NULL, NULL, '2026-04-01', NULL, 14, 0, '2026-01-01T09:00:00', '2026-01-01T09:00:00')`,
	`INSERT INTO car_issues (id, car_id, title, description, severity, status, reported_date, reported_odometer_km, maintenance_item_id, resolved_at, resolved_log_id, created_at, updated_at) VALUES
		(101, 2, 'Car2 brake noise', 'Rear axle', 'medium', 'open', '2026-03-20', 5000, NULL, NULL, NULL, '2026-03-20T09:00:00', '2026-03-20T09:00:00')`,
	`INSERT INTO service_logs (id, car_id, kind, title, done_date, odometer_km, amount_kopecks, comment, maintenance_item_id, issue_id, expense_id, created_at, updated_at) VALUES
		(101, 2, 'service', 'Car2 service log', '2026-03-21', 5000, 999900, 'Car2 log comment', NULL, 101, 102, '2026-03-21T09:00:00', '2026-03-21T09:00:00')`,
	`INSERT INTO attachments (id, car_id, expense_id, service_log_id, deleted_at) VALUES
		(101, 2, 101, NULL, NULL),
		(102, 2, NULL, 101, NULL)`,
}

func execAll(t *testing.T, ctx context.Context, db *sql.DB, statements []string) {
	t.Helper()
	for _, stmt := range statements {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("exec fixture statement: %v\n%s", err, stmt)
		}
	}
}

func createSQLiteFixture(t *testing.T, seeds ...[]string) string {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "checkin.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open sqlite fixture: %v", err)
	}
	execAll(t, ctx, db, sqliteFixtureSchema)
	for _, seed := range seeds {
		execAll(t, ctx, db, seed)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite fixture writer: %v", err)
	}
	return path
}

func openSQLiteFixture(t *testing.T) *Store {
	t.Helper()
	return openSQLiteFixtureForCar(t, 1)
}

func openSQLiteFixtureForCar(t *testing.T, carID int64, extraSeeds ...[]string) *Store {
	t.Helper()
	ctx := context.Background()
	seeds := append([][]string{fixtureSeed}, extraSeeds...)
	path := createSQLiteFixture(t, seeds...)
	store, err := OpenReadOnlyForCar(ctx, path, carID)
	if err != nil {
		t.Fatalf("OpenReadOnlyForCar(%d): %v", carID, err)
	}
	t.Cleanup(func() { _ = store.DB.Close() })
	return store
}

func pgFixtureSchema(t *testing.T, baseDSN string, setup func(ctx context.Context, dsn string)) (string, func()) {
	t.Helper()
	ctx := context.Background()
	admin, err := sql.Open("pgx", baseDSN)
	if err != nil {
		t.Fatalf("open postgres admin: %v", err)
	}
	if err := admin.PingContext(ctx); err != nil {
		admin.Close()
		t.Fatalf("ping postgres: %v", err)
	}
	schema := fmt.Sprintf("checkin_mcp_test_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		admin.Close()
		t.Fatalf("create schema: %v", err)
	}
	cleanup := func() {
		dropCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(dropCtx, `DROP SCHEMA "`+schema+`" CASCADE`); err != nil {
			t.Logf("drop schema %s: %v", schema, err)
		}
		_ = admin.Close()
	}
	t.Cleanup(cleanup)
	setupDSN, err := appendPostgresOption(baseDSN, "search_path="+schema)
	if err != nil {
		cleanup()
		t.Fatalf("build setup dsn: %v", err)
	}
	setup(ctx, setupDSN)
	return schema, cleanup
}

func seedPostgresFixture(t *testing.T, setupDSN string, seeds ...[]string) {
	t.Helper()
	ctx := context.Background()
	setup, err := sql.Open("pgx", setupDSN)
	if err != nil {
		t.Fatalf("open postgres setup: %v", err)
	}
	execAll(t, ctx, setup, postgresFixtureSchema)
	for _, seed := range seeds {
		execAll(t, ctx, setup, seed)
	}
	if err := setup.Close(); err != nil {
		t.Fatalf("close postgres setup: %v", err)
	}
}

func openPostgresFixture(t *testing.T, baseDSN string) *Store {
	t.Helper()
	return openPostgresFixtureForCar(t, baseDSN, 1)
}

func openPostgresFixtureForCar(t *testing.T, baseDSN string, carID int64, extraSeeds ...[]string) *Store {
	t.Helper()
	ctx := context.Background()
	seeds := append([][]string{fixtureSeed}, extraSeeds...)
	schema, _ := pgFixtureSchema(t, baseDSN, func(ctx context.Context, dsn string) {
		seedPostgresFixture(t, dsn, seeds...)
	})
	storeDSN, err := appendPostgresOption(baseDSN, "search_path="+schema)
	if err != nil {
		t.Fatalf("build store dsn: %v", err)
	}
	store, err := OpenReadOnlyPostgresForCar(ctx, storeDSN, carID)
	if err != nil {
		t.Fatalf("OpenReadOnlyPostgresForCar(%d): %v", carID, err)
	}
	t.Cleanup(func() { _ = store.DB.Close() })
	return store
}

func openPostgresFixtureForRejectedCar(t *testing.T, baseDSN string, schema string) error {
	t.Helper()
	storeDSN, err := appendPostgresOption(baseDSN, "search_path="+schema)
	if err != nil {
		t.Fatalf("build store dsn: %v", err)
	}
	store, err := OpenReadOnlyPostgresForCar(context.Background(), storeDSN, 99)
	if store != nil {
		_ = store.DB.Close()
		t.Fatal("OpenReadOnlyPostgresForCar accepted nonexistent car 99")
	}
	if err == nil {
		t.Fatal("OpenReadOnlyPostgresForCar returned no error for nonexistent car 99")
	}
	return err
}

func TestStoreReadQueries(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		verifyStoreReadQueries(t, openSQLiteFixture(t))
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("CHECKIN_TEST_POSTGRES_URL")
		if dsn == "" {
			t.Skip("CHECKIN_TEST_POSTGRES_URL not set")
		}
		verifyStoreReadQueries(t, openPostgresFixture(t, dsn))
	})
}

func verifyStoreReadQueries(t *testing.T, s *Store) {
	t.Helper()
	ctx := context.Background()

	// Both backends are opened read-only.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO cars (id, name, spec, odometer_km, odometer_updated_at) VALUES (99, 'x', 'x', 1, '2026-01-01')`); err == nil {
		t.Fatal("write succeeded on a read-only store")
	}

	t.Run("Car", func(t *testing.T) {
		car, err := s.Car(ctx)
		if err != nil {
			t.Fatalf("Car: %v", err)
		}
		if car.Name != "Lada Vesta" || car.Spec != "1.6 MT" || car.OdometerKm != 15200 {
			t.Fatalf("unexpected car: %+v", car)
		}
		if car.OdometerUpdatedAt == nil || *car.OdometerUpdatedAt != "2026-03-10" {
			t.Fatalf("unexpected odometer updated at: %v", car.OdometerUpdatedAt)
		}
		if car.FuelStats.AvgLitersPer100Km == nil || *car.FuelStats.AvgLitersPer100Km != 7.5 {
			t.Fatalf("unexpected average consumption: %v", car.FuelStats.AvgLitersPer100Km)
		}
		if car.FuelStats.LastPricePerLiterKopecks == nil || car.FuelStats.LastPricePerLiterKopecks.Int64() != 13000 {
			t.Fatalf("unexpected last price per liter: %v", car.FuelStats.LastPricePerLiterKopecks)
		}
	})

	t.Run("Issues", func(t *testing.T) {
		open, err := s.Issues(ctx, string(domain.IssueOpen))
		if err != nil {
			t.Fatalf("Issues open: %v", err)
		}
		if len(open) != 1 {
			t.Fatalf("open issues len = %d, want 1", len(open))
		}
		issue := open[0]
		if issue.ID != 1 || issue.Title != "Стук в подвеске" || issue.Description != "Спереди справа" ||
			issue.Severity != domain.SeverityHigh || issue.Status != domain.IssueOpen ||
			issue.ReportedDate != "2026-03-08" || issue.ReportedOdometerKm == nil || *issue.ReportedOdometerKm != 15000 ||
			issue.MaintenanceItemID != nil || issue.ResolvedAt != nil || issue.ResolvedLogID != nil {
			t.Fatalf("unexpected open issue: %+v", issue)
		}

		all, err := s.Issues(ctx, "all")
		if err != nil {
			t.Fatalf("Issues all: %v", err)
		}
		if len(all) != 2 || all[0].ID != 1 || all[1].ID != 2 {
			t.Fatalf("unexpected all issues: %+v", all)
		}
		resolved := all[1]
		if resolved.Status != domain.IssueResolved || resolved.Severity != domain.SeverityLow ||
			resolved.ResolvedAt == nil || *resolved.ResolvedAt != "2026-02-01" ||
			resolved.ResolvedLogID == nil || *resolved.ResolvedLogID != 1 {
			t.Fatalf("unexpected resolved issue: %+v", resolved)
		}

		if _, err := s.Issues(ctx, "bogus"); err == nil {
			t.Fatal("expected validation error for invalid issue status")
		}
	})

	t.Run("Maintenance", func(t *testing.T) {
		car, items, err := s.Maintenance(ctx, "2026-03-10")
		if err != nil {
			t.Fatalf("Maintenance: %v", err)
		}
		if car.OdometerKm != 15200 {
			t.Fatalf("maintenance car odometer = %d, want 15200", car.OdometerKm)
		}
		if len(items) != 3 {
			t.Fatalf("maintenance items len = %d, want 3", len(items))
		}
		gotOrder := []int64{items[0].ID, items[1].ID, items[2].ID}
		if !reflect.DeepEqual(gotOrder, []int64{3, 2, 1}) {
			t.Fatalf("maintenance order = %v, want [3 2 1]", gotOrder)
		}
		if items[0].Status != domain.MaintenanceOverdue || items[0].DaysRemaining == nil || *items[0].DaysRemaining != -9 {
			t.Fatalf("unexpected overdue item: %+v", items[0])
		}
		if items[1].Status != domain.MaintenanceDueSoon || items[1].DaysRemaining == nil || *items[1].DaysRemaining != 5 ||
			items[1].KmRemaining == nil || *items[1].KmRemaining != 50 {
			t.Fatalf("unexpected due_soon item: %+v", items[1])
		}
		if items[2].Status != domain.MaintenanceOK || items[2].DaysRemaining == nil || *items[2].DaysRemaining != 175 ||
			items[2].KmRemaining == nil || *items[2].KmRemaining != 4800 {
			t.Fatalf("unexpected ok item: %+v", items[2])
		}
		if items[0].Kind != domain.MaintenanceDocument || items[0].IntervalMonths == nil || *items[0].IntervalMonths != 12 || items[0].DueOdometerKm != nil {
			t.Fatalf("unexpected document item: %+v", items[0])
		}
		if items[1].Kind != domain.MaintenanceService || items[1].IntervalMonths != nil || items[1].IntervalKm != nil || items[1].LastDoneDate != nil {
			t.Fatalf("unexpected service item nullable fields: %+v", items[1])
		}
		if items[2].IntervalMonths == nil || *items[2].IntervalMonths != 12 || items[2].IntervalKm == nil || *items[2].IntervalKm != 10000 || items[2].LastDoneDate == nil || *items[2].LastDoneDate != "2025-09-01" {
			t.Fatalf("unexpected first service item fields: %+v", items[2])
		}
	})

	t.Run("Search expenses", func(t *testing.T) {
		res, err := s.Search(ctx, domain.SearchFilter{Query: "азс"})
		if err != nil {
			t.Fatalf("Search азс: %v", err)
		}
		if len(res.Expenses) != 2 || len(res.ServiceLogs) != 0 {
			t.Fatalf("Search азс counts = %d expenses, %d logs", len(res.Expenses), len(res.ServiceLogs))
		}
		if res.TotalExpenseKopecks.Cmp(big.NewInt(910000)) != 0 {
			t.Fatalf("Search азс total = %s, want 910000", res.TotalExpenseKopecks)
		}
		first := res.Expenses[0]
		if first.ID != 2 || first.Date != "2026-03-05" || first.Category != domain.Fuel || first.Amount != 390000 ||
			first.LitersML == nil || *first.LitersML != 30000 || first.OdometerKm == nil || *first.OdometerKm != 15200 ||
			first.Comment != "АЗС Газпром" || first.Source != domain.Manual || first.AttachmentCount != 1 {
			t.Fatalf("unexpected first expense: %+v", first)
		}
		second := res.Expenses[1]
		if second.ID != 1 || second.AttachmentCount != 0 || second.CreatedAt != "2026-03-01T09:00:00" || second.UpdatedAt != "2026-03-01T09:00:00" {
			t.Fatalf("unexpected second expense: %+v", second)
		}

		res, err = s.Search(ctx, domain.SearchFilter{Query: "замена масла"})
		if err != nil {
			t.Fatalf("Search замена масла: %v", err)
		}
		if len(res.Expenses) != 1 || res.Expenses[0].ID != 3 || len(res.ServiceLogs) != 0 {
			t.Fatalf("unexpected Search замена масла result: %+v", res)
		}
		if res.Expenses[0].LitersML != nil || res.Expenses[0].OdometerKm == nil || *res.Expenses[0].OdometerKm != 14000 {
			t.Fatalf("unexpected nullable expense fields: %+v", res.Expenses[0])
		}

		fuel := domain.Fuel
		res, err = s.Search(ctx, domain.SearchFilter{
			Category: &fuel,
			From:     "2026-03-01",
			To:       "2026-03-31",
		})
		if err != nil {
			t.Fatalf("Search fuel range: %v", err)
		}
		if len(res.Expenses) != 2 || res.Expenses[0].ID != 2 || res.Expenses[1].ID != 1 || len(res.ServiceLogs) != 0 {
			t.Fatalf("unexpected Search fuel range result: %+v", res)
		}

		res, err = s.Search(ctx, domain.SearchFilter{Scope: domain.SearchExpenses, Limit: 1})
		if err != nil {
			t.Fatalf("Search limit: %v", err)
		}
		if len(res.Expenses) != 1 || res.Expenses[0].ID != 4 {
			t.Fatalf("unexpected Search limit result: %+v", res.Expenses)
		}
	})

	t.Run("Search service logs", func(t *testing.T) {
		res, err := s.Search(ctx, domain.SearchFilter{Query: "колод"})
		if err != nil {
			t.Fatalf("Search колод: %v", err)
		}
		if len(res.Expenses) != 0 || len(res.ServiceLogs) != 1 {
			t.Fatalf("Search колод counts = %d expenses, %d logs", len(res.Expenses), len(res.ServiceLogs))
		}
		log := res.ServiceLogs[0]
		if log.ID != 1 || log.Kind != domain.LogRepair || log.Title != "Замена колодок" || log.DoneDate != "2026-02-01" ||
			log.OdometerKm == nil || *log.OdometerKm != 13200 || log.Amount == nil || *log.Amount != 650000 ||
			log.Comment != "Передние колодки" || log.MaintenanceItemID != nil ||
			log.IssueID == nil || *log.IssueID != 2 || log.ExpenseID == nil || *log.ExpenseID != 3 ||
			log.AttachmentCount != 1 {
			t.Fatalf("unexpected service log: %+v", log)
		}

		res, err = s.Search(ctx, domain.SearchFilter{
			Scope: domain.SearchServiceLogs,
			From:  "2026-03-01",
			To:    "2026-03-31",
		})
		if err != nil {
			t.Fatalf("Search service range: %v", err)
		}
		if len(res.Expenses) != 0 || len(res.ServiceLogs) != 1 {
			t.Fatalf("unexpected Search service range result: %+v", res)
		}
		log = res.ServiceLogs[0]
		if log.ID != 2 || log.Kind != domain.LogService || log.Title != "Плановое ТО" ||
			log.OdometerKm == nil || *log.OdometerKm != 15000 || log.Amount != nil ||
			log.MaintenanceItemID == nil || *log.MaintenanceItemID != 1 ||
			log.IssueID == nil || *log.IssueID != 1 || log.ExpenseID != nil || log.AttachmentCount != 0 {
			t.Fatalf("unexpected second service log: %+v", log)
		}
	})

	t.Run("Summary", func(t *testing.T) {
		summary, err := s.Summary(ctx, "2026-03")
		if err != nil {
			t.Fatalf("Summary 2026-03: %v", err)
		}
		if summary.Month != "2026-03" || summary.TotalKopecks.Cmp(big.NewInt(1210000)) != 0 ||
			summary.EntryCount != 3 || summary.FuelCount != 2 || summary.TotalLiters != 70 {
			t.Fatalf("unexpected March summary: %+v", summary)
		}
		if !reflect.DeepEqual(summary.AvailableMonths, []string{"2026-03", "2026-02"}) {
			t.Fatalf("available months = %v, want [2026-03 2026-02]", summary.AvailableMonths)
		}
		if len(summary.ByCategory) != 2 {
			t.Fatalf("by category len = %d, want 2", len(summary.ByCategory))
		}
		fuel := summary.ByCategory[0]
		if fuel.Category != domain.Fuel || fuel.TotalKopecks.Cmp(big.NewInt(910000)) != 0 || fuel.Count != 2 || fuel.SharePercent != 75 {
			t.Fatalf("unexpected fuel bucket: %+v", fuel)
		}
		wash := summary.ByCategory[1]
		if wash.Category != domain.Wash || wash.TotalKopecks.Cmp(big.NewInt(300000)) != 0 || wash.Count != 1 || wash.SharePercent != 25 {
			t.Fatalf("unexpected wash bucket: %+v", wash)
		}

		february, err := s.Summary(ctx, "2026-02")
		if err != nil {
			t.Fatalf("Summary 2026-02: %v", err)
		}
		if february.TotalKopecks.Cmp(big.NewInt(1200000)) != 0 || february.EntryCount != 1 || february.FuelCount != 0 || february.TotalLiters != 0 {
			t.Fatalf("unexpected February summary: %+v", february)
		}
		if len(february.ByCategory) != 1 || february.ByCategory[0].Category != domain.Service ||
			february.ByCategory[0].SharePercent != 100 || len(february.AvailableMonths) != 2 {
			t.Fatalf("unexpected February buckets: %+v", february)
		}
	})
}

func TestOpenPostgresRejectsUninitializedSchema(t *testing.T) {
	dsn := os.Getenv("CHECKIN_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("CHECKIN_TEST_POSTGRES_URL not set")
	}
	ctx := context.Background()
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open postgres admin: %v", err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("checkin_mcp_empty_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer admin.ExecContext(context.Background(), `DROP SCHEMA "`+schema+`" CASCADE`)
	storeDSN, err := appendPostgresOption(dsn, "search_path="+schema)
	if err != nil {
		t.Fatalf("build dsn: %v", err)
	}
	if store, err := OpenReadOnlyPostgres(ctx, storeDSN); err == nil {
		_ = store.DB.Close()
		t.Fatal("OpenReadOnlyPostgres accepted an uninitialized schema")
	} else if !strings.Contains(err.Error(), "garage database") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestOpenPostgresEnforcesReadOnlyAgainstDSNOverrides(t *testing.T) {
	baseDSN := os.Getenv("CHECKIN_TEST_POSTGRES_URL")
	if baseDSN == "" {
		t.Skip("CHECKIN_TEST_POSTGRES_URL not set")
	}
	ctx := context.Background()
	s := openPostgresFixture(t, baseDSN)
	defer s.DB.Close()

	// Verify stripping helper directly.
	if got := stripReadOnlyOption("-c search_path=foo -c default_transaction_read_only=off -cdefault_transaction_read_only=off"); got != "-c search_path=foo" {
		t.Fatalf("stripReadOnlyOption = %q", got)
	}

	// Build a DSN against the same schema that explicitly attempts to disable read-only
	// both via direct startup param and via options.
	var schema string
	if err := s.DB.QueryRowContext(ctx, "SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(baseDSN)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	q.Set("default_transaction_read_only", "off")
	q.Set("options", "-c default_transaction_read_only=off")
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")

	roStore, err := OpenReadOnlyPostgres(ctx, u.String())
	if err != nil {
		t.Fatalf("OpenReadOnlyPostgres with override DSN: %v", err)
	}
	defer roStore.DB.Close()
	if _, err := roStore.DB.ExecContext(ctx, "DELETE FROM expenses"); err == nil {
		t.Fatal("OpenReadOnlyPostgres allowed write when DSN attempted to disable read-only")
	}
}

func appendPostgresOption(dsn, option string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	q := u.Query()
	flag := "-c" + option
	if existing := strings.TrimSpace(q.Get("options")); existing != "" {
		q.Set("options", existing+" "+flag)
	} else {
		q.Set("options", flag)
	}
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	return u.String(), nil
}

func TestStoreMultiCarIsolation(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		path := createSQLiteFixture(t, fixtureSeed, multiCarSeed)
		verifyCarIsolation(t, func(carID int64) *Store {
			s, err := OpenReadOnlyForCar(context.Background(), path, carID)
			if err != nil {
				t.Fatalf("OpenReadOnlyForCar(%d): %v", carID, err)
			}
			t.Cleanup(func() { _ = s.DB.Close() })
			return s
		})
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("CHECKIN_TEST_POSTGRES_URL")
		if dsn == "" {
			t.Skip("CHECKIN_TEST_POSTGRES_URL not set")
		}
		verifyCarIsolation(t, func(carID int64) *Store {
			return openPostgresFixtureForCar(t, dsn, carID, multiCarSeed)
		})
	})
}

func verifyCarIsolation(t *testing.T, open func(carID int64) *Store) {
	t.Helper()
	ctx := context.Background()

	car1 := open(1)
	car, err := car1.Car(ctx)
	if err != nil {
		t.Fatalf("car1 Car: %v", err)
	}
	if car.Name != "Lada Vesta" || car.OdometerKm != 15200 {
		t.Fatalf("car1 Car leaked car2 data: %+v", car)
	}
	if car.FuelStats.AvgLitersPer100Km == nil || *car.FuelStats.AvgLitersPer100Km != 7.5 {
		t.Fatalf("car1 fuel consumption leaked car2 data: %v", car.FuelStats.AvgLitersPer100Km)
	}
	if car.FuelStats.LastPricePerLiterKopecks == nil || car.FuelStats.LastPricePerLiterKopecks.Int64() != 13000 {
		t.Fatalf("car1 fuel price leaked car2 data: %v", car.FuelStats.LastPricePerLiterKopecks)
	}

	summary, err := car1.Summary(ctx, "2026-03")
	if err != nil {
		t.Fatalf("car1 Summary: %v", err)
	}
	if summary.TotalKopecks.Cmp(big.NewInt(1210000)) != 0 || summary.EntryCount != 3 || summary.FuelCount != 2 {
		t.Fatalf("car1 March summary leaked car2 data: %+v", summary)
	}
	if !reflect.DeepEqual(summary.AvailableMonths, []string{"2026-03", "2026-02"}) {
		t.Fatalf("car1 available months leaked car2 data: %v", summary.AvailableMonths)
	}

	_, items, err := car1.Maintenance(ctx, "2026-03-10")
	if err != nil {
		t.Fatalf("car1 Maintenance: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("car1 maintenance items len = %d, want 3", len(items))
	}
	for _, item := range items {
		if item.ID >= 100 {
			t.Fatalf("car1 maintenance leaked car2 item: %+v", item)
		}
	}

	issues, err := car1.Issues(ctx, "all")
	if err != nil {
		t.Fatalf("car1 Issues: %v", err)
	}
	if len(issues) != 2 || issues[0].ID != 1 || issues[1].ID != 2 {
		t.Fatalf("car1 issues leaked car2 data: %+v", issues)
	}

	allExpenses, err := car1.Search(ctx, domain.SearchFilter{})
	if err != nil {
		t.Fatalf("car1 Search: %v", err)
	}
	if len(allExpenses.Expenses) != 4 || len(allExpenses.ServiceLogs) != 2 {
		t.Fatalf("car1 search counts = %d expenses, %d logs; want 4, 2", len(allExpenses.Expenses), len(allExpenses.ServiceLogs))
	}
	if allExpenses.TotalExpenseKopecks.Cmp(big.NewInt(2410000)) != 0 {
		t.Fatalf("car1 search total = %s, want 2410000", allExpenses.TotalExpenseKopecks)
	}
	car2Hits, err := car1.Search(ctx, domain.SearchFilter{Query: "Car2"})
	if err != nil {
		t.Fatalf("car1 Search Car2: %v", err)
	}
	if len(car2Hits.Expenses) != 0 || len(car2Hits.ServiceLogs) != 0 {
		t.Fatalf("car1 search leaked car2 records: %+v", car2Hits)
	}

	car2 := open(2)
	car, err = car2.Car(ctx)
	if err != nil {
		t.Fatalf("car2 Car: %v", err)
	}
	if car.Name != "Toyota Camry" || car.OdometerKm != 5000 {
		t.Fatalf("unexpected car2: %+v", car)
	}

	summary, err = car2.Summary(ctx, "2026-03")
	if err != nil {
		t.Fatalf("car2 Summary: %v", err)
	}
	if summary.TotalKopecks.Cmp(big.NewInt(1249900)) != 0 || summary.EntryCount != 2 || summary.FuelCount != 1 || summary.TotalLiters != 45 {
		t.Fatalf("unexpected car2 summary: %+v", summary)
	}
	if !reflect.DeepEqual(summary.AvailableMonths, []string{"2026-03"}) {
		t.Fatalf("car2 available months = %v, want [2026-03]", summary.AvailableMonths)
	}

	_, items, err = car2.Maintenance(ctx, "2026-03-10")
	if err != nil {
		t.Fatalf("car2 Maintenance: %v", err)
	}
	if len(items) != 1 || items[0].ID != 101 || items[0].Title != "Car2 filter" {
		t.Fatalf("unexpected car2 maintenance: %+v", items)
	}

	issues, err = car2.Issues(ctx, "all")
	if err != nil {
		t.Fatalf("car2 Issues: %v", err)
	}
	if len(issues) != 1 || issues[0].ID != 101 || issues[0].Title != "Car2 brake noise" {
		t.Fatalf("unexpected car2 issues: %+v", issues)
	}

	car2Results, err := car2.Search(ctx, domain.SearchFilter{})
	if err != nil {
		t.Fatalf("car2 Search: %v", err)
	}
	if len(car2Results.Expenses) != 2 || len(car2Results.ServiceLogs) != 1 {
		t.Fatalf("car2 search counts = %d expenses, %d logs; want 2, 1", len(car2Results.Expenses), len(car2Results.ServiceLogs))
	}
	for _, e := range car2Results.Expenses {
		if e.ID < 100 {
			t.Fatalf("car2 search leaked car1 expense: %+v", e)
		}
	}
	for _, l := range car2Results.ServiceLogs {
		if l.ID < 100 {
			t.Fatalf("car2 search leaked car1 service log: %+v", l)
		}
	}
	car1Hits, err := car2.Search(ctx, domain.SearchFilter{Query: "АЗС"})
	if err != nil {
		t.Fatalf("car2 Search АЗС: %v", err)
	}
	if len(car1Hits.Expenses) != 0 || len(car1Hits.ServiceLogs) != 0 {
		t.Fatalf("car2 search leaked car1 records: %+v", car1Hits)
	}
}

func TestStoreRejectsInvalidCarID(t *testing.T) {
	ctx := context.Background()
	path := createSQLiteFixture(t, fixtureSeed)

	for _, carID := range []int64{0, -1} {
		if s, err := OpenReadOnlyForCar(ctx, path, carID); err == nil {
			_ = s.DB.Close()
			t.Fatalf("OpenReadOnlyForCar accepted car id %d", carID)
		}
		if s, err := OpenReadOnlyPostgresForCar(ctx, "postgres://user:pass@127.0.0.1:1/db", carID); err == nil {
			_ = s.DB.Close()
			t.Fatalf("OpenReadOnlyPostgresForCar accepted car id %d", carID)
		}
	}

	if s, err := OpenReadOnlyForCar(ctx, path, 99); err == nil {
		_ = s.DB.Close()
		t.Fatal("OpenReadOnlyForCar accepted nonexistent car 99")
	} else if !strings.Contains(err.Error(), "car 99") {
		t.Fatalf("unexpected error for nonexistent car: %v", err)
	}

	dsn := os.Getenv("CHECKIN_TEST_POSTGRES_URL")
	if dsn == "" {
		return
	}
	schema, _ := pgFixtureSchema(t, dsn, func(ctx context.Context, setupDSN string) {
		seedPostgresFixture(t, setupDSN, fixtureSeed)
	})
	if err := openPostgresFixtureForRejectedCar(t, dsn, schema); !strings.Contains(err.Error(), "car 99") {
		t.Fatalf("unexpected error for nonexistent postgres car: %v", err)
	}
}
