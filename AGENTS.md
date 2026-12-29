# Repository Guide

## Branches and releases

- Flow: `feature/* -> dev -> main`. Open pull requests against `main` from a feature branch unless the repository introduces a `dev` branch; land `dev -> main` through a pull request.
- Never commit directly to `main`. Rebase onto the base branch before opening or merging a pull request.

## Layout

- `cmd/checkin-mcp/`: CLI entrypoint, environment parsing (`DATA_DIR`, `DATABASE_URL`, `CHECKIN_CAR_ID`).
- `internal/store/`: read-only SQLite and PostgreSQL 17 queries.
- `internal/domain/`: pure domain types and calculations (no database, HTTP, or adapter imports).
- `internal/garagemcp/`: MCP stdio server and tool definitions.

## Invariants

- **Read-only:** SQLite must stay `mode=ro`; PostgreSQL must enforce `default_transaction_read_only=on` and verify it on every connection. Never add write queries.
- **Single-car scoping:** every query must filter by `car_id` (via `s.carID()` / explicit `carID` argument). Opening a store must reject non-positive or nonexistent car IDs.
- Keep SQL portable across SQLite and PostgreSQL 17.
- Never commit credentials, personal paths, hosts, or vehicle identifiers.

## Local checks

```sh
go vet ./...
go test -race ./...
CGO_ENABLED=0 go build -o /tmp/checkin-mcp-test ./cmd/checkin-mcp && rm -f /tmp/checkin-mcp-test
```

PostgreSQL tests run when `CHECKIN_TEST_POSTGRES_URL` is set. Update `README.md` when changing environment variables or tool behavior.
