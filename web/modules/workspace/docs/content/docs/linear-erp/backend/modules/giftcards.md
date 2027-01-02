---
sidebar_position: 1
---

# Gift Cards Module

Documentation for the `giftcards` backend module in **linear-erp** (Commerce & POS suite).

## Overview

The `giftcards` module issues, tops up, redeems, verifies, replaces, and recognizes breakage on store gift cards with an immutable balance ledger.

### Card Lifecycle & Breakage

- **Issuance, Top-Up & Redemption (`GiftCard`, `GiftCardLedger`)**: Cards can be issued directly (`POST /api/v1/giftcards/issue`), sold at checkout, topped up (`POST .../load`), redeemed atomically (`ChargeAtomic`), refunded, or replaced (`ReplaceCard`) with optional PIN verification (`gift_card_pins`).
- **Rule Enforcement**: Evaluates `promotions.gift_card.rules` before allowing a card to pay at checkout.
- **Breakage Recognition**: A background job (`breakage_job`) identifies expired unused balances (`BreakageCandidates`) for accounting breakage recognition (`POST /api/v1/giftcards/breakage`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `giftcards` |
| **Suite** | Commerce & POS (`commerce`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Root (`/api/v1`) · custom prefix `/giftcards` |
| **Frontend Module(s)** | Gift cards (`/erp/giftcards`) |
| **Source Directory** | `backend/internal/modules/giftcards` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `GiftCard` | `gift_cards` | Read / Write | 28 | default: `active` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `card_number` | `id`, `name`, `created_at`, `updated_at`, `issued_date` |
| `giftcardtransaction` | `gift_card_transactions` | Read-only | 19 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `gift_card_id` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

This module registers no generic `/api/v1/functions/*` commands.

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/giftcards/balance/{code}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/giftcards/breakage` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/giftcards/breakage/reviewed` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/giftcards/issue` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/giftcards/load/{code}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/giftcards/outstanding` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/giftcards/replace/{id}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/giftcards/reset-pin/{id}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/giftcards/verify` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `giftcard` (create, read, update, delete, list, charge); `giftcard_ledger` (create, read, list)
- **Workflow Business Rules (`logic/catalog`)**:
  - `promotions.gift_card.rules` (**Gift card redemption rules**) — Whether a gift card may pay for a sale, by how much is taken from it and what the sale comes to.

## Capabilities, Events & Tables

- **Provides**: `CapGiftCard`
- **Requires**: `CapAuthorization`, `CapPOSSessionOps`
- **Uses (Optional)**: `CapFinancePost`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `gift_card_pins`, `gift_card_transactions`, `gift_cards`
- **Personal Data (`PersonalData`) Tables**: `gift_cards`
