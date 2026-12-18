# Documentation Index — `linear-erp`

Canonical documentation map for the LinearBits ERP suite (`backend/`, `web/`, `packages/erp-shared/`, `addons/`, `ml/services/erp/`).

## Core Guides

| Concern | Document |
| --- | --- |
| Suite overview & modules | [README.md](../README.md) |
| Agent & cross-repo contract | [AGENTS.md](../AGENTS.md) |
| Release checklist | [RELEASE_CHECKLIST.md](../RELEASE_CHECKLIST.md) |
| Contributing guidelines | [CONTRIBUTING.md](../CONTRIBUTING.md) |
| License mapping | [LICENSE-MAP.md](../LICENSE-MAP.md) |
| Security policy | [SECURITY.md](../SECURITY.md) |

## Verification Commands

Run `make help` from the repository root for all targets:

- `make arch` — Go architecture/hygiene (`backend-arch`), web boundary & file-size gate (`web-arch`), and ERP ML architecture check (`ml-arch`)
- `make generated` — verify generated ERP packs and field kits match sources
- `make check` — Go vet, all architecture checks, short Go tests, and generated artifact checks
- Host web checks: `npm --prefix ../linear-bits/web run typecheck` and `npm --prefix ../linear-bits/web run test:erp`

## Visual Assets

- `docs/screenshots/` — ERP product captures
- `docs/showcase/` — repository showcase illustrations
