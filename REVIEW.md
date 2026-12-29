# Review Checklist

- [ ] Store opens remain strictly read-only (SQLite `mode=ro`, PostgreSQL `default_transaction_read_only=on` verified per connection).
- [ ] All queries are scoped to the configured `car_id` (`Car`, `Summary`, `Maintenance`, `Issues`, `Search` expenses and service logs, including CTEs and both `UNION ALL` branches).
- [ ] Non-positive `CHECKIN_CAR_ID` values and nonexistent car IDs are rejected with a clear error.
- [ ] Multi-car isolation tests cover SQLite and, when `CHECKIN_TEST_POSTGRES_URL` is set, PostgreSQL.
- [ ] SQL remains compatible with SQLite and PostgreSQL 17.
- [ ] `README.md` documents env vars and points to Check-in's built-in `/api/v1/mcp`.
- [ ] `go vet ./...`, `go test -race ./...`, and `CGO_ENABLED=0 go build ./cmd/checkin-mcp` pass.
- [ ] No secrets, local paths, or unrelated changes.
