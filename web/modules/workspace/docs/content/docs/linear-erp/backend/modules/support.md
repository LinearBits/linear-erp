---
sidebar_position: 1
---

# Customer Support Module

Documentation for the `support` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `support` module manages customer support cases and customer-facing help articles with SLA target calculation and escalation alerts.

### Support Cases, Help Articles & SLA Policies

- **Cases & Knowledge Articles (`SupportCase`, `SupportArticle`)**: Tracks customer issues alongside reusable help articles publishable for staff and self-service portals.
- **SLA Evaluation (`support.sla_policy`)**: Computes first-reply and resolution deadlines from priority, category, channel, and customer tier; recalculates deadlines on field changes and alerts assignees or escalated roles (`support_case.sla_breached`) when clocks expire.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `support` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/support`) |
| **Frontend Module(s)** | Support (`/erp/support`) |
| **Source Directory** | `backend/internal/modules/support` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `SupportCase` | `support_cases` | Read / Write | 28 | default: `open` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `assigned_to_id`, `priority` | `id`, `name`, `created_at`, `updated_at` |
| `SupportArticle` | `support_articles` | Read / Write | 21 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `category` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `escalateSupportCase` | Mutating | `id` |
| `resolveSupportCase` | Mutating | `id`, `resolution` |
| `closeSupportCase` | Mutating | `id`, `resolution` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/support/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `supportcase` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `support.sla_policy` (**Support SLA policy**) — When a ticket or a case has to be answered and solved, and which role hears of one that is late. The built-in version counts until you write your own. Under your own, a change to an open request moves its times, and escalating one tells the role you name.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `support_articles`, `support_cases`
- **Personal Data (`PersonalData`) Tables**: `support_cases`
