---
sidebar_position: 1
---

# Helpdesk Tickets Module

Documentation for the `tickets` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `tickets` module manages helpdesk support tickets, internal vs. customer-visible comment threads, email reply delivery tracking, and SLA escalation.

### Helpdesk Workflows & Reply Tracking

- **Tickets & Comments (`Ticket`, `TicketComment`)**: Supports status transitions (`open -> in_progress -> resolved -> closed`), assignee notifications, and SLA escalation (`support.sla_policy`, `ticket.sla_breached`).
- **Customer Replies vs. Internal Notes**: Replies marked external are emailed once to the customer and display delivery status directly on the thread, while internal notes stay strictly private to workspace staff.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `tickets` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/tickets`) |
| **Frontend Module(s)** | Support (`/erp/support`) |
| **Source Directory** | `backend/internal/modules/tickets` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `Ticket` | `tickets` | Read / Write | 60 | default: `open` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `assigned_to_id`, `priority` | `id`, `name`, `created_at`, `updated_at` |
| `TicketComment` | `ticket_comments` | Read / Write | 29 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `ticket_id`, `author_id`, `email_status` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `escalateTicket` | Mutating | `id` |
| `resolveTicket` | Mutating | `id`, `resolution` |
| `closeTicket` | Mutating | `id`, `resolution` |
| `getTicketReplyTarget` | Read-only | `ticket_id` |
| `resendTicketReply` | Mutating | `id` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/tickets/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `ticketcomment` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `support.sla_policy` (**Support SLA policy**) — When a ticket or a case has to be answered and solved, and which role hears of one that is late. The built-in version counts until you write your own. Under your own, a change to an open request moves its times, and escalating one tells the role you name.

## Capabilities, Events & Tables

- **Provides**: `CapCustomerTickets`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `ticket_comments`, `tickets`
- **Personal Data (`PersonalData`) Tables**: `ticket_comments`, `tickets`
