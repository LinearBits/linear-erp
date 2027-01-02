---
sidebar_position: 10
---

# Capabilities, Hooks & Cross-Suite Flows

Linear ERP enforces strict module isolation: backend packages under `backend/internal/modules/` never import one another, and frontend modules under `web/modules/` never import siblings. Cross-suite coordination happens exclusively through four explicit mechanisms.

## 1. Capability Contracts (`plugincaps`)

Modules declare exported interfaces (`Provides`), mandatory intra-suite/kernel requirements (`Requires`), and optional cross-suite ports (`Uses`):

- **Runtime Resolution (`pluginkit.Resolve`)**: Looks up the capability provider for the active request and tenant. When a tenant disables an optional app, `Resolve` returns unavailable so the caller degrades safely.
- **Undo & Settlement Resolution (`pluginkit.ResolveToUndo`)**: Even if a workspace disables an app later, voids, returns, and employee departures still reach the provider to reverse stock, points, or bookings created while the app was active.

## 2. Record Extensions (`Extends` & `recordExtensions`)

- **Backend (`internal/platform/extensions`)**: A module declares `.Extends("<entity>", extensions.Before, extensions.After)`. `before` hooks run inside the write transaction (5s timeout) and can refuse the save; `after` hooks run post-commit. Example: `loyalty` attaches to `customer` to award welcome points and block archiving customers with unspent points.
- **Frontend (`recordExtensions` in `module.ts`)**: Modules inject lazy `panel`, `tab`, or `action` UI extensions onto another module's record sheet (`RecordPanels`, `RecordTab`, `RecordActions`).

## 3. Company Business Rules (`rulehooks`)

Before any generic entity write (`record.<type>.<moment>`) or registered function action (`action.<function>`), `rulehooks` evaluates published decision tables/trees. A refusal aborts the transaction with HTTP `422` and links the user directly to the governing rule.

## 4. Transactional Event Outbox (`events`)

Writes enqueue `events.Event` rows into `event_outbox` inside the business transaction. Subscribers decorated with `events.WithSubscriberPluginGate` check tenant/company enablement before executing side effects such as commission accruals, loyalty points, inventory reservations, or outbound webhooks.
