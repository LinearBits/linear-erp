# Development

Set up a checkout, run the checks, test against PostgreSQL and link the ERP into a backend. For the design behind these steps, read [Architecture](ARCHITECTURE.md). For settings, read [Configuration](CONFIGURATION.md).

- [Prerequisites](#prerequisites)
- [Set up the workspace](#set-up-the-workspace)
- [Run the suite](#run-the-suite)
- [Everyday checks](#everyday-checks)
- [Go commands](#go-commands)
- [The native Zen library](#the-native-zen-library)
- [Web tests](#web-tests)
- [Local PostgreSQL tests](#local-postgresql-tests)
- [Generated files](#generated-files)
- [Add a frontend module](#add-a-frontend-module)
- [Add a backend module](#add-a-backend-module)
- [Extend another module's records](#extend-another-modules-records)
- [Backend workspace dependencies](#backend-workspace-dependencies)
- [Inject the ERP into a standalone backend](#inject-the-erp-into-a-standalone-backend)
- [Frontend suite selection](#frontend-suite-selection)
- [Troubleshooting](#troubleshooting)

## Prerequisites

| Tool | Version | Needed for |
| --- | --- | --- |
| Go | 1.26.11 | Backend checks and builds |
| Node.js | 24.19.0 | Web checks, generators and the host's web app |
| Python | 3.11 or later | Preparing the native Zen library, and the ML architecture check |
| Python | 3.12.16 with [uv](https://docs.astral.sh/uv/) | The ML service only |
| `make` and a C compiler | any recent | Make targets, and linking the native Zen library into Go |
| PostgreSQL | 18 | Integration tests and running the suite |

The first native build downloads compiler tools, so it needs a network connection. macOS and Linux on amd64 and arm64 are supported.

## Set up the workspace

Keep these repositories side by side with these exact directory names. The Go module replacements and the web aliases use relative paths.

```text
workspace/
├── linear-bits/              the host platform
├── linear-erp/               this repository
├── linear-job/               the Jobs suite
└── linear-memory-language/   web tests only
```

```bash
git clone https://github.com/LinearBits/linear-bits.git
git clone https://github.com/LinearBits/linear-erp.git
git clone https://github.com/LinearBits/linear-job.git
git clone https://github.com/LinearBits/linear-memory-language.git
make -C linear-bits install
cd linear-erp
make backend-native
```

`make -C linear-bits install` also fetches the course repositories that the host's web app needs, then installs its npm packages.

What you need depends on what you change:

| You want to | Clone |
| --- | --- |
| Run the backend, web architecture and ML architecture checks | `linear-bits`, `linear-erp` |
| Run `make generated`, `make menu` or `make check` | The two above plus `linear-job`, with the host's npm packages installed |
| Run the web tests and type checks | All four, with the host's npm packages installed |

The host's Makefile stops when it finds the ERP without Jobs, so any `make -C ../linear-bits` command needs `linear-job` too.

## Run the suite

The host runs the ERP. The quickest way is the host's community stack. It builds the API with the ERP linked, starts its own PostgreSQL 18 container, and migrates and seeds the database. It needs Docker with Compose v2, OpenSSL, `curl` and `lsof` in addition to the tools above.

```bash
make -C ../linear-bits community-dev
```

1. Open `http://127.0.0.1:4431` and sign in as `community-admin@localhost.example`. The generated password is in `../linear-bits/.local/community/admin-password`.
2. When the sibling `../linear-private` repository is checked out, `make -C ../linear-bits community-dev`, `make -C ../linear-bits start`, and `make -C ../linear-bits seed-owner-erp` automatically ingest the default `LINEARBITS` owner workspace (**Noor Shop**, **Totsy Joy**, and **LinearBits Platform**) with full products, inventory, POS, HR, CRM, and finance data for the platform owner and delegated `erp-platform` admins. Open `http://127.0.0.1:4431/erp` to work directly in those default owner companies (or create a fresh workspace from `/erp/workspaces` in open-source checkouts).
3. A newly created company opens on **Settings → Getting started**, which lists the first steps.

Press Ctrl+C to stop. The database is kept for the next run.

To use your own database instead, follow the host's [development guide](https://github.com/LinearBits/linear-bits/blob/main/docs/DEVELOPMENT.md) to fill in `backend/.env`, add the [required settings](CONFIGURATION.md#required-settings), then run:

```bash
make -C ../linear-bits db-migrate
make -C ../linear-bits start
```

That serves the web app on `http://localhost:4321` and the API on port `8070`.

The public pages and developer tools at `/erp` work without a workspace. Business screens need a signed-in account with a company workspace. If they say the ERP is not available, look for lines that begin with `erp` in the API's startup log.

## Everyday checks

Run these from the repository root. `make help` lists the targets.

| Command | What it checks |
| --- | --- |
| `make backend-vet` | `go vet` on every Go package |
| `make backend-test` | Short Go tests, no database |
| `make backend-arch` | Backend layers, module and suite boundaries, table ownership, SQL baselines |
| `make web-arch` | Web layers, module isolation, cycles, host imports, file sizes |
| `make ml-arch` | ML layers, task isolation, cycles, file sizes |
| `make arch` | The three architecture checks |
| `make generated` | Generated files match their sources |
| `make backend-test-database` | The tests that need PostgreSQL, on the database `make backend-database` migrated |
| `make check` | Vet, all architecture checks, short Go tests and generated files |

`make check` is the one to run before a pull request. The Go targets prepare the native library first.

CI also runs the [database tests](#local-postgresql-tests), `golangci-lint` on new issues, the web tests, `ruff` and the ML tests. The commands are in [`check.yml`](../.github/workflows/check.yml).

## Go commands

Prepare the native library before you call Go directly, and set `GOWORK=off` so an unrelated workspace file does not change which modules are used.

```bash
make backend-native
GOWORK=off go -C backend build ./...
GOWORK=off go -C backend test -short ./...
GOWORK=off go -C backend test -short ./erp/...
GOWORK=off go -C backend test ./internal/quality -run 'TestTableOwnership|TestSuiteTables'
```

`make backend-test` prepares the native dependency, then runs the short tests for the whole module.

## The native Zen library

Business rules run on the [Zen engine](https://github.com/gorules/zen), a Rust library linked into Go. `make backend-native` prepares it and needs Python 3.11 or later and Go. It:

1. verifies the pinned Zen module and native archive checksums;
2. caches pinned LLVM tools under the ignored `backend/bin/` directory;
3. prepares the archive for the selected platform: Darwin or Linux, amd64 or arm64;
4. writes the result to `backend/bin/zen-go`, which `go.mod` uses in place of the published module.

It does not change the Go module cache or disable Go's security checks.

Run it again after you clean `backend/bin/` or change `GOOS` or `GOARCH`. Later runs verify and reuse the prepared files without downloading again. Never commit `backend/bin/`.

## Web tests

The React code is type checked and tested by the host. From this repository:

```bash
npm --prefix ../linear-bits/web run typecheck
npm --prefix ../linear-bits/web run test:erp
```

To run part of the suite, pass a filter:

```bash
npm --prefix ../linear-bits/web run test:erp -- giftcards
```

The architecture check needs no installed packages:

```bash
node scripts/check-arch.mjs
```

## Local PostgreSQL tests

These tests are behind the `integration` build tag. They create roles and databases, change tenant data and exercise write endpoints.

> [!WARNING]
> Use disposable databases for write tests. Use a matching running QA profile for sign-in and browser checks that need its saved records.

Before you start:

- The test account needs permission to create roles and databases.
- The database name must contain the word `test` or `integration`, such as `erp_integration_test`. Names that also contain `dev`, `staging` or `production` are refused.
- Configure the host's [local backend](https://github.com/LinearBits/linear-bits/blob/main/docs/TESTING.md).

All ERP tables live inside the unified `erp` business schema configured by the co-located migrations in `backend/db/migrations/erp/` (registered into the shared migration engine alongside the host's core migrations).

Run `make backend-lint` to run the repository's `golangci-lint` configuration. Standalone ERP execution uses `backend/cmd/migrate` and `backend/cmd/server` (`backend/erp/standalone_ports.go`).

Outside CI, the ERP integration runner and `make backend-test-database` use the shared PostgreSQL 18 fixture automatically when neither database URL is set. From the ERP checkout, run a focused suite directly or wrap another test command.

```bash
node scripts/integration-tests.mjs ./internal/modules/giftcards/repository
./scripts/with-test-db.py -- go -C backend test -tags=integration ./internal/modules/giftcards/repository
```

The runner starts or reuses the cluster in `../linear-bits/.local/agent-test-db`, checks the two database identities, applies pending migrations to the integration database and holds a lock until the command exits. The OpenAPI suite owns its separate database. Subsequent commands reuse the cluster, its credentials and both databases, including after a PostgreSQL restart. The runner also exports `DATABASE_URL` and `TEST_DATABASE_URL` for commands that use them. Omit the runner for tests that need no database.

To use a test pair you already maintain, set both `INTEGRATION_DATABASE_URL` and `OPENAPI_CONTRACT_DATABASE_URL` to separate disposable databases on a numeric loopback address before invoking the runner. Use the same lock directory when sharing that pair. For parallel agents needing independent state, set `LINEAR_TEST_DB_STATE` to a different private local directory and leave the URLs unset. Use the existing isolated CI lane for tests that require a pristine cluster, change server-wide roles or stop PostgreSQL. When the managed fixture is idle, you can stop it with `pg_ctl -D ../linear-bits/.local/agent-test-db/postgres-data -m fast -w stop`.

For manual setup, create two disposable databases, then run from the repository root:

```bash
createdb erp_integration_test
createdb erp_openapi_integration_test
export INTEGRATION_DATABASE_URL='postgres://localhost/erp_integration_test?sslmode=disable'
export OPENAPI_CONTRACT_DATABASE_URL='postgres://localhost/erp_openapi_integration_test?sslmode=disable'
make backend-database
make backend-test-database
```

`make backend-database` applies the co-located ERP migrations from `backend/db/migrations/erp/` together with the host's core migrations from `../linear-bits/backend/db/migrations` and refuses any database that does not look disposable. Run it even when you create the database from a PostgreSQL template, so the database gets its own search path. The API contract suite migrates its own database.

`make backend-test-database` runs [`scripts/integration-tests.mjs`](../scripts/integration-tests.mjs), which tests only the packages that have database tests, one at a time. To run less, name packages or a shard:

```bash
node scripts/integration-tests.mjs ./internal/modules/finance/...
node scripts/integration-tests.mjs --shard=1/3
```

A test that skips because it found no database fails the run. For a change that needs a new migration or host contract, push the linear-bits branch under the same name as the linear-erp branch. CI resolves that branch once per pull request, falling back to `main`. The Go checks, three database shards and three web shards use the same host commit.

### Other test databases

| Variable | Purpose |
| --- | --- |
| `INTEGRATION_RLS_DATABASE_URL` | Optional. A second connection as a role that row-level security applies to. |
| `OPENAPI_CONTRACT_DATABASE_URL` | The OpenAPI contract tests. Use another disposable database. |
| `OPENAPI_LIVE_BASE_URL` | Live API tests. Point it at a locally running, seeded backend. |
| `SEED_PRIVATE_DATA_DIR` | Development seed checks, for maintainers. Point it at a separate local directory that holds the development bundle. Never commit that directory or its contents. |

CI supplies `INTEGRATION_DATABASE_URL` and `OPENAPI_CONTRACT_DATABASE_URL` explicitly. With plain `go test`, a test whose variable is missing is skipped with a message that names the variable.

## Generated files

`make generated` fails when a generated file no longer matches its source. Run the generator that owns it:

| After you change | Run |
| --- | --- |
| A module's menu, pages, permissions or entity titles in `web/modules/*/*/module.ts` | `make menu` |
| Data in `addons/industry-packs` or `addons/locale-egypt` | `node scripts/generators/build-erp-packs.mjs` |
| A backend filter or sort allowlist | `GOWORK=off go -C backend run ./cmd/openapi metadata`, then `node scripts/generators/build-erp-fields.mjs` |
| The list of directories in `backend/internal/modules` | `GOWORK=off go -C backend run ./tools/gen-allimports` |

Commit the result with the change that caused it. [Architecture](ARCHITECTURE.md#generated-files) lists every generated path.

## Add a frontend module

1. Create `web/modules/<domain>/<id>/module.ts` with a default export from `defineModule`. The [ERP app guide](../web/apps/erp/README.md#adding-an-erp-domain) has a full example.
2. Set `suite` to one of the [eight suites](ARCHITECTURE.md#the-eight-suites). Set `backendModules` when the backend codes differ from the module's ID.
3. Run `make menu`. The module then appears in the sidebar and the app launcher.
4. Run `make web-arch` and `npm --prefix ../linear-bits/web run test:erp -- <id>`.

## Add a backend module

1. Create `backend/internal/modules/<name>/` and publish a manifest with `pluginkit.New("<name>")`. The [`pos`](../backend/internal/modules/pos/plugin.go) module is the reference.
2. Add the module to its suite in [`catalog.go`](../backend/internal/suites/catalog.go) and to that suite's package in `backend/internal/suites/<suite>`.
3. Run `GOWORK=off go -C backend run ./tools/gen-allimports`.
4. Add its tables as a migration in `backend/db/migrations/erp/` (following the host's [database rules](https://github.com/LinearBits/linear-bits/blob/main/docs/DATABASE.md)). Name suite tables without a schema.
5. Declare what the tables keep about customers and employees with `PersonalData(...)`. See [Privacy requests](ARCHITECTURE.md#privacy-requests).
6. Run `make backend-arch`. It fails when a table has no owner, a module imports another module, or a suite depends on another business suite.

## Extend another module's records

[`loyalty`](../backend/internal/modules/loyalty/customer_hooks.go) extends the customer record and is the reference. [Record extensions](ARCHITECTURE.md#record-extensions) says what each point may do.

1. To check or follow a write, declare it in the manifest: `.Extends("customer", extensions.Before, extensions.After)`. Use the entity's lower-case name.
2. Return one hook for each declared point from `RecordHooks()` on the module. The server does not start when the two differ.
3. In a `before` hook, return an `apperr` client error whose message tells the person what to do. In an `after` hook, make the work safe to repeat, and subscribe to the record's event when it must not be lost.
4. Keep the new behaviour off until a setting asks for it. Turning a module on must not change how another module's records save.
5. To show something on the record's page, add `recordExtensions` to the web manifest. The [ERP app guide](../web/apps/erp/README.md#extending-another-modules-records) has the slots and an example.
6. Run `make backend-arch` and `make web-arch`, and test the hook through the HTTP API with a second tenant that has the module off.

## Backend workspace dependencies

The platform backend stays at `../linear-bits/backend`. The replacement in this module's `go.mod` resolves the shared module there, so keep both repositories side by side.

The web architecture check, `node scripts/check-arch.mjs` or `make web-arch`, is `runSuiteArchGate` from `@linearbits/arch-tools` (`./suite-gate`). It is loaded through that package's export map in `../linear-bits/packages/arch-tools`. The package supplies the import graph, the zero-cycle check, the file-size ratchet and the frozen host-import ratchet. Only these parts live here:

- the ERP layer rules;
- the size ceilings in `scripts/fileSizeRatchet.mjs`;
- the list of older `@/` imports outside the host seams, in `scripts/hostImportBaseline.json`.

After you remove an old import, drop its entry:

```bash
node scripts/check-arch.mjs --prune-frozen-imports
```

The baseline never grows.

## Inject the ERP into a standalone backend

`linear-bits/backend` already declares everything below. Follow these steps only to link the ERP into another backend that implements the [runtime contract](ARCHITECTURE.md#runtime-contract-and-registration).

First run `make backend-native` in this checkout. Go does not inherit a dependency's `replace` directives, so the consuming backend must include both replacements itself.

1. For a backend beside `linear-erp`, add these lines to its `go.mod`. A backend one level deeper, such as `linear-bits/backend`, uses `../../linear-erp/` as the prefix instead.

   ```go
   replace github.com/LinearBits/linear-erp => ../linear-erp/backend
   replace github.com/gorules/zen-go => ../linear-erp/backend/bin/zen-go
   ```

2. Import `github.com/LinearBits/linear-erp/erp` for its side effect, in a file behind the `erp_embedded` build tag. The host's `backend/internal/app/subsystem_erp_embedded.go` is an example.

3. Build with the tag:

   ```bash
   go build -tags erp_embedded ./cmd/server
   ```

Without `-tags erp_embedded`, the host backend builds with no ERP code linked.

## Frontend suite selection

In `linear-bits/web`, `VITE_ERP_SUITES` chooses which suites the web build includes. Use `all` or a comma-separated subset:

```bash
VITE_ERP_SUITES=finance,commerce npm --prefix ../linear-bits/web run build
```

The kernel is always included. An unknown name stops the build. This setting changes the web bundle only. [Architecture](ARCHITECTURE.md#three-independent-switches) covers the backend and per-workspace switches.

## Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| `linear-erp web arch check needs linear-bits checked out beside linear-erp` | The host is missing or has another directory name | Clone it as `../linear-bits`. |
| `Only one of ../linear-erp and ../linear-job is checked out` | A host Makefile command found the ERP without Jobs | Clone `linear-job` beside the others. |
| `Zen native preparation failed: ...` | The download, checksum or platform check failed | Read the rest of the message. Check your connection, Python version and `GOOS`/`GOARCH`. |
| Go cannot find `./bin/zen-go` | The native library is not prepared, or `backend/bin/` was cleaned | Run `make backend-native`. |
| `make generated` cannot find Prettier or `vite-node` | The host's npm packages are not installed | Run `make -C ../linear-bits install`. |
| `make generated` reports a difference | A source changed without its generator | See [Generated files](#generated-files). |
| `set INTEGRATION_DATABASE_URL to a dedicated disposable database` | An integration test ran without a database | See [Local PostgreSQL tests](#local-postgresql-tests). |
| `the migration tree ... was not found` | The migration ran outside the expected directory layout | Set `MIGRATIONS_DIR` to the absolute path of `linear-bits/backend/db/migrations`. |
| A new module does not appear in the sidebar | The menu data was not regenerated, or its backend module is off for the workspace | Run `make menu`, then check Settings, then Apps. |
