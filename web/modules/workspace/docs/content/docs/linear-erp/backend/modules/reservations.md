---
sidebar_position: 1
---

# Table Reservations Module

Documentation for the `reservations` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `reservations` module manages dining/venue floor table layouts, customer table reservations, turn-time rules, and per-guest reservation deposits.

### Floor Layouts, Turn Times & Deposits

- **Table Layouts & Bookings (`TableLayout`, `Reservation`)**: Configures floor areas, table counts, and seat capacities alongside timed guest reservations.
- **Seating & Deposit Rules (`reservations.seating_policy`)**: Evaluates party size, weekday, hour, and floor area to assign `turn_minutes` (defaulting to 120 minutes) and required per-guest deposits (`takeReservationDeposit`, applied as store credit when seated or settled via `settleReservationDeposit` on cancellation/no-show). Optionally sends confirmation and reminder emails.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `reservations` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/reservations`) |
| **Frontend Module(s)** | Reservations (`/erp/reservations`) |
| **Source Directory** | `backend/internal/modules/reservations` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `Reservation` | `reservations` | Read / Write | 32 | `pending`, `draft`, `scheduled`, `confirmed`, `completed`, `cancelled`, `no_show` (default: `scheduled`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `table_layout_id`, `reservation_time`, `customer_id`, `deposit_status` | `id`, `name`, `created_at`, `updated_at`, `reservation_time` |
| `TableLayout` | `table_layouts` | Read / Write | 21 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `confirmReservation` | Mutating | `id` |
| `cancelReservation` | Mutating | `id`, `reason` |
| `markReservationNoShow` | Mutating | `id` |
| `listReservationMessages` | Read-only | `id` |
| `getReservationDeposit` | Read-only | `id` |
| `takeReservationDeposit` | Mutating | `id`, `idempotency_key`, `payment_method`, `register_id`, `session_id` |
| `settleReservationDeposit` | Mutating | `id`, `idempotency_key`, `outcome`, `payment_method`, `reason`, `register_id`, `session_id` |
| `waiveReservationDeposit` | Mutating | `id`, `reason` |
| `undoReservationDeposit` | Mutating | `id`, `idempotency_key`, `reason`, `register_id`, `session_id` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/reservations/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: Enforces entity/function permissions from its owning resource definitions or platform admin/authenticated checks.
- **Workflow Business Rules (`logic/catalog`)**:
  - `reservations.seating_policy` (**Reservation seating policy**) — How long a party keeps its table, when it may be marked a no-show, and which parties pay a deposit. Without your own version a table is kept two hours and nobody pays a deposit; when a party counts as a no-show is what the built-in one says.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapVisitDeposits`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `reservations`, `table_layouts`
- **Personal Data (`PersonalData`) Tables**: `reservations`
