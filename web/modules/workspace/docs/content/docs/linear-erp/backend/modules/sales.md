---
sidebar_position: 1
---

# Sales Module

Documentation for the `sales` backend module in **linear-erp** (Commerce & POS suite).

## Overview

The `sales` module manages the entire quote-to-cash lifecycle: quotations, sales orders, deliveries, POS checkout pricing, invoices, recurring invoices, layaways, coupons, price lists, receipt templates, and shared customer document links.

### Quote-to-Cash, Deliveries, Layaways & Document Sharing

- **Quotations, Orders & Deliveries (`Quotation`, `SalesOrder`, `SalesDelivery`)**: Enforces workflow transitions (`convertQuotation`, `invoiceSalesOrder`, `createSalesDelivery`, `dispatchSalesDelivery`, `confirmSalesDelivery`), reserves stock on confirmed orders (subject to `allow_backorders`), and supports bundle part picking (`getSalesDeliveryParts`).
- **Pricing, Deposits & Layaways (`PriceList`, `Coupon`, `layaways`)**: Evaluates `pricing.resolve`, `pricing.min_price_guard`, `sales.discount_approval`, and `sales.credit_check`; handles deposits on quotes/orders (`takeOrderDeposit`) and full layaway workflows (`createLayaway`, `collectLayaway`, `cancelLayaway`).
- **Recurring Invoices, QR & Public Share Links (`/erp/shared#<token>`)**: Generates hourly recurring invoices (`recurring_invoices`, deduplicated via `recurring_invoice_runs`), renders PDFs with optional tax QR codes (`invoice_qr`) and attached UBL e-invoices (`einvoice_attach`), and lets customers view/pay invoices or accept/decline quotes over revocable `/api/v1/public/shared-documents/*` links.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `sales` |
| **Suite** | Commerce & POS (`commerce`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Sales (`/erp/sales`) |
| **Source Directory** | `backend/internal/modules/sales` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `sale` | `sales` | Read-only | 44 | `pending`, `completed`, `cancelled`, `voided`, `refunded`, `partially_refunded` (default: `pending`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `register_id`, `cashier_id`, `sales_rep_id`, `sale_date`, `idempotency_key`, `invoice_number`, `session_id` | `id`, `name`, `created_at`, `updated_at`, `sale_date` |
| `salesorder` | `sales_orders` | Read / Write | 48 | `pending`, `pending_approval`, `confirmed`, `processing`, `invoiced`, `cancelled` (default: `pending`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `sales_rep_id`, `quotation_id`, `has_backorder`, `payment_status`, `delivery_zone` | `id`, `name`, `created_at`, `updated_at`, `order_date` |
| `salesdelivery` | `sales_deliveries` | Read-only | 27 | `draft`, `dispatched`, `delivered`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `sales_order_id`, `customer_id`, `warehouse_id`, `delivery_zone` | `id`, `name`, `created_at`, `updated_at`, `dispatched_at`, `delivery_number` |
| `return` | `returns` | Read-only | 39 | default: `plugincaps.ReturnStatusCompleted` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `sale_id`, `session_id` | `id`, `name`, `created_at`, `updated_at`, `return_date` |
| `saleitem` | `sale_items` | Read-only | 22 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `sale_id`, `product_id`, `product_variant_id` | `id`, `name`, `created_at`, `updated_at` |
| `quotation` | `quotations` | Read / Write | 31 | `draft`, `sent`, `accepted`, `rejected`, `expired`, `converted`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `sales_rep_id` | `id`, `name`, `created_at`, `updated_at`, `valid_until` |
| `recurringinvoice` | `recurring_invoices` | Read / Write | 32 | `active`, `paused`, `ended` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `source_invoice_id` | `id`, `name`, `created_at`, `updated_at`, `next_date` |
| `parkedorder` | `parked_orders` | Read / Write | 32 | `parked`, `retrieved`, `voided` (default: `parked`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `register_id` | `id`, `name`, `created_at`, `updated_at` |
| `salepromotionclaim` | `sale_promotion_claims` | Read-only | 10 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `sale_id`, `promotion_id`, `customer_id`, `released` | `id`, `name`, `created_at`, `updated_at` |
| `couponredemption` | `coupon_redemptions` | Read-only | 11 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `pricelist` | `price_lists` | Read / Write | 19 | `active`, `inactive` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `priority` |
| `coupon` | `coupons` | Read / Write | 22 | `active`, `inactive` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `code` | `id`, `name`, `created_at`, `updated_at`, `code` |
| `receipttemplate` | `receipt_templates` | Read / Write | 32 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `receipt` | `receipts` | Read-only | 35 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `sale_id`, `receipt_type` | `id`, `name`, `created_at`, `updated_at`, `issued_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `getSaleTaxRates` | Read-only | — |
| `listSalespeople` | Read-only | — |
| `getShopSetupStatus` | Read-only | — |
| `checkSaleApproval` | Read-only | `amount_received`, `amount_to_account`, `applied_promotions`, `cart_tab_id`, `cashier_name`, `change_given`, `company_id`, `coupon_code`, `coupon_discount`, `currency`, `customer_id`, `customer_name` (+30 more) |
| `processSaleTransaction` | Mutating | — |
| `processVoidTransaction` | Mutating | — |
| `settleCustomerDue` | Mutating | — |
| `getRecentSales` | Read-only | `company_id`, `limit`, `page`, `size` |
| `processReturn` | Mutating | `approval_token`, `card_refund_confirmed`, `card_refund_reference`, `cash_refund_approval_token`, `correlation_id`, `exchange_credit`, `idempotency_key`, `items`, `notes`, `queued_at`, `reason`, `refund_method` (+6 more) |
| `resolveOfflineReturn` | Mutating | `action`, `amount`, `approval_token`, `idempotency_key`, `reason`, `register_id`, `sale_id`, `session_id` |
| `refundExchangeCredit` | Mutating | `approval_token`, `cash_refund_approval_token`, `refund_method`, `register_id`, `return_id`, `session_id` |
| `getSaleExchangeCredit` | Read-only | `sale_id` |
| `discardOfflineSale` | Mutating | `amount`, `approval_token`, `idempotency_key`, `reason`, `register_id`, `session_id` |
| `resolvePrice` | Read-only | `active_price_list_id`, `allowed_price_list_ids`, `channel`, `company_id`, `customer_group_id`, `customer_id`, `default_price_list_id`, `price_list_filter_mode`, `price_list_id`, `product_id`, `quantity`, `region` (+2 more) |
| `resolveBulkPrices` | Read-only | `active_price_list_id`, `channel`, `company_id`, `customer_group_id`, `customer_id`, `default_price_list_id`, `items`, `region`, `tenant_id` |
| `applyPromotions` | Read-only | `channel`, `company_id`, `coupons`, `customer_id`, `items`, `tenant_id`, `total` |
| `calculateLoyaltyPoints` | Read-only | `amount`, `channel`, `company_id`, `customer_id`, `tenant_id` |
| `listPendingRefunds` | Read-only | `page`, `size` |
| `markPendingRefundManual` | Mutating | `note`, `payment_id`, `reference` |
| `listPendingSaleJournals` | Read-only | `limit`, `offset`, `status` |
| `retryPendingSaleJournals` | Mutating | `limit` |
| `depositStoreCredit` | Mutating | `amount`, `company_id`, `customer_id`, `idempotency_key`, `notes`, `payment_method`, `reference`, `register_id`, `session_id` |
| `getOrderDeposits` | Read-only | `quotation_id`, `sales_order_id` |
| `takeOrderDeposit` | Mutating | `amount`, `idempotency_key`, `notes`, `paid_on`, `payment_account_id`, `payment_method`, `quotation_id`, `reference`, `register_id`, `sales_order_id`, `session_id` |
| `refundOrderDeposit` | Mutating | `amount`, `approval_token`, `date`, `deposit_id`, `idempotency_key`, `payment_account_id`, `payment_method`, `quotation_id`, `reason`, `reference`, `register_id`, `sales_order_id` (+1 more) |
| `keepOrderDeposit` | Mutating | `account_id`, `amount`, `date`, `deposit_id`, `idempotency_key`, `quotation_id`, `reason`, `sales_order_id` |
| `applyOrderDeposits` | Mutating | `quotation_id`, `sales_order_id` |
| `returnKeptDeposit` | Mutating | `quotation_id`, `reason`, `sales_order_id`, `use_id` |
| `findTillOrders` | Read-only | `customer_id`, `layaways`, `query`, `register_id` |
| `getTillOrder` | Read-only | `quotation_id`, `register_id`, `sales_order_id` |
| `quoteLayaway` | Read-only | `customer_id`, `lines`, `register_id`, `session_id` |
| `createLayaway` | Mutating | `amount`, `collect_by`, `customer_id`, `idempotency_key`, `lines`, `notes`, `payment_method`, `reference`, `register_id`, `session_id`, `total` |
| `collectLayaway` | Mutating | `register_id`, `sales_order_id`, `session_id`, `units`, `verified_age` |
| `cancelLayaway` | Mutating | `approval_token`, `idempotency_key`, `payment_method`, `reason`, `reference`, `register_id`, `sales_order_id`, `session_id` |
| `changeLayawayDate` | Mutating | `collect_by`, `sales_order_id` |
| `convertQuotation` | Mutating | `quotation_id` |
| `invoiceSalesOrder` | Mutating | `lines`, `sales_order_id`, `warehouse_id` |
| `getSalesOrderFulfilment` | Read-only | `sales_order_id`, `warehouse_id` |
| `getSalesDeliveryParts` | Read-only | `delivery_id` |
| `createSalesDelivery` | Mutating | `carrier`, `delivery_zone`, `dispatch_now`, `id`, `lines`, `notes`, `sales_order_id`, `ship_to`, `tracking_number`, `warehouse_id` |
| `updateSalesDelivery` | Mutating | `carrier`, `delivery_id`, `delivery_zone`, `lines`, `notes`, `ship_to`, `tracking_number`, `warehouse_id` |
| `dispatchSalesDelivery` | Mutating | `delivery_id` |
| `confirmSalesDelivery` | Mutating | `delivery_id`, `received_by` |
| `cancelSalesDelivery` | Mutating | `delivery_id`, `reason` |
| `previewCreditNote` | Mutating | `draft`, `invoice_id`, `lines`, `reason` |
| `issueCreditNote` | Mutating | `draft`, `invoice_id`, `lines`, `reason` |
| `getSaleReceipt` | Read-only | `language`, `sale_id` |
| `printSaleReceipt` | Mutating | `language`, `sale_id` |
| `emailSaleReceipt` | Mutating | `language`, `sale_id`, `to` |
| `emailSalesDocument` | Mutating | `document`, `id`, `period_from`, `period_to`, `to` |
| `getCustomerStatement` | Read-only | `customer_id`, `from`, `to` |
| `getSalesDocumentPdf` | Read-only | `document`, `id`, `period_from`, `period_to` |
| `createDocumentLink` | Mutating | `document`, `id`, `period_from`, `period_to` |
| `listDocumentLinks` | Read-only | `document`, `id`, `period_from`, `period_to` |
| `revokeDocumentLink` | Mutating | `link_id` |
| `getInvoiceEmail` | Read-only | `invoice_id` |
| `getInvoiceQr` | Read-only | `invoice_id` |
| `makeInvoiceRecurring` | Mutating | `auto_email`, `auto_issue`, `end_date`, `frequency`, `invoice_id`, `name`, `next_date` |
| `previewReceiptTemplate` | Read-only | `language`, `template_id` |
| `getSalesOrderMetrics` | Read-only | — |
| `getQuotationMetrics` | Read-only | — |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `POST` | `/api/v1/public/shared-documents/answer` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/shared-documents/paid` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/shared-documents/pay` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/shared-documents/pdf` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/shared-documents/view` | Public (`unauthenticated / token`) |

## Permissions & Business Rules

- **Declared Permissions**: `sale` (view, create, edit, void); `salesorder` (view, create, edit, delete); `salesdelivery` (view, create, edit); `receipt` (view, create, edit, delete); `quotation` (view, create, edit, delete); `receipttemplate` (view); `payment` (create); `invoice` (view, create); `tax` (view); `journalentry` (view, create)
- **Workflow Business Rules (`logic/catalog`)**:
  - `pricing.resolve` (**Pricing resolution**) — What one unit costs, by the product, the quantity, who buys and where. The built-in version is an example: only your own sets prices. Without it the product's price, your price lists and the customer's discounts decide.
  - `sales.credit_check` (**Sales credit check**) — Whether a customer may owe you more, by their credit limit, what they owe and how late they pay. Without your own version the credit limit decides, and invoices follow Settings, Sales & CRM.
  - `sales.discount_approval` (**Sales discount approval**) — When somebody else has to approve a discount given by hand, by its size, the role of who gives it and the total. Without your own version it is asked only about a discount above that person's limit.
  - `pricing.min_price_guard` (**Minimum price guard**) — The lowest price a product may go for. A sale or an order below it waits for somebody else to approve it. Without your own version that is the product's minimum price.

## Capabilities, Events & Tables

- **Provides**: `CapBookingRefunds`, `CapCustomerPapers`, `CapInvoiceEmails`, `CapOrderQuotes`, `CapQuotationDrafts`, `CapReturnSettlement`, `CapSalesCheckout`, `CapSalesLookup`, `CapSalesPolicy`, `CapSalesPricing`, `CapSalesPromotions`, `CapSalesReporting`, `CapVisitDeposits`
- **Requires**: `CapAuthorization`, `CapCatalogLookup`, `CapPOSLookup`, `CapPOSSessionOps`
- **Uses (Optional)**: `CapAttachments`, `CapBookingBilling`, `CapCatalogStockFacts`, `CapCurrencyExchange`, `CapCustomerCredit`, `CapCustomerLookup`, `CapCustomerSegments`, `CapEInvoices`, `CapFinanceLookup`, `CapFinancePost`, `CapFinanceReceivables`, `CapGiftCard`, `CapInventoryLookup`, `CapInventoryStock`, `CapInvoiceContacts`, `CapJournalRequests`, `CapLoyaltyPoints`, `CapMembershipBilling`, `CapOnlineOrders`, `CapOrderDeposits`, `CapPromotionsLookup`, `CapReturnsProcess`, `CapSalesOrderStock`, `CapTaxCalculation`, `CapTicketBilling`, `CapWorkflow`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: `sales_order.cancelled`, `stock.updated`
- **Owned Tables (`erp.*`)**: `coupon_redemptions`, `coupons`, `document_share_links`, `document_share_opens`, `invoice_emails`, `layaways`, `parked_orders`, `price_lists`, `quotations`, `receipt_templates`, `receipts`, `recurring_invoice_runs`, `recurring_invoices`, `returns`, `sale_items`, `sale_promotion_claims`, `sales`, `sales_deliveries`, `sales_orders`
- **Personal Data (`PersonalData`) Tables**: `coupon_redemptions`, `document_share_links`, `document_share_opens`, `invoice_emails`, `layaways`, `parked_orders`, `quotations`, `receipts`, `recurring_invoices`, `returns`, `sale_promotion_claims`, `sales`, `sales_deliveries`, `sales_orders`
