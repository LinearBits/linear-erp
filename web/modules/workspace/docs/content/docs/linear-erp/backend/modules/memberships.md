---
sidebar_position: 1
---

# Member Management Module

Documentation for the `memberships` backend module in **linear-erp** (CRM & Service Operations suite).

## Overview

The `memberships` module manages recurring membership tiers and enrolled customer memberships integrated with invoicing and tier policies.

### Tiers, Billing & Automatic Upgrades/Downgrades

- **Tiers & Enrollments (`MembershipTier`, `Member`)**: Each tier defines a fee, billing period, and discount perks. Selling or renewing a membership generates an invoice, extending `membership_periods` only once the invoice is issued (and rolling days back if voided or fully credited).
- **Policy Evaluation (`memberships.tier_policy`)**: Evaluated on new enrollments, renewals, sales, returns, and invoices to determine tier eligibility, discounts, and renewal grace periods—while never downgrading a member below a tier whose paid period is still active.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `memberships` |
| **Suite** | CRM & Service Operations (`crmops`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/memberships`) |
| **Frontend Module(s)** | Memberships (`/erp/memberships`) |
| **Source Directory** | `backend/internal/modules/memberships` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `MembershipTier` | `membership_tiers` | Read / Write | 24 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `Member` | `members` | Read / Write | 25 | `pending`, `active`, `inactive`, `suspended` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `membership_tier_id`, `expires_at` | `id`, `name`, `created_at`, `updated_at`, `expires_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `activateMembership` | Mutating | `id` |
| `suspendMembership` | Mutating | `id`, `reason` |
| `quoteMembership` | Read-only | `customer_id`, `id`, `membership_tier_id` |
| `sellMembership` | Mutating | `customer_id`, `idempotency_key`, `member_number`, `membership_tier_id`, `starts_on` |
| `renewMembership` | Mutating | `id`, `idempotency_key`, `membership_tier_id`, `starts_on` |
| `getMembershipPeriods` | Read-only | `id` |
| `moveMembersUp` | Mutating | — |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/memberships/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `member` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `memberships.tier_policy` (**Membership tier policy**) — Which tier a customer belongs on by points and spending, the discount it gives, and whether and how late a membership may be renewed. The built-in version is an example: without your own, the tiers themselves decide.

## Capabilities, Events & Tables

- **Provides**: `CapMembershipBilling`, `CapMembershipTiers`
- **Requires**: None
- **Uses (Optional)**: `CapLoyaltyPoints`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: `credit_note.issued`, `entity.status_changed`, `invoice.created`, `invoice.voided`, `return.completed`, `sale.created`, `sale.voided`
- **Owned Tables (`erp.*`)**: `members`, `membership_periods`, `membership_tiers`
- **Personal Data (`PersonalData`) Tables**: `members`
