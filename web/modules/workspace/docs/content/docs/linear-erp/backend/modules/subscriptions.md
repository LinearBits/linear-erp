---
sidebar_position: 1
---

# Subscription Billing Module

Documentation for the `subscriptions` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `subscriptions` module manages recurring customer subscription plans, member enrollments, automated period invoicing, grace periods, and dunning escalation.

### Recurring Billing & Dunning

- **Plans & Subscriptions (`SubscriptionPlan`, `CustomerSubscription`)**: Supports monthly/annual plans with trial windows, payment terms, and explicit lifecycle commands (`activateSubscription`, `pauseSubscription`, `resumeSubscription`, `cancelSubscription`).
- **Automated Renewal & Dunning**: A daily job generates due-period invoices (optionally emailed automatically) and transitions unpaid past-grace subscriptions to overdue, asking `subscriptions.dunning_policy` each day whether to email reminders, pause, or cancel.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `subscriptions` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/subscriptions`) |
| **Frontend Module(s)** | Subscriptions (`/erp/subscriptions`) |
| **Source Directory** | `backend/internal/modules/subscriptions` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `SubscriptionPlan` | `subscription_plans` | Read / Write | 27 | default: `draft` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `CustomerSubscription` | `customer_subscriptions` | Read / Write | 36 | default: `pending` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `plan_id`, `cancelled_at` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `activateSubscription` | Mutating | `id` |
| `pauseSubscription` | Mutating | `id` |
| `resumeSubscription` | Mutating | `id` |
| `cancelSubscription` | Mutating | `id`, `reason` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/subscriptions/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `customersubscription` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `subscriptions.dunning_policy` (**Subscription dunning policy**) — What happens to a subscription with an unpaid invoice: ask the customer again, wait, pause or cancel. The built-in version is an example: only your own writes to the customer, pauses or cancels. Without one the subscription turns overdue after the grace days in Settings, Finance, and is not billed again until it is paid.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: None
- **Uses (Optional)**: `CapFinanceDocuments`, `CapFinanceLookup`, `CapInvoiceContacts`, `CapInvoiceEmails`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `customer_subscriptions`, `subscription_plans`
- **Personal Data (`PersonalData`) Tables**: `customer_subscriptions`
