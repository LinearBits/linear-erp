---
sidebar_position: 1
---

# Event Management Module

Documentation for the `events` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `events` module manages scheduled company events and multi-session agendas that pair with `ticketing` for admission sales.

### Event & Session Lifecycle

- **Events (`Event`)**: Tracks event metadata, venue, dates, and capacity through explicit lifecycle transitions (`scheduleEvent`, `publishEvent`, `startEvent`, `completeEvent`, `cancelEvent`).
- **Sessions (`EventSession`)**: Breaks multi-part events into individual timed sessions with time-window validation (`ValidateEventTimesUpdate`).
- **Cross-Module Cancellation**: Cancelling an event cancels all open sessions and voids any unused admission tickets registered in `ticketing`.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `events` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/events`) |
| **Frontend Module(s)** | Events (`/erp/events`) |
| **Source Directory** | `backend/internal/modules/events` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `Event` | `events` | Read / Write | 27 | default: `draft` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `EventSession` | `event_sessions` | Read / Write | 27 | default: `scheduled` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `event_id` | `id`, `name`, `created_at`, `updated_at`, `starts_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `scheduleEvent` | Mutating | `id` |
| `publishEvent` | Mutating | `id` |
| `startEvent` | Mutating | `id` |
| `completeEvent` | Mutating | `id` |
| `cancelEvent` | Mutating | `id`, `reason` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/events/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `event` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: None
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `event_sessions`, `events`
- **Personal Data (`PersonalData`) Tables**: None declared
