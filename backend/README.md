# Linear ERP Backend (`linear-erp/backend/`)

Go module `github.com/LinearBits/linear-erp`, embedded into the `linear-bits` host server when built with `-tags erp_embedded`.

## Layout

| Path | Purpose |
| --- | --- |
| `erp/` | Domain packages (sales, accounting, inventory, hr, crm, pos, projects, etc.) and HTTP/service handlers |
| `internal/` | Shared ERP internals, runtime wiring, and architecture/SQL quality tests (`internal/quality/`) |
| `db/` | sqlc query definitions and generated Go query bindings (migrations live in `../linear-bits/backend/db/migrations/`) |
| `cmd/` | Standalone ERP CLI / utility entrypoints |
| `assets/` | Embedded static data generated from `../addons/` (`make generated`) |

## Boundaries

- Import only `github.com/LinearBits/linear-bits/shared/*` from the host — never the host's `internal/` packages.
- Keep `internal/quality/testdata/` shrink-only SQL boundary baselines lowering over time.

## Verification

```bash
make backend-native   # Prepare native assets once
make backend-vet      # go vet ./...
make backend-arch     # Architecture, hygiene, and suite boundary tests
make backend-test     # go test -short ./erp/...
```
