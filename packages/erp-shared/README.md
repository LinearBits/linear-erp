# @linearbits/erp-shared

Tables that the ERP's web app and its Go backend must agree on. The LinearBits host mounts this folder as `@linearbits/erp-shared`. It has no `package.json` and is not published.

| File | Contents | Checked against |
| --- | --- | --- |
| `shared/rbac/actionAliases.generated.ts` | Permission action aliases, such as `read` for `view` | `backend/internal/platform/authcore/rbac_catalog.generated.go` |
| `apps/tenants/src/domains/auth/runtime/resources.generated.ts` | Permission resources and their aliases | `backend/internal/platform/authcore/rbac_catalog.generated.go` |
| `apps/tenants/src/routePaths.generated.ts` | Page keys and the paths they open | The page keys in the backend's seed data |

## Where they are used

- [`web/apps/erp/platform/rbacAliases.ts`](../../web/apps/erp/platform/rbacAliases.ts) registers the action and resource aliases with `@linearbits/sdk`, so `tip_entries:update` in a module manifest resolves to the permission the server stores.
- [`backend/internal/quality/seed_module_route_contract_test.go`](../../backend/internal/quality/seed_module_route_contract_test.go) checks that every page in the seed data has a route.

## Changing them

The files are maintained by hand; the scripts they were first generated from are not in this repository. Treat them as fixed contracts. When a permission resource, action or seeded page changes on the server, update the matching entries here in the same change, then run both checks from the repository root:

```bash
make backend-arch
npm --prefix ../linear-bits/web run test:erp -- permissions
```

`permissions.test.ts` compares the aliases with the Go catalog and fails on any difference. The web check needs the [full workspace](../../docs/DEVELOPMENT.md#set-up-the-workspace).

## License

GNU Affero General Public License v3.0 or later (`AGPL-3.0-or-later`). See [LICENSE](./LICENSE).
Copyright (c) 2026 Ahmed Abdelmaaboud. Linear Bits LLC operates LinearBits.
