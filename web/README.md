# Linear ERP web

The React code for the ERP: the shell, the operator console and 45 modules. It has no build of its own. The LinearBits web app in `../linear-bits/web` mounts these folders through path aliases, then builds, type checks and tests them.

- [Layout](#layout)
- [Modules](#modules)
- [Platform console](#platform-console)
- [Add or change a module](#add-or-change-a-module)
- [Checks](#checks)

## Layout

| Path                                 | Alias           | Role                                                          | Import rules                                                                                                                                         |
| ------------------------------------ | --------------- | ------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`apps/erp/`](apps/erp/README.md)    | `@erp`          | Shell, routing, page kit, components, hooks and shared styles | Each layer may import those before it: `erpPaths` → `platform` → `kit` → `hooks` → `components` → `shell` → `ErpApp`. Never import a module by path. |
| [`erpPlatform/`](#platform-console)  | `@erp-platform` | Operator console, ERP API client and session store            | Never import `@erp/shell` or a module                                                                                                                |
| [`modules/<domain>/<id>/`](#modules) | none            | One business module                                           | Never import another module or `@erp/shell`, and never leave the module's folder with a relative import                                              |

From the host, this code may import only `@/lib`, `@/platform`, `@/design` and `@/shell`, plus `@linearbits/design`, `@linearbits/shared` and `@linearbits/sdk`. [Architecture](../docs/ARCHITECTURE.md#web-structure) explains why.

## Modules

A module is a folder with a `module.ts` manifest. The manifest declares its title, suite, permissions, record screens and custom pages. The registry finds manifests by glob, so there is no list to edit.

| Domain folder | Modules                                                                            |
| ------------- | ---------------------------------------------------------------------------------- |
| `automation`  | dev-tools, edge-functions, workflow                                                |
| `customers`   | bookings, customers, giftcards, loyalty, memberships, reservations                 |
| `finance`     | assets, budgeting, finance, purchasing, tax                                        |
| `operations`  | catalog, events, inventory, operations, support                                    |
| `overview`    | assistant, dashboard, reports                                                      |
| `people`      | benefits, hr, payroll, performance, recruitment, scheduling, timesheets, training  |
| `sales`       | b2b, commissions, pos, price-tags, promotions, returns, sales, subscriptions, tips |
| `workspace`   | access, collaboration, docs, knowledge, settings, templates                        |

The domain folder matches the manifest's `category`, which places the module in the menu. The `suite` decides which builds include it. They often differ: Tips is in the `sales` folder and belongs to the People suite. The [root README](../README.md#modules) describes every module by suite.

A typical module folder holds:

| Path                   | Contents                            |
| ---------------------- | ----------------------------------- |
| `module.ts`            | The manifest                        |
| `pages/`               | Custom screens, loaded on demand    |
| `ui/` or `components/` | Components used only by this module |
| `lib/` or `api/`       | Data access and helpers             |

## Platform console

`erpPlatform/` holds two things.

- **The operator console.** The host shows it at `/admin/erp` to the platform owner and to people granted ERP platform access. It covers tenants, users, audit and roles, billing and plans, tenant modules, feature flags, templates, data tools, logs, failed events, announcements, demo requests and health. View-only access disables every control that changes something. The Logs tab can narrow loaded events by actor type, search one audit field, or inspect a time range. Operators can save those field, text, actor and time-window settings in this browser for their account and current tenant filter. Saved views reopen from the newest page and contain no event payload.
- **The ERP API client** in `erpPlatform/api/`. `client.ts` sends requests with the LinearBits session cookie, adds the workspace and company headers, and gives each write an idempotency key. `session.ts` keeps the open workspace. `useErpResource` reads and caches data for screens.

In platform collections, search for several words across fields, including names with accents.
For more than 25 results, choose a page size or jump directly to a page. Changing the size
keeps the first visible result on screen.

## Add or change a module

1. Follow [Adding an ERP domain](apps/erp/README.md#adding-an-erp-domain) for the manifest.
2. Build screens from the [shared kit](apps/erp/README.md#design-system) instead of new layout code.
3. After you change a title, page, permission or menu entry, run `make menu` from the repository root and commit the generated files.
4. Run the checks below.

## Checks

From the repository root:

```bash
make web-arch
```

This checks the layers, module isolation, import cycles, host imports, file sizes and add-on files. It needs only the `linear-bits` checkout.

```bash
npm --prefix ../linear-bits/web run test:erp -- <filter>
npm --prefix ../linear-bits/web run typecheck
```

These need the [full workspace](../docs/DEVELOPMENT.md#set-up-the-workspace).
