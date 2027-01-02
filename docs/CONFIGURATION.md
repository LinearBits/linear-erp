# Configuration

Settings that change how Linear ERP is built and run. When the ERP is embedded, set them in the LinearBits host's environment. The host's [`backend/.env.example`](https://github.com/LinearBits/linear-bits/blob/main/backend/.env.example) shows each host setting in context.

- [Choose what is included](#choose-what-is-included)
- [Required settings](#required-settings)
- [Database](#database)
- [Workspaces and access](#workspaces-and-access)
- [Files, email and background work](#files-email-and-background-work)
- [Assistant](#assistant)
- [Commands](#commands)
- [Error messages](#error-messages)

The backend settings are defined in [`config_raw.go`](../backend/internal/platform/config/config_raw.go). The tables below cover the ones most setups touch. Read that file for logging, rate limits, timeouts and integrations.

Never commit a real value for a secret. Use placeholders in examples.

## Choose what is included

| Setting | Default | Effect |
| --- | --- | --- |
| `ERP_ENABLED` | `auto` | `auto` starts the ERP when the database holds its tables. `true` makes a boot failure fatal. `false` turns the runtime off. |
| `VITE_ERP_SUITES` | all suites | Comma-separated suites in the web build, for example `commerce,supply`. The kernel is always included. Read when the web app is built. |
| `LINEARBITS_REQUIRE_ERP_SOURCE` | unset | `1` makes the host's web build fail when this repository is not checked out beside it. |
| `TENANT_TOGGLEABLE_PLUGINS` | empty (CLI/Docker shop defaults to `*`) | Comma-separated list of additional modules a workspace administrator may re-enable. `*` allows all. Empty allows Payroll, Collaboration, Knowledge and apps included in the workspace plan. All installed apps start enabled regardless of this setting. |

Suite names are `commerce`, `supply`, `finance`, `people`, `crm-ops`, `analytics` and `automation`. [Architecture](ARCHITECTURE.md#three-independent-switches) explains how these switches differ. All ERP database tables reside together in the unified `erp` PostgreSQL schema (`erp, public` session search path); see the host's [database guide](https://github.com/LinearBits/linear-bits/blob/main/docs/DATABASE.md).

## Required settings

The embedded runtime refuses to start without these.

| Setting | When | Notes |
| --- | --- | --- |
| `APP_ENV` | Always | One of `development`, `test`, `staging` or `production`. The host fills in `development` when it is unset outside production. |
| `APP_ENCRYPTION_KEY` | Always | Encrypts stored secrets. Generate it with `openssl rand -hex 32`. To replace it, follow the host's [rotation runbook](https://github.com/LinearBits/linear-bits/blob/main/docs/SECRETS_ENCRYPTION_KEY_ROTATION.md#erp-key). |
| `APP_ENCRYPTION_KEY_PREVIOUS` | While the key is being replaced | Comma-separated keys that still open what the current one did not seal. A key that repeats the current one is refused. |
| `WEB_PUSH_VAPID_PUBLIC_KEY` / `WEB_PUSH_VAPID_PRIVATE_KEY` | Optional | Base64url-encoded P-256 VAPID pair for background Web Push alerts on online orders (both must be set together). When unset, a pair is derived from `APP_ENCRYPTION_KEY` via HKDF-SHA256. |
| `DATABASE_URL` | Always | The host's database. Staging and production need `sslmode=require` or `verify-full` and refuse the `postgres:postgres` login, unless `SINGLE_UNIT=true`. |
| `CORS_ORIGINS` | Staging and production | Your HTTPS origins, separated by commas. The default lists local addresses, which are refused there unless `SINGLE_UNIT=true`. |
| `JWT_SECRET` | Always, except `test` | At least 32 characters in staging and production. For a disposable development process you can set `ALLOW_EPHEMERAL_JWT=1` instead. |
| `JWT_PRIVATE_KEY`, `JWT_PUBLIC_KEY` | Staging and production | A matching RSA pair in PEM format. |
| `RLS_BYPASS_DATABASE_URL` | Outside local environments | See [Database](#database). |
| `STORAGE_PROVIDER=s3` with `S3_BUCKET`, `S3_ACCESS_KEY_ID` and `S3_SECRET_ACCESS_KEY` | Staging and production | `S3_REGION` defaults to `us-east-1`. Not needed when `SINGLE_UNIT=true`, the single-server setup that keeps uploads on a local volume. |
| `METRICS_BEARER_TOKEN` | Staging and production | Protects `/workerz`, `/startupz` and, in the standalone server, `/metrics`. Not needed when `SINGLE_UNIT=true`. |

## Database

| Setting | Default | Effect |
| --- | --- | --- |
| `DATABASE_URL` | none | The runtime role. Make it `NOSUPERUSER NOBYPASSRLS` so row-level security applies. |
| `OWNER_DATABASE_URL` | none | The table owner, for migrations, seeds and backups. It must be a superuser or have `BYPASSRLS`. |
| `RLS_BYPASS_DATABASE_URL` | none | A `LOGIN NOSUPERUSER BYPASSRLS` role for work that crosses tenants. |
| `RLS_BYPASS_DB_MAX_CONNS` | `5` | Pool size for the bypass role. |
| `DB_MAX_CONNS` | `50` | Pool size of the standalone server. When embedded, the ERP shares the host's pool, which `DATABASE_MAX_CONNS` sizes. |
| `DB_STATEMENT_TIMEOUT_MS` | `30000` | Longest a statement may run on the pools the ERP opens itself. The host's shared pool has its own limit. |
| `REDIS_URL` | none when embedded, `redis://localhost:6379` standalone | Shared cache, rate limits, idempotency records and messages between server processes. Without it, PostgreSQL carries the messages and keeps the idempotency records; see [Several servers on one database](#several-servers-on-one-database). |
| `REDIS_REQUIRED` | `false` | `true` makes a missing Redis fatal. |

The ERP uses the host's database. `ERP_DATABASE_URL` is retired, and the host does not start while it is set unless `ERP_ENABLED=false`.

[Tenancy and row-level security](ARCHITECTURE.md#tenancy-and-row-level-security) explains the three roles.

### Several servers on one database

Several server processes can serve the same database. They find each other by themselves; there is nothing to switch on. Through PostgreSQL `LISTEN`/`NOTIFY`, or Redis when `REDIS_URL` is set ([`internal/platform/cluster`](../backend/internal/platform/cluster)), each tells the others:

- a change to a record, so people connected to another server see it at once
- who is online and who has a document open
- a sign-out, a suspended workspace, a changed role, a tax rule or a switched app, so no server goes on using what it remembered
- how often a rate-limited address, person or workspace was counted, twice a second, so a limit holds for all servers together

The one-time tickets that open a live connection are kept in `ws_tickets`, or in Redis, so the connection may reach any server.

Each process keeps one connection of its own for listening, on top of its pool. `DATABASE_URL` has to reach PostgreSQL directly or through a session pooler: with a pooler that hands out a connection per transaction, nothing arrives and `cluster.connection_lost` is logged once a minute. A server that lost the connection reconnects, forgets what it remembered and closes its live connections, so browsers connect again and read everything anew. A server that is alone sends only sign-outs and the like, which cost one short query each.

The host's own parts are not covered: the Learn API's rate limits count per process, the document relay needs one replica (see `docs/DEPLOYMENT.md` in linear-bits), and live interviews need Redis.

## Workspaces and access

| Setting | Default | Effect |
| --- | --- | --- |
| `ERP_MAX_OWNED_WORKSPACES` | `5` | Company workspaces one person may own. |
| `PORT` / `HTTP_PORT` | `8081` | Standalone listen port. `HTTP_PORT` takes precedence over `PORT` when both are set. |
| `HTTP_TRUSTED_PROXY_COUNT` | `0` | Number of trusted rightmost `X-Forwarded-For` proxy hops when standalone. |
| `ERROR_TYPE_BASE_URL` | `https://errors.example.com/` (standalone) / host-managed (embedded) | Prefix for RFC 7807 `type` URIs. Empty leaves Core's base URL unchanged when embedded. |
| `CORE_API_URL` / `CORE_PLATFORM_URL` | unset | Core Platform private-network origin (`CORE_API_URL` takes precedence). When set together with `INTERNAL_SERVICE_JWT_SECRET`, standalone `erp-server` wires `erp.OpenStandalone` for Core cookie session resolution and domain-event forwarding alongside local JWT auth. |
| `INTERNAL_SERVICE_JWT_SECRET` | unset | Shared HS256 secret (min 16 bytes) matching Core Platform for `/api/internal/v1/*` service tokens. |
| `ERP_API_DOCS_ENABLED` | `false` | Serves `/docs` and `/openapi.json` on the host. `API_DOCS_ENABLED` does the same on the host and the standalone server. |
| `POS_DEVICE_TTL_DAYS` | `30` | How long a paired till stays paired. |
| `POS_NETWORK_PRINTER` | off (Docker shop: `true`) | Lets a till print through this server to a receipt or kitchen printer on its private network, ports 9100 to 9109. Turn it on only when the server runs inside the shop. |
| `POS_SESSION_TTL_MINUTES` | `30` | How long a cashier's sign-in lasts without activity. The till renews it while the cashier is active. |
| `RATE_LIMIT_PER_MIN` | `1200` | API requests allowed each minute from one client address. |
| `API_KEY_RATE_LIMIT_PER_MIN` | `300` | Requests one API key may make each minute. A key can be given less when it is made, never more. `0` leaves only the keys that have a limit of their own. |

Whether members may create their own workspaces is a host feature flag, `erp_self_serve_workspaces`. It is off by default. The host's [ERP flag guide](https://github.com/LinearBits/linear-bits/blob/main/backend/shared/erpcontract/README.md) describes it and the `erp` switch.

## Files, email and background work

| Setting | Default | Effect |
| --- | --- | --- |
| `STORAGE_PROVIDER` | `local` | `local` or `s3`. |
| `FILE_UPLOAD_DIR` | `./uploads` | Where local uploads go. |
| `FILE_UPLOAD_MAX_MB` | `50` | Largest upload. |
| `ATTACHMENT_MAX_MB` | `20` | Largest file kept with a record. These files are stored under `private/`, have no public address, and are downloaded only by people who may open the record. |
| `OUTBOX_POLL_INTERVAL_MS` | `5000` | How often queued domain events are delivered. |
| `JOBS_ON_HOLD` | none | Nightly jobs that do not start by themselves, separated by commas, for example `subscription-renewals,depreciation-run`. An operator can still start one with **Run now** on the platform console's Health tab. The server does not start with a name it does not know. |
| `SCHEDULED_REPORTS_ENABLED` | `false` | Emails one report of one company to fixed addresses, as a readable email with its tables as CSV files. Needs `SCHEDULED_REPORTS_TENANT_ID` and `SCHEDULED_REPORTS_RECIPIENTS`. Companies set up their own schedules in the app (Reports > Email schedules), which need only outbound email. |
| `AUDIT_RETENTION_DAYS` | `2557` | How long audit entries are kept, 7 years by default and never less than 365 days. A workspace can choose its own period. See [Audit log](archival.md). |
| `ARCHIVAL_ENABLED` | `false` | Moves old rows of the tables named in `ARCHIVAL_TABLES` to archive tables. The audit log screen still shows them. |
| `ARCHIVAL_TABLES` | `audit_logs` | Tables to archive. Each needs a `<table>_archive` table. |
| `ARCHIVAL_RETENTION_DAYS` | `365` | How old a row is before it moves. |
| `ARCHIVAL_INTERVAL_HOURS` | `24` | How often rows are moved. |
| `BACKUP_MAX_AGE_HOURS` | `36` on a shop's own install (`SINGLE_UNIT`), `192` elsewhere | How old the newest good backup may be before the app warns. The backups run outside the app and report to the `backup_runs` table. |
| `SOFT_DELETE_RETENTION_DAYS` | `90` | How long soft-deleted rows are kept before they are purged. |
| `WORKSPACE_EXPORT_KEEP_DAYS` | `7` | How long an owner can download a copy of the workspace before its file is removed. |
| `WORKSPACE_DELETION_GRACE_DAYS` | `30` | How long an owner can restore a deleted workspace, from 7 to 365 days. A change counts for later deletions. |
| `WORKSPACE_ERASURE_ENABLED` | `false` | Erases deleted workspaces for good once that time is over. See below. |

### Daily exchange rates

At 00:15 UTC the `exchange-rates` job imports [Frankfurter reference rates](https://frankfurter.dev/) for active companies with Finance enabled. No API key is needed. Allow outbound HTTPS to `api.frankfurter.dev`. The server requests one USD history for all workspaces, sending only dates and the reference currency.

Each active currency in the company's catalog is paired with the company base currency. Both sides use the latest common publication date in the last week, up to the company's local day. A rate already recorded for that date in either direction takes precedence. Later dates get separate entries. Check **Finance → Exchange rates** for the source and date. Where a specific bank or statutory rate is required, enter or edit the rate for that date.

The scheduler catches up after downtime and retries failed runs. An unavailable quote leaves existing history and age limits in force. To pause imports, add `exchange-rates` to `JOBS_ON_HOLD`. Operators can use **Run now** in the platform console's Health tab.

### Erasing deleted workspaces

Deleting a workspace closes it at once and keeps its data. The owner can restore it from their list of workspaces until the date they were shown. An operator can restore it until erasing starts, under Tenants in the platform console.

Nothing is erased until you set `WORKSPACE_ERASURE_ENABLED=true`. From then on a job runs at 03:40 UTC every night and removes the rows and files of every company workspace whose time to be restored is over, including the ones deleted before you switched it on. **This cannot be undone.** Before you switch it on:

1. Check that your database and file backups work, and know how long they keep the old data.
2. Open Deleted Workspaces in the platform console. It lists each workspace and what erasing it would remove.
3. Put a workspace on hold when its data has to stay, for example during a dispute.

The job writes what it is about to remove before it removes anything. If it stops halfway, it goes on the next night. It keeps an empty tenant row, the deletion record and the billing history. A workspace put on hold while it is being erased stops there, and can no longer be restored.

When embedded, the ERP sends mail through the host's mail service if the host has one configured.

Mail to a company's customers (such as ticket replies) waits in `outbound_emails` and leaves within seconds. A mail that fails is tried again for up to 48 hours. It goes out in the company's name from the configured sender address, and answers go to the email address on the company profile, so fill that in. Sent mail is removed from the table after 90 days.

Every workspace shares the installation's sending address, so what each sends from it has limits: `WORKSPACE_MAIL_DAILY_LIMIT` (2000 emails a day in UTC, counted for each recipient; `0` for no limit) and `MAIL_RESERVED_SENDER_NAMES` (`ERP Escape,LinearBits`; separated by commas, `none` for no names). A company whose name contains a reserved one, or a look-alike of it, cannot send from that address. A mail over the limit that waits in `outbound_emails` leaves after midnight UTC, and one a person sends on the spot is refused with the reason. Sign-in, invitation and notification mail is not counted.

A company can send through its own mail server instead: Settings > Company email. It is used once a test mail went through it, for everything the company sends to people, and the two limits above do not hold for it. Sign-in and invitation mail stays with the installation's mail, which has to be set up either way. The password is sealed with `APP_ENCRYPTION_KEY`. The server must have a public address and take encrypted connections on port 465, 587 or 2525.

Email campaigns (Customers > Email campaigns) go only through a company's own server, and only when `APP_BASE_URL` is set, since each mail carries a link to stop the next one. A job writes up to 50 mails a minute for each campaign, up to the number a day the company set with its server. A campaign that counts opens and clicks puts addresses under `APP_BASE_URL` (`/api/v1/public/campaign-mail/...`) in its mail, so that address must be reachable from the internet for as long as readers may open the mail. A proxy or load balancer in front of the server sees those addresses in its own log; keep such logs as you keep other customer data.
### Pages a company shows its customers

A company switches these on for itself. All are off by default.

| Page | Switched on in | What it opens |
| --- | --- | --- |
| `/erp/book/<link>` | Bookings > Online booking | Free times a visitor can book. |
| `/erp/shared#<token>` | Settings > Sales & CRM > Links for customers | One quotation, order, invoice, credit note or statement. The same place sets how many days a link works (30 by default) and what an invoice says about how to pay. |
| `/erp/my/<link>` | Customers > Customer page | A customer's own invoices, orders, purchases, points and support tickets, after they open a one-time link emailed to the address on their card. Needs email to be set up. While the page is open, only somebody who may see invoices, orders and sales changes that address or merges two customers. |

Their addresses start with `APP_BASE_URL`, which the host sets from its own public address. Without it no link is made. The database keeps only the hash of a secret link, and the web server's log never sees the link: it travels after the `#` and in request bodies. The code they share is [`internal/platform/publicpage`](../backend/internal/platform/publicpage).

## Assistant

The assistant and other AI features stay unavailable until a provider key is set.

| Setting | Effect |
| --- | --- |
| `AI_PROVIDER` | `anthropic`, `gemini` or `openai`. Empty uses the first with a key, in the order Gemini, OpenAI, Anthropic. |
| `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`, `OPENAI_API_KEY` | Provider keys. |
| `ANTHROPIC_MODEL`, `GEMINI_MODEL`, `OPENAI_MODEL` | Model overrides. Defaults are in `config_raw.go`. |

## Commands

These apply to the tools in [`backend/cmd`](../backend/README.md#commands).

| Setting | Used by | Effect |
| --- | --- | --- |
| `MIGRATIONS_DIR` | `migrate` | Migration directory, when it is not found from the working directory. |
| `MIGRATE_TIMEOUT` | `migrate` | Longest run, as a duration such as `45m`. Default `30m`. |
| `HTTP_PORT` | `server` | Standalone port. Default `8081`. |
| `MCP_ALLOW_WRITES` | `mcp` | `1` allows writes to a local database. |

Test databases have their own variables. See [PostgreSQL tests](DEVELOPMENT.md#local-postgresql-tests). The ML service has separate settings in its [guide](../ml/services/erp/README.md#configuration).

## Error messages

| Message | Cause | Fix |
| --- | --- | --- |
| `erp runtime not compiled into this binary` | `ERP_ENABLED=true` on a host built without `-tags erp_embedded` | Rebuild with the tag, or set `ERP_ENABLED=auto`. |
| `ERP_DATABASE_URL is retired` | The old separate-database setting is present | Remove it. The ERP uses `DATABASE_URL`. |
| `APP_ENCRYPTION_KEY is required` | No encryption key | Run `openssl rand -hex 32` and set the result. |
| `JWT_SECRET is required` | No signing secret | Set one, or `ALLOW_EPHEMERAL_JWT=1` for a disposable development process. |
| `no RLS bypass pool is configured (RLS_BYPASS_DATABASE_URL)` | Cross-tenant work has no role to run on | Create the bypass role and set the URL. |
| `erp_not_mounted` in an API response | The host is running without an ERP runtime | Check the host's startup log for lines that begin with `erp`. |
