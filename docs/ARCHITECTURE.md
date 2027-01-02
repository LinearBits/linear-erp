# Architecture

How the Linear ERP suite is built, how it joins the LinearBits host, and which rules the checks enforce. For setup and commands, read [Development](DEVELOPMENT.md). For settings, read [Configuration](CONFIGURATION.md).

- [System overview](#system-overview)
- [Runtime contract and registration](#runtime-contract-and-registration)
- [Build tags](#build-tags)
- [The eight suites](#the-eight-suites)
- [Backend structure](#backend-structure)
- [Tenancy and row-level security](#tenancy-and-row-level-security)
- [Sessions and roles](#sessions-and-roles)
- [Web structure](#web-structure)
- [Add-ons](#add-ons)
- [Generated files](#generated-files)
- [ML service](#ml-service)
- [Architecture gates](#architecture-gates)

## System overview

Linear ERP is a modular monolith. It can run embedded inside the [LinearBits platform](https://github.com/LinearBits/linear-bits) (compiling the Go module into its API and bundling the React modules into its web app, sharing one origin, session cookie, and PostgreSQL database) or standalone via `backend/cmd/server` and `backend/cmd/migrate`.

```mermaid
flowchart TB
  subgraph host["linear-bits (host)"]
    web["Web app (Vite)"]
    api["Go API"]
    contract["shared/erpcontract"]
    migrations["backend/db/migrations (composed)"]
  end
  subgraph erp["linear-erp (this repository)"]
    shell["web/apps/erp<br>shell, kit, components"]
    console["web/erpPlatform<br>operator console, API client"]
    modules["web/modules<br>45 modules"]
    runtime["backend/erp<br>runtime"]
    domains["backend/internal/modules<br>56 modules"]
    addons["addons<br>data packages"]
    ml["ml/services/erp<br>separate process"]
  end
  db[("PostgreSQL")]
  web -->|"@erp"| shell
  web -->|"@erp-platform"| console
  shell -->|"glob discovery"| modules
  api --> contract
  runtime -->|"RegisterProvider"| contract
  runtime --> domains
  shell -->|"/api/v1"| api
  addons -->|"generated JSON"| domains
  addons -->|"source aliases"| web
  migrations --> db
  domains --> db
  ml -->|"reads tables, writes ml schema"| db
```

The host owns the core schemas, the session, the web build and deployment. This repository owns the business logic, the screens, the reference data, the co-located ERP migrations (`backend/db/migrations/erp/`), and the ML service. ERP can run embedded inside the unified host binary or standalone via `backend/cmd/server` and `backend/cmd/migrate`, using `backend/erp/standalone_ports.go` and `shared/erpcontract/httpport` for transport-agnostic host calls, `shared/httputil` for the unified top-level RFC 7807 `Problem` error envelope, and `shared/logging` (`ScopeERP`) for structured logging.

## Runtime contract and registration

The host never imports ERP packages by name in ordinary code. It depends on a small contract, [`shared/erpcontract`](https://github.com/LinearBits/linear-bits/tree/main/backend/shared/erpcontract), which defines:

| Symbol | Role |
| --- | --- |
| `Runtime` | What a running ERP offers the host: the HTTP handler, health, module list, status, workspaces, invitations, provisioning, search, and the learning and revenue ports. |
| `Options` | What the host passes in: environment, database URLs, the shared connection pool, the migration tree, allowed origins, a session resolver, a mail sender and an event hook. |
| `RegisterProvider` | Called by the ERP to say how to open a runtime. |
| `RegisterPostMigrate` | Called by the ERP to add work that runs after the host migrates the database. |
| `Open` | Called by the host. Returns `ErrNotCompiled` when no provider registered. |

[`backend/erp/register.go`](../backend/erp/register.go) implements the ERP side. Its `init()` registers `erp.Open` as the provider and the [suite schema](#database-schemas) reconciliation as the post-migrate step. A compile-time assertion checks that `*erp.Runtime` satisfies the contract.

Registration happens only when the host links the package. Two host files do that with a blank import, both behind `//go:build erp_embedded && !no_erp`:

- `backend/internal/app/subsystem_erp_embedded.go` for the API server
- `backend/cmd/migrate/erp_embedded.go` for the migration command

```mermaid
sequenceDiagram
  participant Init as Go init()
  participant Contract as erpcontract
  participant Host as Host API
  participant ERP as erp.Runtime
  Init->>Contract: RegisterProvider(open)
  Init->>Contract: RegisterPostMigrate(reconcile schemas)
  Host->>Contract: HasProvider()
  Host->>Host: look for the ERP tables
  Host->>Contract: Open(ctx, Options)
  Contract->>ERP: erp.Open(ctx, Options)
  ERP-->>Host: Runtime
  Host->>Host: mount /api/v1, /api/platform and diagnostics
```

`ERP_ENABLED` decides what the host does at boot:

| Value | Behavior |
| --- | --- |
| `auto` (default) | Starts the ERP when the database already holds its tables. If the ERP then fails to boot, the failure is logged and the host serves without it. |
| `true` | Any boot failure stops the host. A binary built without the ERP fails with `ErrNotCompiled`. |
| `false` | Leaves the runtime off. The tables remain. |

Once open, the runtime serves `/api/v1/*`, `/api/platform/*`, `/openapi.json`, `/docs`, `/workerz` and `/startupz` on the host's port. A server without a runtime answers the ERP API prefixes with `503` and `erp_not_mounted`.

Domain events cross the boundary in both directions. ERP events go to the host through `Options.DomainEventHook`. Host events reach the ERP through `Runtime.PublishExternalEvent`.

The ERP imports only `github.com/LinearBits/linear-bits/shared/*` from the host, never the host's `internal/` packages.

## Build tags

| Tag | Where | Effect |
| --- | --- | --- |
| `erp_embedded` | Host | Links the ERP. Without it the host binary holds no ERP code. |
| `no_erp` | Host | Keeps the ERP out even when `erp_embedded` is set. |
| `erp_custom` | ERP | Links the kernel plus only the suites named by the tags below. Without it all suites are linked. |
| `erp_commerce`, `erp_supply`, `erp_finance`, `erp_people`, `erp_crmops`, `erp_analytics`, `erp_automation` | ERP | Each adds one suite to an `erp_custom` build. |
| `integration` | ERP tests | Compiles the tests that need PostgreSQL. |

The suite tags live in [`backend/internal/suites/profile`](../backend/internal/suites/profile).

## The eight suites

A suite is a group of modules that can be built, stored and reviewed as a unit. There are seven business suites and one mandatory suite, the platform kernel. Every backend module, frontend module and database table belongs to exactly one.

| Suite | Backend ID | Logical suite (unified `erp` schema) | Backend modules | Frontend modules |
| --- | --- | --- | --- | --- |
| Platform kernel | `kernel` | `erp` (`kernel`) | 8 | 3 |
| Commerce | `commerce` | `erp` (`commerce`) | 10 | 9 |
| Supply chain | `supply` | `erp` (`supply`) | 5 | 2 |
| Finance | `finance` | `erp` (`finance`) | 4 | 4 |
| People | `people` | `erp` (`people`) | 10 | 10 |
| CRM and service | `crmops` | `erp` (`crm_ops`) | 11 | 9 |
| Analytics | `analytics` | `erp` (`analytics`) | 3 | 4 |
| Automation | `automation` | `erp` (`automation`) | 5 | 4 |
| **Total** | | | **56** | **45** |

The counts differ because the two sides split work differently. One Returns screen covers the backend modules `returns` and `rma`, for example, and the backend modules `apikeys` and `billing` have no frontend module of their own.

The frontend spells the CRM suite `crm-ops`. The backend ID is `crmops`, and its tables live in the unified `erp` schema alongside the other suites (`crm_ops` logical group). The settings that take suite names accept all three spellings.

[`backend/internal/suites/catalog.go`](../backend/internal/suites/catalog.go) is the backend list. [`backend/internal/suites/tables.go`](../backend/internal/suites/tables.go) maps tables to suites. On the frontend, each `module.ts` manifest names its suite, and a manifest without one belongs to the kernel. The list of valid names is `ERP_SUITES` in `@linearbits/sdk`.

### Three independent switches

Suites can be narrowed in three places. They do not follow one another, so set each on purpose.

| Layer | Setting | When it applies | What it removes |
| --- | --- | --- | --- |
| Backend code | `erp_custom` and suite tags | Go build | The suite's Go packages and routes |
| Frontend code | `VITE_ERP_SUITES` | Web build | The suite's screens, fields and menu entries |
| One workspace | Settings, then Apps | Runtime | Access to a module for that tenant |

**Frontend filtering.** The host's Vite plugin `web/scripts/viteErpSuites.mts` reads `VITE_ERP_SUITES`, then rewrites the glob patterns in [`moduleRegistry.ts`](../web/apps/erp/shell/moduleRegistry.ts), [`fieldMetadata.ts`](../web/apps/erp/kit/fieldMetadata.ts) and [`moduleMenu.ts`](../web/apps/erp/shell/moduleMenu.ts) so unselected modules never enter the bundle. The kernel always stays. An unknown suite name stops the build. The selected suites are split into chunks named `erp-suite-<suite>` beside the shared `erp-core`. Vitest ignores the setting so tests see every module.

**Workspace filtering.** All installed ERP modules start enabled in every workspace. Essential apps and built-in services stay on. Optional apps inherit the workspace setting unless the company has an override. The API checks the effective setting before running a module's route, and the web shell hides an app when none of its backend modules is enabled. Member permissions still apply. The [backend guide](../backend/README.md#modules) explains initial selections and the controls for turning apps back on.

### What a plan covers

A platform plan (`platform_plans`) says which modules a workspace gets and may
limit how many people, companies and tills it has (`people_limit`,
`company_limit`, `till_limit`). An empty limit is no limit, which is what every
plan has until the platform operator sets one. The limits are independent of
prices and of what Stripe charges.

`entitlements` checks a limit in the transaction that gives somebody access or
opens a company or a till, after writing the workspace's row, so two requests
cannot both take the last place. A limit only refuses the next one: a workspace
that is over it keeps and uses everything it has, and can still save, close and
archive. People are accounts that can sign in with a role in an open company,
till-only accounts included, each counted once; a revoked role, a closed
account, an archived company and a retired till take no place, and bringing one
back is checked like a new one. `getWorkspaceUsage` answers the counts for the
Usage page.

### Database schemas

ERP tables are created by the co-located migrations in `backend/db/migrations/erp/` directly inside the unified `erp` business schema (`erp.tenants`, `erp.companies`, `erp.workspace_members`, `erp.user_roles`, `erp.ml_predictions`, and all ERP modules). The session `search_path` lists `erp` first (`erp, public`), configured automatically by [`suites`](../backend/internal/suites/tables.go) and [`db.RuntimeParams`](../backend/internal/platform/db/runtime_params.go), so queries use unqualified table names without schema drift.

## Backend structure

The Go module is `github.com/LinearBits/linear-erp`. The [backend guide](../backend/README.md) describes each directory.

### Layers

Packages form a one-way graph. Each layer may import only those listed before it. [`internal/quality/architecture_test.go`](../backend/internal/quality/architecture_test.go) enforces it.

```mermaid
flowchart LR
  leaf["leaf<br>internal/pkg, internal/suites"] --> core["platform core"]
  core --> domain["domain"]
  domain --> services["platform services"]
  services --> adapters["adapters"]
  adapters --> modules["modules"]
  modules --> app["app"]
  app --> suites["suites"]
  suites --> entry["erp, cmd, tools"]
```

The arrows show build order: a package on the right may import one on its left.

### Modules as plugins

Each directory in `backend/internal/modules` is a plugin. It publishes a manifest through [`pluginkit`](../backend/internal/platform/pluginkit) that declares:

- its ID, title, version and default state;
- the capabilities it provides, requires and uses;
- its permissions, entities, functions and events;
- the personal data in its tables (`PersonalData`), see [Privacy requests](#privacy-requests).

A module never imports another module. When Sales needs stock, it asks for the inventory capability declared in [`plugincaps`](../backend/internal/platform/plugincaps). `Requires` names a capability the module cannot work without, and it must stay inside the suite or the kernel. `Uses` names one that is consumed only while its provider is enabled, which is how suites cooperate without depending on each other. Ports are resolved for each call with the caller's context, so a module turned off for one tenant is off for that tenant only.

Kernel routes and modules that opt in with `MountAtRoot` are served at `/api/v1/<path>`. Others are served under `/api/v1/plugins/<id>`.

### Record extensions

A module can act on another module's record without either knowing the other. [`internal/platform/extensions`](../backend/internal/platform/extensions) has two points:

| Point | When it runs | What it can do |
| --- | --- | --- |
| `before` | Inside the write's transaction, after the record's own module has checked it | Refuse the write. It cannot change the values. |
| `after` | Once the write has committed | React. A failure is logged and the record stays saved. |

- The manifest names the records and points with `Extends`, so the declaration can be checked: the server does not start when a module's hooks and its manifest differ, and `make backend-arch` refuses an entity that no module owns.
- Hooks run only for tenants that have the module on, in module order, with five seconds each. A `before` hook that breaks or runs out of time refuses the write, because the check it stands for was not made.
- They run for writes through the entity services: screens, the API, imports and bulk edits. A module function that writes its own tables with SQL passes no hook. Follow its event for that, and for any work that must not be lost: the outbox repeats an event, nothing repeats a hook.

On the web, `recordExtensions` in a module's manifest adds a panel, a tab or an action to another module's record pages ([guide](../web/apps/erp/README.md#extending-another-modules-records)). Loyalty uses both sides: it shows a customer's points on their page, can give new customers welcome points, and can keep a customer with points left from being archived.

### The company's own rules

A company can put a rule of its own before every change of a record and every action. A rule is a decision table or tree of the Workflow Automation app, published under the key of a hook. [`internal/platform/rulehooks`](../backend/internal/platform/rulehooks) knows the hooks and asks the rules, so no module knows of them.

| Hook | Key | Asked |
| --- | --- | --- |
| A record | `record.<type>.<moment>`: create, update, status, archive, restore, void or delete | In the write's transaction. An entity service asks before it writes. What a module writes itself is asked about when it is announced: a new record, a move of its status or a delete, but not another edit. |
| An action | `action.<function>` | Before a function of the [registry](../backend/internal/platform/functions) runs, once the caller's roles were checked. |

A rule reads the record, the request, the caller and the time. It can refuse with a message, ask for a role, or fill fields in. What it fills in is checked like input of the caller, and the rule is asked once more about the result. A refusal is a 422 that names the rule, and the whole transaction is undone.

What a module has to do:

| When it | It |
| --- | --- |
| writes a record through its entity service | does nothing more |
| writes one past it (the CRUD port, `Repo()`, SQL) | calls `crud.PublishCreated`, `PublishUpdated`, `PublishStatusChange` or `PublishDeleted` in the same transaction and returns the error, which may be a refusal |
| publishes an event of its own for that change | marks it with `events.MarkRecordChange` instead; a change is announced once |
| posts what follows from a document that was judged already | announces it with `rulehooks.Settled(ctx)`: workflows hear of it, no rule is asked |
| keeps its own books on a record through an entity service | uses `crud.WithModuleWrite(ctx)`, so it is not taken for an edit |
| registers a function | gives it a typed payload, and `functions.WithRecord` when its `id` is a record of another type than its permission names, or `functions.WithoutRecord` when it names no record a rule can read |
| has a job do by itself what people do with an action | asks the rule on that action first, with `Registry.Ask`, and leaves out what is refused |
| announces something the entity API does not serve, such as an API key | lists it in [`recordfields/announced.go`](../backend/internal/platform/recordfields/announced.go) with the record it belongs to or the right it takes to see one. A workflow hears of it only when its owner may. |
| does work for a visitor or from a file | says so with `rulehooks.WithVia`, as `publicpage.Handler` and the import wizard do |

- A rule that cannot run refuses the change with a 503 that names it and says to correct it or turn it off, because the check it stands for was not made. So does one that fills in something the record or the action cannot take.
- A rule that is turned off, or a workspace without the Workflow Automation app, has no objection. A company without rules pays one lookup in memory for each write.
- A refusal, and any decision before an action, is kept in the history of the rule at once. A decision that let a change of a record through is kept there, and with the record, when the change is saved.
- Sign-ins, roles and the rules themselves take no rule, so that a company cannot lock itself out. Neither do ledgers and the lines a module writes with its document: the rule stands before the document. `hook.go` lists them.

`TestRecordWrites_AreAnnounced` finds writes that nobody hears of. Those that were there before it are in `testdata/silent_writes_baseline.txt`.

### Privacy requests

A customer or a former employee can ask for a copy of their data or to be erased. Neither [`personaldata`](../backend/internal/platform/personaldata), which answers both, nor any module knows another module's tables. Each module declares its own with `PersonalData(...)` in its manifest: which rows belong to the person, which columns hold their name, which are emptied, which hold uploaded files, and what has to be settled before an erasure.

```go
{
	Table: "invoices", Of: pluginkit.PersonCustomer, Label: "Invoices",
	Names: []string{"customer_name"}, Clear: []string{"customer_email"},
	Document: "invoice_date",
}
```

- `Document` names the date of a record the law makes the business keep complete. Its name stays for the years the company set, and a job replaces it after that.
- `OnlyNamed` marks records about something else that carry the person's name, such as the cashier of a sale. The name is replaced, and the record is not in the person's copy.
- The amounts of a record are never changed.

`TestPersonalData_InEveryTable` fails when a table points at a customer, an employee or an account, or has a column that looks personal, and no module declares it. It then erases a person from a database with a row in every table and looks for what is left.

The audit log, old revisions of records and queued events are cleaned by one database function, `redact_erased_person`. It accepts only a completed erasure request of the caller's own workspace.

### File imports

The [`export`](../backend/internal/modules/export) module runs the imports of the wizard. The browser reads the file and sends its rows; the server does the rest, so a closed page or a restart does not end an import.

1. `createImport` and `addImportRows` store the rows in `import_rows`.
2. `checkImport` tries 100 rows at a time against the live records in a savepoint that it always rolls back, and keeps only what would happen to each. The wizard calls it until no row is unchecked.
3. `startImport` hands the import to the job `file-imports`, which brings in 50 rows per transaction as the person who started it, through the same policy, validation and hooks as the entity API. Their rights are read again for every step.
4. `undoImport` removes what the import added and gives changed records their old values back, for 30 days. A record that something else points at since, or that was edited since, stays and is reported. A kind of record that is never deleted is archived and gives up its code, so the corrected file can bring it in again.

What can be imported, and by which fields a record that is already there is recognised, is in `import_targets.go`; `importCatalog.test.ts` keeps the web's list the same.

### HTTP surface

Most screens use two generic endpoints rather than one route per action:

| Endpoint | Purpose |
| --- | --- |
| `/api/v1/entities/<Entity>` | List, filter, read, create, update and delete a declared entity. Filter and sort fields come from an allowlist. |
| `/api/v1/functions/<name>` | Run a named business command, such as posting a document. |
| `/api/v1/bootstrap/context` | What the web shell needs on load: the member's role, permissions, companies and enabled modules. |
| `/api/v1/ws` | Live updates over a WebSocket. |

Writes accept an `Idempotency-Key` header so a retried request is not applied twice. The answers are kept for a day in Redis, or in Postgres (`http_idempotency_keys`) without it. A `Payment` also accepts `idempotency_key` in its body, which records it once however late it is sent again. The OpenAPI description is [`backend/docs/swagger/swagger.json`](../backend/docs/swagger), and [`backend/docs/entity-schemas.json`](../backend/docs/entity-schemas.json) lists every entity's fields.

### Custom fields

A company adds its own fields to customers, suppliers, products, employees, sales and purchase orders, invoices, projects and assets under **Settings**, then **Your own fields**. [`internal/platform/customfields`](../backend/internal/platform/customfields) holds the rules; the `system` module holds the functions that manage them (`customfield:manage`).

- A definition is a row of `custom_field_definitions`, for one company or for all of the workspace's. Its type is text, number, date, yes/no or choice. The type, the record type and the key do not change once it is added, because the values depend on them.
- Values are in the record's `custom_fields` column (JSON), written as `{"custom_fields": {"delivery_area": "North"}}`. A write names only the values it changes; `null` empties one. The entity repository checks them, so forms, imports, bulk changes and functions all obey the same rules.
- Lists filter and sort on `custom_fields.<key>`. The key must belong to a definition and is bound as a parameter, like the value.
- A role rule on `custom_fields.<key>`, or on `custom_fields` for all of them, hides a field or makes it read only. Portal customers never see them, and outgoing webhooks leave out an employee's.
- A required field is asked for wherever the fields are shown and in imports. A record made without them, such as a quick customer at the till, is still saved.
- A field is retired, not deleted: records keep their values, the data export still includes them, and the field can be brought back.

`Invoice` rows are both sales invoices and supplier bills, so a field on invoices is on both.

### Background jobs

Daily jobs (subscription renewals, revenue recognition, recurring journals, till reconciliation, depreciation) record each run in `job_runs`. A run the server missed because it was off is done when it starts, and a failed one is tried again after 5, 15 and 60 minutes. The platform console's Health tab shows the last and next run and can start one. A job named in `JOBS_ON_HOLD` runs only when an operator starts it there. A daily job must therefore cover everything due so far and be safe to repeat.

A job and an event belong to no company until they say so. Before a job works for a company it asks `pluginkit.CompanyHasApps`, which counts the company's own app switches before those of the workspace. `events.WithSubscriberPluginGate` asks the same for the company of an event. A skipped event never comes back, so only what makes something new is gated: a void, a return or a departure undoes what the app did while it was on, also while it is off. A capability works the same way: `pluginkit.Resolve` answers unavailable for an app that is off, and `pluginkit.ResolveToUndo` reaches it all the same, for a step that takes back or finishes what the app did before.

What has stopped and waits for a person is one snapshot, `Runtime.Operations`: events that failed for good, journals refused for over an hour, failed jobs, the age of the oldest undelivered event, and lost audit entries. `/workerz` and the Health tab show it, and the host's alert worker reads it in process. What to do about each is in the host's [ERP incident runbook](https://github.com/LinearBits/linear-bits/blob/main/docs/RUNBOOK-ERP-INCIDENTS.md). Inside the host, internal errors and panics go to the host's error reporter.

## Tenancy and row-level security

A **tenant** is one customer workspace. A tenant holds one or more **companies**, each with its own books. Three checks apply to a signed-in request to a workspace. Public pages, paired tills and operator routes have their own rules.

1. **Membership.** The web client names a workspace and company in the `X-Tenant-ID` and `X-Company-ID` headers. The server accepts them only when the signed-in member belongs to the workspace and may open the company. A role that administers the whole workspace may open all of its companies.
2. **Permission.** One of the member's roles must grant the action on the resource. See [Several roles](#several-roles).
3. **Row-level security (RLS).** PostgreSQL itself hides rows of another tenant, even if a query forgets its `WHERE` clause. This works only when the server connects as a role that RLS applies to. See [Database roles](#database-roles).

Every suite table with a `tenant_id` column has RLS enabled and forced, with a `tenant_isolation` policy:

```sql
USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
```

A few tables have further policies. Seven hold platform defaults, such as currencies and role templates, in rows without a tenant that every workspace may read. A few tables shared with the host, such as appointments, also admit the host's own queries.

[`RLSPool`](../backend/internal/platform/db/pool_rls.go) wraps the connection pool. It sends the tenant setting together with the statement, and the setting ends with that statement or transaction. A statement without arguments uses a connection-level setting that is reset before the connection is reused. If the reset fails, the connection is closed. Under `tenant_isolation`, a query that carries no tenant sees no rows.

### Database roles

The `tenant_isolation` policy has no setting that turns it off. ERP work that must cross tenants, such as platform administration and scheduled jobs, runs on a separate role.

| Setting | Role attributes | Used for |
| --- | --- | --- |
| `DATABASE_URL` | `NOSUPERUSER NOBYPASSRLS` | Every tenant request |
| `OWNER_DATABASE_URL` | Table owner, `SUPERUSER` or `BYPASSRLS` | Migrations, seeds and backups |
| `RLS_BYPASS_DATABASE_URL` | `LOGIN NOSUPERUSER BYPASSRLS`, data access only | Cross-tenant platform work |

In staging and production the ERP refuses to start without the bypass role, or when `DATABASE_URL` uses a role that ignores RLS. In development it only logs a warning. By default the community stack connects as the `postgres` superuser, so RLS does not filter rows there.

Code reaches the bypass role through a few named entry points, mainly `tenant.BypassContext`. [`rls_bypass_test.go`](../backend/internal/quality/rls_bypass_test.go) lists the code allowed to use each one. The host's [database guide](https://github.com/LinearBits/linear-bits/blob/main/docs/DATABASE.md) covers creating the roles.

## Sessions and roles

There is no separate ERP sign-in when embedded. People use their LinearBits session cookie. Two other credentials exist: a workspace API key for programs, and the device and cashier session of a paired till.

[`backend/erp/session_auth.go`](../backend/erp/session_auth.go) turns the LinearBits session into ERP claims in one of three ways:

- on operator routes, a platform operator acts as an operator, with either view or manage access;
- when the request names a workspace, the member acts in it with every role granted there, named by the strongest;
- otherwise the member acts without a workspace.

Resolved claims are cached for 10 seconds. Joining or creating a workspace clears that member's entries at once. The [ERP app guide](../web/apps/erp/README.md#session) describes the same flow from the browser's side.

When an operator creates a workspace for someone else, provisioning rejects an operator email with HTTP 409 instead of creating a second account for that address. The platform owner's self-service flow is separate.

### Sign-in rules of a workspace

A workspace can accept only some ways of signing in to LinearBits (`tenant_erp_security.sign_in_methods`) and ask for a new sign-in after a number of hours (`max_session_hours`). Both are empty at first, and an owner sets them under Access, Security.

The host says how and when the person signed in (`erpcontract.PadIdentity`), and [`erpsecurity`](../backend/internal/platform/tenant/erpsecurity) decides. The check runs in three places:

- on every ERP request, in middleware after the address allow-list;
- when a live connection opens, which also closes it when the sign-in stops counting;
- in the host's own routes into a workspace (search, course import, training records), through `Runtime.CheckSignIn`.

What the rules do not cover:

- API keys and tills have rules of their own, and a platform operator is not one of the workspace's people.
- The only owner a workspace has left passes the method rule whichever way they sign in. The time limit has no exception, because signing in again satisfies it.
- When LinearBits offers none of the accepted ways any more, the method rule waits instead of shutting the workspace.
- A session opened before this was recorded has no method, so a method rule asks its owner to sign in again.
- LinearBits accounts have no second step and no company identity provider. When embedded, the server refuses to turn on required two-step sign-in or the workspace's own identity provider. A server where people sign in to the ERP itself keeps both, and has no sign-in rules.

### Several roles

One person can hold up to ten roles in a company: a cashier who also keeps the books, for example. Each role is one row of `user_roles`, may be limited to some locations (`warehouse_ids`), and may end on a day. [`authcore`](../backend/internal/platform/authcore) resolves them together:

- **Allowed** when any one role allows the action and none of them never allows it.
- **Limits** (discount, refund, approval) take the most generous role among those that allow the action.
- **Records** are decided per role: a role that sees every location does not widen what another role sees of a different kind of record.
- **Fields** hidden by one role show only when another role that allows the same action shows them.
- **Giving roles** is measured against the role that lets the caller do it, so a second, stronger role does not raise what the first may give. Below an administrator, nobody changes their own roles.

`Scope.Role` holds the strongest role, for labels and logs. Ask `Scope.HasRole` or `authcore` for a decision, never `Scope.Role`.

### Rules on a role

A role the workspace made starts from a built-in one and says where it differs. Besides its permissions, the role editor (**Roles**, then the role) sets three rules, kept on the `roles` row and read by [`authcore/role_rules.go`](../backend/internal/platform/authcore/role_rules.go):

| Tab | Column | Meaning |
| --- | --- | --- |
| Records | `data_scope` | The whole company; only the branches chosen for each person (`locations`); or only the person's own records (`own`), with the further record types to hold to them |
| Fields | `field_permissions` | Fields the role does not see (`{"product": {"cost_price": false}}`), or sees and cannot change (under `"product:edit"`) |
| Never allow | `restrictions` | Actions refused to whoever holds the role, whatever its permissions or their other roles say, in one area or in all (`*`). A workspace administrator is not held to it |

The server applies them to lists, counts, exports, dashboards and function calls, and refuses a report it cannot narrow to them. The web app only leaves out what would come back empty, from `hiddenFields` and `readOnlyFields` in the bootstrap. Things to know:

- A record can be held to a branch only if it stores one. Customers, products, sales and purchase orders and payments do not, so a branch-limited role still sees all of them. Company-wide work, such as importing products, the cost of goods sold report, opening balances, bank reconciliation, card settlement and tax payments, is refused to it. So is a customer statement, which lists what every branch sold them.
- A field that keeps a copy of a hidden one is hidden with it: where a ticket reply went to with `customer.email`, where a purchase order was emailed to with `vendor.email`. `copiedFields` in `authcore` lists them.
- A role limited to branches must name at least one on each person who holds it.
- Nobody gives or edits a role that reaches further than the role that lets them do it.
- A PIN sign-in at a till works by the till role of its tier (cashier, supervisor or manager). It keeps to the branches of the role that lets the person work that till, and the **Fields** and **Never allow** rules of the person's own roles hold there too.

### Keeping duties apart

[`auth/duties`](../backend/internal/modules/auth/duties) holds the pairs of permissions one person should not have together, such as adding a supplier and paying it. Every company starts with the pairs in `startingPairs`, which warn; an administrator switches one off or adds their own (**Access review**, then **Kept apart**). Whoever gives a role or writes one is warned, never stopped. The same page lists who holds which pair, and keeps each review an administrator signed off with the list as it was that day.

Somebody who is away can name a stand-in for their approvals (**Approvals**, then **Stand-ins**). [`approvalchain`](../backend/internal/platform/approvalchain) lets the stand-in decide what waits for them between two days, and nothing else.

## Web structure

The React code has no build of its own. The host mounts it through path aliases:

| Alias | Directory | Holds |
| --- | --- | --- |
| `@erp` | [`web/apps/erp`](../web/apps/erp/README.md) | Shell, routing, page kit, components, hooks |
| `@erp-platform` | `web/erpPlatform` | The operator console at `/admin/erp`, and the ERP API client and session store |
| `@linearbits/erp-shared` | [`packages/erp-shared`](../packages/erp-shared/README.md) | Generated permission aliases and route paths |
| `@linearbits/industry-packs`, `@linearbits/label-templates`, `@linearbits/locale-egypt` | `addons/*/src` | Data add-ons |

The mount record is `web/scripts/lib/siblingSuites.mjs` in the host. When this repository is not checked out, the host substitutes stubs so its own build still works. Set `LINEARBITS_REQUIRE_ERP_SOURCE=1` to fail instead.

### Shell layers

`web/apps/erp` is a one-way graph. Each layer may import those before it:

`erpPaths` → `platform` → `kit` → `hooks` → `components` → `shell` → `ErpApp`

### Module isolation

A module is a folder, `web/modules/<domain>/<id>/`, whose `module.ts` exports `defineModule(...)`. The registry finds manifests by glob, so there is no central list to edit. Three rules keep modules separable:

- A module never imports another module or `@erp/shell`, and its relative imports never leave its folder.
- The shell never imports a module by path. Only `ErpWorkspaceShell.tsx` and `ErpRoutes.tsx` import the registry, which keeps module code out of the pages that only need a menu.
- `web/erpPlatform` never imports the shell or a module.

From the host, ERP code may import only `@/lib`, `@/platform`, `@/design` and `@/shell`, plus the published packages `@linearbits/design`, `@linearbits/shared` and `@linearbits/sdk`. A few older imports are recorded in [`hostImportBaseline.json`](../scripts/hostImportBaseline.json), which can only shrink.

## Add-ons

[Add-ons](../addons/README.md) are data packages with an `@linearbits/sdk/addon` manifest. They hold no server code.

| Add-on | Used by the web app | Embedded in the Go build |
| --- | --- | --- |
| [`industry-packs`](../addons/industry-packs/README.md) | Operator console | `backend/internal/platform/industrypacks/packs.json` |
| [`label-templates`](../addons/label-templates/README.md) | PriceTag Studio | No |
| [`locale-egypt`](../addons/locale-egypt/README.md) | No | `backend/internal/platform/localepack/egypt.json` |

The host mounts each add-on from its TypeScript source, so a change needs no package release to be tested locally.

## Generated files

Do not edit these by hand. Change the source, then run the generator.

| Output | Source | Command |
| --- | --- | --- |
| `backend/internal/platform/localepack/egypt.json`, `backend/internal/platform/industrypacks/packs.json` and the matching seed files | `addons/*/src` | `node scripts/generators/build-erp-packs.mjs` |
| `web/apps/erp/kit/fields/<suite>.generated.ts`, `web/modules/workspace/knowledge/lib/apiFunctions.generated.ts` | `backend/docs/openapi-metadata.json` | `node scripts/generators/build-erp-fields.mjs` |
| `web/apps/erp/shell/menu/<suite>.generated.ts` | Every `web/modules/*/*/module.ts` | `make menu` |
| `backend/docs/openapi-metadata.json` | Backend manifests | `GOWORK=off go -C backend run ./cmd/openapi metadata` |
| `backend/internal/modules/allimports` | Module directories | `GOWORK=off go -C backend run ./tools/gen-allimports` |

`make generated` checks the first three for drift.

## ML service

[`ml/services/erp`](../ml/services/erp/README.md) is a separate Python process with its own image. It is not part of the Go runtime, and the ERP runs without it.

It registers 34 tasks in nine domains, such as demand forecasting, churn and price elasticity. Every task has the same steps: prepare data, build a model, train, evaluate, predict and register. The service reads ERP tables through a read-only role and writes predictions to its own `ml` schema. Writing into ERP tables is off unless `LINEAR_ML_WRITE_TO_ERP=true`.

The shared foundation, `linearml-core`, comes from the sibling `linear-bits/ml/packages/core`.

## Architecture gates

The rules above are tests. `make arch` runs all three groups.

**Backend** (`make backend-arch`, in [`backend/internal/quality`](../backend/internal/quality)):

- the layer graph holds and has no cycles;
- no module imports another module, and no suite requires a capability from another business suite;
- every migrated table has exactly one owning suite;
- SQL that crosses suites can only decrease, measured against the baselines in `testdata/`;
- a module announces the records it writes past their entity service, except the writes listed in `testdata/`;
- only allowlisted packages bypass row-level security;
- production files stay within their size limits;
- seeded pages match the frontend routes.

**Web** (`make web-arch`, [`scripts/check-arch.mjs`](../scripts/check-arch.mjs)):

- the shell layers, module isolation and host import rules hold;
- there are no import cycles;
- files stay under 600 lines, except those in [`fileSizeRatchet.mjs`](../scripts/fileSizeRatchet.mjs), which may only shrink;
- each add-on has its license, notice, README and package manifest.

**ML** (`make ml-arch`): the core never imports tasks, tasks in different domains never import each other, there are no cycles, and files stay under 600 lines.

The baselines are shrink-only. When a change trips one, remove the coupling instead of raising the number.
