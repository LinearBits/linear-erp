---
sidebar_position: 1
---

# Promotions Engine Module

Documentation for the `promotions` backend module in **linear-erp** (Commerce & POS suite).

## Overview

The `promotions` module defines promotional discount campaigns and governs how rules stack and apply across POS checkout and sales quotes/orders.

### Campaigns & Stacking Rules

- **Promotions (`Promotion`)**: Configures discount types (percentage, fixed amount, buy-X-get-Y, minimum spend), effective windows, eligible products/categories/customer segments, and usage caps.
- **Lifecycle & Rule Engine**: Controlled via explicit transitions (`launchPromotion`, `pausePromotion`, `resumePromotion`, `expirePromotion`, `cancelPromotion`). During checkout or quoting, `promotions.apply` and `promotions.stack_policy` determine which active promotions apply and how multiple offers combine.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `promotions` |
| **Suite** | Commerce & POS (`commerce`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/promotions`) |
| **Frontend Module(s)** | Promotions (`/erp/promotions`) |
| **Source Directory** | `backend/internal/modules/promotions` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `Promotion` | `promotions` | Read / Write | 39 | default: `draft` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `promotion_type`, `applies_to`, `starts_at`, `ends_at` | `id`, `name`, `created_at`, `updated_at`, `priority`, `starts_at`, `ends_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `launchPromotion` | Mutating | `id` |
| `pausePromotion` | Mutating | `id` |
| `resumePromotion` | Mutating | `id` |
| `expirePromotion` | Mutating | `id` |
| `cancelPromotion` | Mutating | `id` |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/promotions/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: Enforces entity/function permissions from its owning resource definitions or platform admin/authenticated checks.
- **Workflow Business Rules (`logic/catalog`)**:
  - `promotions.stack_policy` (**Promotion stack policy**) — Whether a cart gets every promotion it qualifies for, or only the one that takes off the most.
  - `promotions.apply` (**Promotion apply**) — How much the promotions of a cart may take off together, and whether they count by themselves or only with their coupon code.
  - `promotions.gift_card.rules` (**Gift card redemption rules**) — Whether a gift card may pay for a sale, by how much is taken from it and what the sale comes to.

## Capabilities, Events & Tables

- **Provides**: `CapPromotionsLookup`
- **Requires**: None
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `promotions`
- **Personal Data (`PersonalData`) Tables**: None declared
