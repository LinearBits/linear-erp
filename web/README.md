# Linear ERP Frontend (`linear-erp/web/`)

Frontend shell, platform console, and domain modules mounted into `../linear-bits/web` via sibling suite aliases (`@erp/*`, `@erp-platform/*`).

## Layout

| Path                                | Alias / Role                                         | Isolation Rules                                                                                                         |
| ----------------------------------- | ---------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| [`apps/erp/`](./apps/erp/README.md) | `@erp/*` — ERP shell, page kit, hooks, shared styles | Strict layer DAG: `erpPaths -> platform -> kit -> hooks -> components -> shell -> ErpApp`; no direct `modules/` imports |
| `erpPlatform/`                      | `@erp-platform/*` — Platform/tenant console          | Must not import `@erp/shell` or `modules/`                                                                              |
| `modules/<domain>/<id>/`            | Self-contained ERP domain modules                    | Must never import sibling modules, `@erp/shell`, or escape their own module root via relative imports                   |

## Verification

- Architecture gate (layer DAG, module isolation, zero cycles, file-size ratchet, frozen host imports):
  ```bash
  make web-arch
  ```
- Unit & UI tests (run from host `linear-bits/web`):
  ```bash
  npm --prefix ../linear-bits/web run test:erp -- <filter>
  ```
