---
sidebar_position: 1
---

# Webhooks Module

Documentation for the `webhooks` backend module in **linear-erp** (Automation & AI suite).

## Overview

The `webhooks` module manages outbound HTTP webhook subscriptions, SSRF-validated delivery workers, retries with exponential backoff, and dead-letter inspection/replay.

### Reliable Outbound Event Delivery

- **Subscriptions & Security (`Webhook`)**: Registered via `registerWebhook`/`updateWebhook` (generic writes cannot alter URLs or signing secrets). Destinations are validated against SSRF rules (`ValidateWebhookURL`, `SafeHTTPClient`), and payloads are signed with per-subscription secrets.
- **Delivery Queue, Backoff & Dead Letters (`WebhookDeliveryQueue`, `WebhookLog`, `plugin_webhook_dead_letters`)**: Subscribes to the event bus, claims pending items safely (`ClaimPendingQueueItems`), bounds response reading (`64 KiB`), retries failures with configurable backoff/budgets, and lets operators test endpoints (`sendTestWebhook`) or replay dead-letter items (`retryDeadLetter`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `webhooks` |
| **Suite** | Automation & AI (`automation`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/webhooks` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `webhook` | `webhooks` | Read-only | 12 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `webhooklog` | `webhook_logs` | Read-only | 16 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `webhookdeliveryqueue` | `webhook_delivery_queue` | Read-only | 15 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `registerWebhook` | Mutating | `company_id`, `events`, `name`, `secret`, `tenant_id`, `url` |
| `listWebhooks` | Read-only | `company_id`, `page`, `query`, `size`, `sort`, `tenant_id`, `webhook_id` |
| `updateWebhook` | Mutating | `events`, `name`, `secret`, `status`, `url`, `webhook_id` |
| `deleteWebhook` | Mutating | `webhook_id` |
| `getWebhookLogs` | Read-only | `log_id`, `outcome`, `page`, `query`, `size`, `sort`, `summary`, `webhook_id` |
| `listDeadLetterLogs` | Read-only | `company_id`, `page`, `size`, `tenant_id` |
| `retryDeadLetter` | Mutating | `log_id` |
| `sendTestWebhook` | Mutating | `event`, `webhook_id` |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/webhooks/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `webhook` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapWebhooksDelivery`
- **Requires**: None
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: `*`
- **Owned Tables (`erp.*`)**: `plugin_webhook_dead_letters`, `webhook_delivery_queue`, `webhook_logs`, `webhooks`
- **Personal Data (`PersonalData`) Tables**: None declared
