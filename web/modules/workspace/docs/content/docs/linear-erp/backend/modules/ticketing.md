---
sidebar_position: 1
---

# Event Ticketing Module

Documentation for the `ticketing` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `ticketing` module manages event admission ticket types and issued attendee tickets integrated with `events`, POS checkout, and finance invoicing.

### Admission Tickets & Billing

- **Ticket Types & Issued Tickets (`TicketType`, `IssuedTicket`)**: Configures capacities, prices, and sale windows for events (`events` module) and manages ticket issuance, redemption at check-in, and voiding (`issueTicket`, `redeemTicket`, `voidTicket`).
- **Checkout & Invoice Integration**: When ticket lines appear on a till sale or finance invoice, `ticketing` bills and issues/reverses the admission tickets in the same transaction and announces ticket events to workflows. *(Note: internal/customer helpdesk tickets live separately in `tickets`.)*

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `ticketing` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/ticketing`) |
| **Frontend Module(s)** | Events (`/erp/events`) |
| **Source Directory** | `backend/internal/modules/ticketing` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `TicketType` | `ticket_types` | Read / Write | 24 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `event_id`, `product_id` | `id`, `name`, `created_at`, `updated_at` |
| `IssuedTicket` | `issued_tickets` | Read-only | 31 | default: `issued` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `ticket_type_id`, `event_id`, `customer_id`, `ticket_code`, `sale_id`, `invoice_id` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `issueTicket` | Mutating | — |
| `redeemTicket` | Mutating | `id` |
| `voidTicket` | Mutating | `id`, `reason` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/ticketing/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `issuedticket` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapTicketBilling`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapInventoryStock`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `issued_tickets`, `ticket_types`
- **Personal Data (`PersonalData`) Tables**: `issued_tickets`
