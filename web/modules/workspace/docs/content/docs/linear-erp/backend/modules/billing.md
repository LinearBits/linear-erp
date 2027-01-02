---
sidebar_position: 1
---

# Billing Module

Documentation for the `billing` backend module in **linear-erp** (Platform Kernel suite).

## Overview

The `billing` module connects Linear ERP workspaces to platform subscription plans, Stripe Checkout, Stripe Customer Portal, payment methods, invoices, and webhook reconciliation.

### Plan Enforcement & SaaS Revenue

- **Platform Plans (`platform_plans`)**: Configures included ERP modules and optional workspace ceilings (`people_limit`, `company_limit`, `till_limit`). Empty limits mean unlimited until configured by a platform operator.
- **Stripe Lifecycle (`/api/v1/billing/*`)**: Creates Stripe customers, Checkout sessions (`POST /api/v1/billing/checkout`), and Customer Portal sessions (`POST /api/v1/billing/portal`), syncs payment methods and invoices, and deduplicates webhook deliveries (`stripe_webhook_events`) via `POST /api/v1/public/billing/webhooks/stripe`.
- **Plan Entitlements**: Workspace plans gate which optional modules a workspace administrator can re-enable and enforce member/company/till counts inside transactional locks.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `billing` |
| **Suite** | Platform Kernel (`kernel`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Core (`MountAtRoot`) · custom prefix `/billing` |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/billing` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `platformListPlans` | Read-only | — |
| `platformSavePlan` | Mutating | `code`, `company_limit`, `create`, `currency`, `description`, `display_order`, `included_modules`, `is_active`, `name`, `people_limit`, `price_monthly_cents`, `price_yearly_cents` (+3 more) |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `POST` | `/api/v1/billing/checkout` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/billing/customer` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/billing/invoices` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/billing/payment-methods` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/billing/plans` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/billing/portal` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/billing/subscription` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/public/billing/webhooks/stripe` | Public (`unauthenticated / token`) |

## Permissions & Business Rules

- **Declared Permissions**: `billing` (view, edit)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `platform_plans`, `stripe_customers`, `stripe_invoices`, `stripe_payment_methods`, `stripe_subscriptions`, `stripe_webhook_events`
- **Personal Data (`PersonalData`) Tables**: None declared
