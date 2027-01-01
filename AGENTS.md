# linear-erp agent contract

These instructions apply to every AI or automation agent working in this repository. The host platform's contract in [LinearBits](https://github.com/LinearBits/linear-bits/blob/main/AGENTS.md) also applies.

For background, read [Architecture](docs/ARCHITECTURE.md), [Development](docs/DEVELOPMENT.md) and [Configuration](docs/CONFIGURATION.md).

This repository owns the Linear ERP suite:

- `backend/`: the Go module `github.com/LinearBits/linear-erp`, injected into the host with `-tags erp_embedded`
- `web/apps/erp/`, `web/erpPlatform/`, `web/modules/`: the ERP shell, platform console and domain modules (`@erp/*`, `@erp-platform/*`)
- `packages/erp-shared/`: generated RBAC maps and shared schema contracts
- `addons/`: the ERP's data add-ons `@linearbits/industry-packs`, `@linearbits/label-templates` and `@linearbits/locale-egypt` (`@linearbits/sdk/addon` manifests), mounted into the host build from their `src/`
- `scripts/generators/`: `build-erp-packs.mjs` (add-on data embedded in the Go build and seed), `build-erp-fields.mjs` (per-suite list field kits) and `build-erp-menu.mjs` (sidebar and launcher data; run `make menu` after changing a module's menu, pages or entity titles); run `make generated` to check them
- `ml/services/erp/`: the ERP ML service

## Task → skill routing

| Task | Load / read first | Focused check |
| --- | --- | --- |
| Go style, errors, security | `.agents/skills/golang-code-style`, `golang-error-handling`, `golang-security` | `make backend-vet` (plus `golangci-lint run` in `backend/`) |
| Go tests & architecture | `.agents/skills/golang-testing` | `make backend-arch && make backend-test` |
| SQL & migrations | `.agents/skills/supabase-postgres-best-practices` | `GOWORK=off go -C backend test ./internal/quality -run 'TestTableOwnership\|TestSuiteTables'` |
| React components & hooks | `.agents/skills/vercel-react-best-practices` | `npm --prefix ../linear-bits/web run test:erp -- <file>` |
| Add-ons (`addons/*`) | `addons/README.md` | `node addons/check-preview-notices.mjs` |
| ML service (`ml/`) | `.agents/skills/python-testing-patterns` | `python3 ml/services/erp/tests/test_architecture.py` |

## Cross-repository boundaries

- Keep this checkout beside `../linear-bits`.
- **Go:** import only `github.com/LinearBits/linear-bits/shared/*`, never the host's `internal/` packages. The host reaches the ERP only through `shared/erpcontract` and two build-tagged wiring files, `backend/internal/app/subsystem_erp_embedded.go` and `backend/cmd/migrate/erp_embedded.go`, both in the host.
- **Schema:** Canonical ERP migrations live in `backend/db/migrations/erp/` (verified by `internal/quality/fk_index_gate_test.go` and `scripts/check-migrations.sh`); never apply ad-hoc SQL.
- **Web:** modules import only the host seams (`@/lib`, `@/platform`, `@/design`, `@/shell/<slice>`) plus `@linearbits/design`, `@linearbits/shared` and `@linearbits/sdk`. Modules never import one another. The suite's mount record is in `../linear-bits/web/scripts/lib/siblingSuites.mjs`.
- After committing a change the host consumes, update `../linear-bits/.github/workspace-revisions.json` (`make -C ../linear-bits workspace-sync`).

## Verification

- Run `make backend-native` once, then `make check` (vet, architecture and short tests).
- `backend/internal/quality` keeps two shrink-only SQL baselines under `testdata/`. One records where `backend/erp/` and `backend/internal/platform/` name a feature-suite table; route that access through the suite's module service. The other records where Go names a Linear Learn public table. Lower them; never add to them.
- Web tests, typecheck and formatting run from the host: `npm --prefix ../linear-bits/web run test:erp -- <files>` and `npm --prefix ../linear-bits/web run typecheck`. Run the web ratchet with `node scripts/check-arch.mjs`; it fails on any new `@/` import outside the host seams (older ones are frozen in `scripts/hostImportBaseline.json`).
- Test only against local or disposable databases, never production data. For database-backed tests, prefer [the shared local test runner](docs/DEVELOPMENT.md#local-postgresql-tests). Reuse a matching running QA profile for sign-in or browser checks.
- **Local owner workspace default**: Always test ERP locally against the seeded private-repo `LINEARBITS` owner workspace (`3fe04af4-c111-55e1-950d-90b8d9fd3534`) containing the default production owner companies **Noor Shop** (`NOOR-SHOP`), **Totsy Joy** (`TOTSY-JOY`), and **LinearBits Platform** (`LB-PLATFORM`), ingested automatically by `make -C ../linear-bits start`, `make -C ../linear-bits community-dev`, or `make -C ../linear-bits seed-owner-erp`. Platform owner and delegated `erp-platform` admins receive automatic access to this workspace (`tenant_admin` for owner / `erp-platform:manage`, `viewer` for `erp-platform:view`); ordinary non-owner users remain isolated (`403`).
- Commit verified progress frequently after each completed milestone (rather than leaving large uncommitted diffs across sessions or phases).
- Preserve unrelated work. Never commit secrets, `backend/bin/`, or prepared native archives.

## Cross-repo engineering standards

Follow the canonical [LinearBits cross-repo standards](https://github.com/LinearBits/.github/blob/main/standards/INDEX.md) (local sibling path: `../.github/standards/INDEX.md`).

- Before any non-trivial change or refactor (>1 file, core/shared code, public contract, DB schema, or dependency), read `LLM-PLAYBOOK.md` and write the pre-refactor Change Contract.
- Follow the matching `languages/*.md` guide, `ARCHITECTURE-AND-EXTENSIBILITY.md`, `LOGGING-ERRORS-AND-OBSERVABILITY.md`, and `CANONICAL-LIBRARIES.md`.
- Repo-specific rules in this file narrow or override org defaults only where explicitly stated. Never add unapproved libraries, bypass extension points, or drive-by rewrite unrelated files.
