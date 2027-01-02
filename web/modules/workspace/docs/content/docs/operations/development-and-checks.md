---
sidebar_position: 6
---

# Everyday Checks, Zen Native & Postgres Tests

Run these targets from the `linear-erp` repository root to validate backend, frontend, generated artifacts, and ML boundaries.

## Everyday Verification Targets

| Command | Checks |
| --- | --- |
| `make backend-native` | Verifies checksums and builds the vendored Rust Zen library (`backend/bin/zen-go`). |
| `make backend-vet` | Runs `go vet ./...` across the ERP Go module. |
| `make backend-arch` | Enforces Go layer DAG, module isolation, suite table ownership, SQL baselines, silent writes, and personal data coverage. |
| `make backend-test` | Runs short unit tests (`go -C backend test -short ./...`). |
| `make web-arch` | Runs `scripts/check-arch.mjs` (shell layers, module isolation, zero cycles, 600-line ceiling, add-on hygiene). |
| `make ml-arch` | Verifies `linearml-erp` core/task isolation and size limits. |
| `make generated` | Verifies `build-erp-packs.mjs`, `build-erp-fields.mjs`, and `build-erp-menu.mjs` have zero drift. |
| `make check` | Runs vet, all three architecture suites, short Go tests, and generated checks in parallel. |

## Web Tests & Generators (via Host `linear-bits`)

```bash
make menu                                                      # Regenerate shell/menu/*.generated.ts
npm --prefix ../linear-bits/web run typecheck                  # Full TypeScript check
npm --prefix ../linear-bits/web run test:erp -- docs           # Focused Vitest run
```

## Database Integration Tests

```bash
node scripts/integration-tests.mjs ./internal/modules/finance/...
make backend-database && make backend-test-database
```

Integration suites automatically spin up or reuse the local PostgreSQL 18 fixture under `../linear-bits/.local/agent-test-db` and apply composed migrations (`backend/db/migrations/erp/` + host core migrations).
