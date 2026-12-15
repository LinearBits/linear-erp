<img align="right" src=".github/icon.svg" width="84" height="84" alt="Connected business towers and a warehouse">

# LinearBits ERP (`linear-erp-oss`)

[Contributing](CONTRIBUTING.md) · [Support](SUPPORT.md) · [Code of conduct](CODE_OF_CONDUCT.md) · [Security](SECURITY.md)

## Licensing

The [Business Source License 1.1](LICENSE) (`BUSL-1.1`) covers the [designated application code](LICENSE-MAP.md#application-code). It permits copying, modification, redistribution and non-production use. The production grant covers personal, noncommercial study and closed, no-fee courses at nonprofit educational institutions for their students and teaching staff. For other production uses, including a competing hosted service, you need [separate permission](COMMERCIAL-LICENSE.md) unless you already hold the necessary rights.

Each covered version becomes available under [GNU AGPL version 3 only](LICENSE-AGPL) on December 15, 2030 or the fourth anniversary of its first public BSL distribution, whichever comes first. Until then the covered code is source available. [Canvas](LICENSE-CANVAS.md), separate packages, content, artwork, [marks](TRADEMARKS.md) and [third-party materials](ATTRIBUTIONS.md) have their own terms. [Earlier grants](LICENSE-MAP.md#earlier-grants) remain in effect.

See [NOTICE](NOTICE), the [contributor agreement](CLA.md) and the [source release checklist](RELEASE_CHECKLIST.md).

## Overview

This repository contains the modular Enterprise / ERP suite (`github.com/LinearBits/linear-erp`) integrated with the [`linear-bits`](https://github.com/LinearBits/linear-bits-oss) platform (`../linear-bits-oss`):

| Path | Contents |
| --- | --- |
| `backend/` | Standalone Go module (`github.com/LinearBits/linear-erp`) implementing `github.com/LinearBits/linear-bits/shared/erpcontract.Runtime` and self-registering via `erpcontract.RegisterProvider` in `init()`. |
| `packages/erp-shared/` | Generated ERP resource/action RBAC maps and shared schema contracts. |
| `addons/` | ERP data add-ons (`industry-packs`, `label-templates`, `locale-egypt`), declared with `@linearbits/sdk/addon` and mounted into the host build from their `src/`. |
| `scripts/generators/` | `build-erp-packs.mjs` embeds the add-ons' data in the Go build and seed; `build-erp-fields.mjs` splits list field metadata into `web/apps/erp/kit/fields/`. `make generated` checks both for drift. |
| `web/apps/erp/` | ERP shell, entity kit, routing, and platform adapter. |
| `web/modules/` | Modular ERP domain modules (`sales`, `customers`, `finance`, `people`, `operations`, `automation`, `overview`, `workspace`). |
| `ml/services/erp/` | ERP ML forecasting & analytics service (`AGPL-3.0-or-later`). |

## Release and deployment

The December 15, 2026 private prerelease predates the BSL terms. Check the license map at the exact revision you use. The web app and API ship with the LinearBits host. To identify the live ERP version, look up `linear-erp-oss` in `.github/workspace-revisions.json` at the deployed host commit. See the [host deployment guide](https://github.com/LinearBits/linear-bits-oss/blob/main/docs/DEPLOYMENT.md).

The [ERP ML service](ml/services/erp/README.md) and [Label Studio backend](ml/tooling/labeling/README.md) have [separate image builds](ml/README.md). Publishing the source tag does not deploy either service.

## Local verification

Use the directory names below so the local Go replacements and frontend aliases resolve. The backend and architecture checks need only the platform checkout and ERP.

```bash
git clone https://github.com/LinearBits/linear-bits-oss.git
git clone https://github.com/LinearBits/linear-erp-oss.git
cd linear-erp-oss
make backend-native
make check
GOWORK=off go -C backend build ./...
```

For the integrated web tests, also clone [Jobs](https://github.com/LinearBits/linear-job-oss) into `../linear-job-oss` and [Memory Language](https://github.com/LinearBits/linear-memory-language-oss) into `../linear-memory-language-oss`. From this repository run

```bash
make -C ../linear-bits-oss install
npm --prefix ../linear-bits-oss/web run typecheck
npm --prefix ../linear-bits-oss/web run test:erp
```

## Local PostgreSQL tests

Use a fresh, disposable loopback database for each layout. These tests create
roles and databases, change tenant data and exercise write endpoints. The
test account needs permission to create roles and databases. Keep development
and production credentials out of the test shell.

After configuring the host's [local backend](https://github.com/LinearBits/linear-bits-oss/blob/main/docs/TESTING.md), set
`INTEGRATION_DATABASE_URL` to the disposable database URL. Run the following
from the ERP root once with `ERP_SUITE_SCHEMAS` empty, then again with
`ERP_SUITE_SCHEMAS=none` and a second empty database. Run the migration even
when using a PostgreSQL template so the database gets its own search path.

```bash
export GOWORK=off
export DATABASE_URL="${INTEGRATION_DATABASE_URL:?set a disposable database URL}"
export OWNER_DATABASE_URL="$DATABASE_URL"
MIGRATE_REQUIRE_INTEGRATION_DATABASE=true \
  go -C ../linear-bits-oss/backend run github.com/LinearBits/linear-erp/cmd/migrate
POS_TEST_DATABASE_URL="$DATABASE_URL" \
LOYALTY_TEST_DATABASE_URL="$DATABASE_URL" \
PURCHASING_TEST_DATABASE_URL="$DATABASE_URL" \
  go -C backend test -tags integration -count=1 -p 1 ./...
```

Run the OpenAPI contract tests on another disposable database with
`OPENAPI_CONTRACT_DATABASE_URL`. Live tests need `OPENAPI_LIVE_BASE_URL` pointing
to a locally running, seeded backend. Maintainers can opt into development
seed checks by pointing `SEED_PRIVATE_DATA_DIR` to a separate local directory
containing the development bundle. Never commit that directory or its contents.

## Backend Workspace Dependencies

The current workspace keeps the platform backend at `../linear-bits-oss/backend`.
The Go module replacement in this checkout resolves its shared module there;
keep both repositories side by side.

The web architecture gate (`node scripts/check-arch.mjs`, `make web-arch`) is
`runSuiteArchGate` from `@linearbits/arch-tools` (`./suite-gate`), loaded through the
package's export map in `../linear-bits-oss/packages/arch-tools`. It supplies the import
graph, zero-cycle check, file-size ratchet and frozen host-import ratchet. Only the ERP
layer rules, the `scripts/fileSizeRatchet.mjs` ceilings and the
`scripts/hostImportBaseline.json` allowlist of older `@/` imports outside the host seams
live here; `node scripts/check-arch.mjs --prune-frozen-imports` drops entries you have
removed, and the baseline never grows.

## Injecting `linear-erp` into a Standalone Platform Backend

First run `make backend-native` in this checkout (Python 3.11+ and Go required).
It verifies the pinned Zen module and native archive checksums, caches pinned
LLVM tools under ignored `backend/bin/`, and prepares the selected Darwin/Linux
amd64/arm64 archive without changing the Go module cache or disabling Go security
checks. Repeat after cleaning `backend/bin/` or changing `GOOS`/`GOARCH`; warm
preparation verifies and reuses the generated files without downloading again.
Go does not inherit a dependency's `replace` directives, so the consuming backend
must include both replacements below.

1. For a standalone backend beside `linear-erp-oss`, place these replacements in its `go.mod`. For `linear-bits-oss/backend/go.mod`, use `../../linear-erp-oss/` as the prefix instead.
   ```go
   replace github.com/LinearBits/linear-erp => ../linear-erp-oss/backend
   replace github.com/gorules/zen-go => ../linear-erp-oss/backend/bin/zen-go
   ```
2. Build with the opt-in `erp_embedded` tag:
   ```bash
   go build -tags erp_embedded ./cmd/server
   ```
   Without `-tags erp_embedded`, `linear-backend` builds with zero ERP code linked.

## Frontend Suite Selection

In `linear-bits-oss/web`, control included ERP suites with `VITE_ERP_SUITES` (e.g., `all` or a comma-separated subset such as `kernel,finance,sales`).

## Verification

```bash
make backend-test # prepares the native dependency, then runs the short module test
# Before other direct Go commands:
make backend-native
GOWORK=off go -C backend test -short ./erp/...
```
