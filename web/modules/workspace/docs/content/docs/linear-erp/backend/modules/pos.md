---
sidebar_position: 1
---

# POS Module

Documentation for the `pos` backend module in **linear-erp** (Commerce & POS suite).

## Overview

The `pos` module runs retail and hospitality point-of-sale operations: registers, cashier shifts, cash drawer movements, kitchen/order tickets, offline checkout sync, and public online ordering.

### Registers, Shifts, Hospitality & Online Ordering

- **Registers & Sessions (`Register`, `CashierSession`, `CashMovement`)**: Opens/closes shifts (evaluating `pos.session.open` and `pos.session.close`), records cash in/out/drops, reconciles counted tenders vs. expected totals (`EndOfDaySnapshot`), and resolves cost centers from the register's warehouse.
- **Checkout & Hospitality (`KitchenTicket`, `Printer`, `PosTerminalConfig`)**: Evaluates `pos.checkout.validate` and `pos.overring.policy` on voids, price overrides, and large discounts; routes kitchen tickets to station printers by order type; and syncs offline POS transactions safely.
- **Public Online Ordering (`pos/online`, `/erp/order/<link>`)**: Serves restaurant/retail menus (`online_order_pages`), creates orders (`online_orders`), supports live Web Push notifications (`subscribeOnlineOrderPush`), and completes settlement at the till.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `pos` |
| **Suite** | Commerce & POS (`commerce`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Point of sale (`/erp/pos`) |
| **Source Directory** | `backend/internal/modules/pos` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `register` | `registers` | Read / Write | 39 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `cashiersession` | `cashier_sessions` | Read-only | 40 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `register_id`, `opened_at`, `closed_at` | `id`, `name`, `created_at`, `updated_at`, `opened_at`, `closed_at`, `timestamp` |
| `cashmovement` | `cash_movements` | Read-only | 30 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `session_id` | `id`, `name`, `created_at`, `updated_at`, `timestamp`, `transaction_date` |
| `cashierledger` | `cashier_ledgers` | Read-only | 34 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `cashier_id`, `session_id`, `transaction_date` | `id`, `name`, `created_at`, `updated_at`, `transaction_date` |
| `cashtransactionreason` | `cash_transaction_reasons` | Read / Write | 19 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `display_order` |
| `posterminalconfig` | `pos_terminal_configs` | Read / Write | 32 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `employee_id`, `register_id` | `id`, `name`, `created_at`, `updated_at` |
| `endofdaysnapshot` | `end_of_day_snapshots` | Read-only | 19 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `session_id`, `snapshot_date` | `id`, `name`, `created_at`, `updated_at`, `snapshot_date` |
| `posmodifiergroup` | `pos_modifier_groups` | Read / Write | 17 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `display_order` |
| `posmodifieroption` | `pos_modifier_options` | Read / Write | 13 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `group_id`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `display_order` |
| `poskitchenticket` | `pos_kitchen_tickets` | Read-only | 25 | `new`, `in_prep`, `ready`, `served`, `cancelled` (default: `new`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `register_id`, `session_id`, `table_layout_id`, `station`, `course` | `id`, `name`, `created_at`, `updated_at`, `fired_at` |
| `poskitchenticketitem` | `pos_kitchen_ticket_items` | Read-only | 18 | `new`, `in_prep`, `ready`, `served`, `cancelled` (default: `new`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `ticket_id`, `seat_number`, `course` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `getPosInitData` | Read-only | `brand_id`, `category_id`, `company_id`, `mode`, `page`, `register_id`, `search`, `size`, `tenant_id` |
| `getPosTerminalConfig` | Read-only | `register_id` |
| `savePosTerminalConfig` | Mutating | `cart_settings`, `display_settings`, `favorite_categories`, `favorite_products`, `keyboard_shortcuts`, `payment_settings`, `register_id` |
| `getProductVariants` | Read-only | `company_id`, `product_id`, `register_id`, `tenant_id` |
| `resolvePosRegisterContext` | Read-only | `company_id`, `register_id`, `tenant_id` |
| `getPosUsers` | Read-only | `company_id`, `page`, `size`, `tenant_id` |
| `adjustRegisterCash` | Mutating | `amount`, `approval_token`, `idempotency_key`, `movement_type`, `notes`, `reason`, `register_id`, `session_id` |
| `getSessions` | Read-only | `cashier_id`, `company_id`, `page`, `register_id`, `size`, `status`, `tenant_id` |
| `recordPosProductClick` | Mutating | `company_id`, `product_id`, `tenant_id` |
| `openPosSession` | Mutating | `approval_token`, `cashier_id`, `opening_balance`, `register_id`, `session_data` |
| `sessionOperations` | Mutating | — |
| `evaluateOverringPolicy` | Read-only | `amount`, `cashier_role`, `operation` |
| `evaluateDiscountApproval` | Read-only | `discount_pct`, `role`, `sale_total` |
| `evaluatePosReturnPolicy` | Read-only | `item_count`, `reason`, `return_value`, `sale_age_days` |
| `evaluatePosCheckoutValidate` | Read-only | `amount_received`, `cart_total`, `channel`, `customer_id`, `item_count`, `payment_amounts`, `payment_method` |
| `evaluatePosSessionOpenPolicy` | Read-only | `cashier_id`, `cashier_role`, `opening_float`, `register_id` |
| `evaluatePosSessionClosePolicy` | Read-only | `counted_cash`, `expected_cash`, `forced`, `recount_confirmed`, `session_id` |
| `requestPosRemoteApproval` | Mutating | `approval_action`, `approval_amount`, `approval_discount_pct`, `approval_resource_id`, `metadata` |
| `decidePosRemoteApproval` | Mutating | `approval_action`, `approval_amount`, `approval_resource_id`, `approver_name`, `decision`, `id`, `reason` |
| `claimPosRemoteApproval` | Mutating | `cancel`, `id` |
| `getPosFeatureSwitches` | Read-only | — |
| `setPosFeatureSwitches` | Mutating | `customer_display`, `discounts`, `gift_cards`, `hospitality_mode`, `returns`, `salesperson` |
| `fireKitchenTicket` | Mutating | `course`, `fired_by_name`, `guest_count`, `items`, `notes`, `order_type`, `register_id`, `sale_id`, `session_id`, `station`, `table_label`, `table_layout_id` |
| `updateKitchenTicketStatus` | Mutating | `complete`, `status`, `ticket_id` |
| `bumpKitchenTicket` | Mutating | `complete`, `status`, `ticket_id` |
| `recallKitchenTicket` | Mutating | `complete`, `status`, `ticket_id` |
| `getActiveKitchenTickets` | Read-only | `include_served`, `register_id`, `station`, `table_layout_id` |
| `listTableChecks` | Read-only | — |
| `splitCheckBySeat` | Read-only | `currency`, `items`, `mode`, `prices_include_tax`, `seats` |
| `settleKitchenTickets` | Mutating | `mark_served`, `sale_id`, `table_label`, `table_layout_id`, `ticket_ids` |
| `printToShopPrinter` | Mutating | `data`, `host`, `port` |
| `getOnlineOrderPage` | Read-only | — |
| `saveOnlineOrderPage` | Mutating | `category_ids`, `delivery`, `delivery_product_id`, `hours`, `link`, `message`, `min_order`, `open`, `payment`, `prep_minutes`, `product_ids`, `sold_out_ids` (+2 more) |
| `replaceOnlineOrderLink` | Mutating | — |
| `listOnlineOrders` | Read-only | `register_id` |
| `acceptOnlineOrder` | Mutating | `minutes`, `order_id`, `register_id`, `session_id` |
| `declineOnlineOrder` | Mutating | `order_id`, `reason`, `register_id`, `session_id` |
| `markOnlineOrderReady` | Mutating | `order_id`, `register_id`, `session_id` |
| `refundOnlineOrder` | Mutating | `order_id`, `register_id`, `session_id` |
| `listOnlineOrderMessages` | Read-only | `order_id`, `register_id` |
| `getOnlineOrderPushConfig` | Read-only | `endpoint` |
| `subscribeOnlineOrderPush` | Mutating | `auth`, `endpoint`, `p256dh`, `register_id`, `user_agent` |
| `unsubscribeOnlineOrderPush` | Mutating | `endpoint` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/public/order-pages/{link}` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/order-pages/{link}` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/order-pages/{link}/quote` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/order-visits/cancel` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/order-visits/paid` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/order-visits/pay` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/order-visits/view` | Public (`unauthenticated / token`) |

## Permissions & Business Rules

- **Declared Permissions**: `pos` (access); `pos` (view, configure); `cashiersession` (view, create, edit); `cashmovement` (view, create); `register` (view, create, edit)
- **Workflow Business Rules (`logic/catalog`)**:
  - `pos.checkout.validate` (**POS checkout validation**) — Whether a sale may be completed, by what is in the cart, how it is paid and who buys. When it cannot run or no row matches, the sale goes through, unless the cash is short or an account sale names no customer.
  - `pos.return.policy` (**POS return policy**) — Whether goods of a sale may come back, and the restocking fee, by the age of the sale, the reason and the value. The return window and the fee of Settings → POS are what it goes by, and what counts when it cannot run or no row matches.
  - `pos.session.open` (**POS session open policy**) — Whether a cashier may open a register, and when a manager has to approve it. The supervisor limit for large opening floats is set in Settings → POS and counts as well. When the rule cannot run or no row matches, only that limit counts.
  - `pos.session.close` (**POS session close policy**) — What happens when the counted cash of a register differs from what should be there: it closes, is counted again, or somebody else approves it. The limits of Settings → POS count as well. When the rule cannot run or no row matches, only those limits count.
  - `pos.overring.policy` (**POS overring policy**) — When somebody else has to approve a voided sale, a price typed at the till or a discount given by hand, by its amount and the cashier's role. Without your own version it is asked about voids, and about new prices once Settings → POS has a limit for them; a discount keeps to the limit of the role. When it cannot run or no row matches, the limits of Settings → POS count.

## Capabilities, Events & Tables

- **Provides**: `CapOnlineOrders`, `CapPOSLookup`, `CapPOSProvisioning`, `CapPOSRegisters`, `CapPOSSessionOps`
- **Requires**: `CapAuthorization`, `CapCatalogLookup`, `CapOrderQuotes`, `CapSalesPolicy`, `CapSalesPromotions`, `CapSystemLookup`, `CapUserLookup`
- **Uses (Optional)**: `CapCustomerLookup`, `CapDepositHolding`, `CapFinanceDocuments`, `CapFinanceLookup`, `CapFinancePost`, `CapHRLookup`, `CapHRTillStaff`, `CapInventoryLookup`, `CapInventoryStock`, `CapPOSPinLocks`, `CapWorkflow`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: `pos.cash.adjusted`, `pos.session.closed`, `pos.session.force_closed`, `pos.session.opened`, `pos.session.variance_exceeded`
- **Subscribes Events**: `pos.register_cash_requested`
- **Owned Tables (`erp.*`)**: `cash_movements`, `cash_transaction_reasons`, `cashier_ledgers`, `cashier_sessions`, `end_of_day_snapshots`, `online_order_pages`, `online_orders`, `pos_audit_log`, `pos_devices`, `pos_ephemeral_kv`, `pos_kitchen_ticket_items`, `pos_kitchen_tickets`, `pos_modifier_groups`, `pos_modifier_options`, `pos_push_subscriptions`, `pos_tenant_security`, `pos_terminal_configs`, `pos_user_activity`, `registers`
- **Personal Data (`PersonalData`) Tables**: `cash_movements`, `cashier_ledgers`, `cashier_sessions`, `online_orders`, `pos_audit_log`, `pos_kitchen_tickets`, `pos_push_subscriptions`, `pos_terminal_configs`, `pos_user_activity`
