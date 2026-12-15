# @linearbits/erp-shared

Generated ERP contract tables shared between `@linearbits/sdk` and the embedded Linear ERP backend (`backend/erp/`):

- `shared/rbac/actionAliases.generated.ts` — canonical RBAC action aliases (`@linearbits/sdk`).
- `apps/tenants/src/domains/auth/runtime/resources.generated.ts` — canonical RBAC resource aliases (`@linearbits/sdk`).
- `apps/tenants/src/routePaths.generated.ts` — ERP frontend route registry checked against backend seed pages by `backend/erp/internal/quality/seed_module_route_contract_test.go`.

## License

GNU Affero General Public License v3.0 or later (`AGPL-3.0-or-later`). See [LICENSE](./LICENSE).
Copyright (c) 2026 Ahmed Abdelmaaboud. Linear Bits LLC operates LinearBits.
