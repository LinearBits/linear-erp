---
sidebar_position: 1
---

# Finance Module

Documentation for the `finance` backend module in **linear-erp** (Finance & Accounting suite).

## Overview

The `finance` module is the general ledger and financial accounting core of Linear ERP: chart of accounts, journals, AR/AP, payments, bank reconciliation, cost centers, fiscal periods, multi-currency revaluation, intercompany accounting, tax returns, collections, and UBL 2.1 e-invoicing.

### Core Accounting Capabilities

- **General Ledger & Journals (`Account`, `JournalEntry`, `TransactionLedger`)**: Enforces double-entry balance across manual, recurring (`setJournalRecurrence`), auto-reversing (`setJournalReversalDate`), and cross-suite journals (`CapJournalRequests`). Soft-closed and locked `FiscalPeriod` records guard period integrity.
- **Invoices, Bills, Credit Notes & Deposits (`Invoice`, `Payment`, `FundTransfer`)**: Tracks sales invoices, supplier bills, supplier credit notes (`createSupplierCreditNote`), open-item allocation (`allocatePayment`, `applyCreditNote`), customer deposits (`customer_deposit` held per order/quotation rather than pooled), and `tax_on_deposits`.
- **Bank Reconciliation & Card Clearing (`BankRule`, `BankSignOff`, `bank_statement_lines`, `card_settlement_lines`)**: Imports bank statements, suggests matches via `bank_rules`, signs off statements, and settles card clearing batches.
- **Cost Centers, Intercompany & E-Invoicing**: Resolves cost centers consistently (`cost_center_defaults`), drafts and settles sister-company bills/payments across workspace companies (`intercompany_partners`), builds UBL 2.1 XML (`makeEInvoice`, `getEInvoiceFile`), tracks TDS/withholding certificates, manages opening balances, and sends overdue collection notices.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `finance` |
| **Suite** | Finance & Accounting (`finance`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Root (`/api/v1`) · custom prefix `/finance` |
| **Frontend Module(s)** | Finance (`/erp/finance`) |
| **Source Directory** | `backend/internal/modules/finance` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `journalentry` | `journals` | Read / Write | 44 | `draft`, `pending`, `posted`, `voided`, `reversed`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `journal_date`, `is_recurring` | `id`, `name`, `created_at`, `updated_at`, `journal_date` |
| `payment` | `payments` | Read / Write | 44 | `pending`, `completed`, `failed`, `refunded`, `cancelled`, `voided` (default: `pending`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `paid_at`, `reference_id`, `reference_type`, `direction`, `payment_type`, `payment_account_id` | `id`, `name`, `created_at`, `updated_at`, `paid_at` |
| `fundtransfer` | `fund_transfers` | Read-only | 25 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `transfer_date`, `from_account_id`, `to_account_id`, `kind` | `id`, `name`, `created_at`, `updated_at`, `transfer_date`, `transfer_number`, `amount` |
| `bankrule` | `bank_rules` | Read / Write | 17 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `account_id`, `direction`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `match_text` |
| `banksignoff` | `bank_sign_offs` | Read-only | 23 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `account_id`, `statement_date` | `id`, `name`, `created_at`, `updated_at`, `statement_date`, `completed_at` |
| `account` | `chart_of_accounts` | Read / Write | 26 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `account_type`, `account_subtype`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `account_code` |
| `budget` | `budgets` | Read / Write | 15 | `draft`, `pending`, `approved`, `closed` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `fiscal_year` | `id`, `name`, `created_at`, `updated_at`, `fiscal_year` |
| `fixedasset` | `fixed_assets` | Read / Write | 28 | `draft`, `pending`, `active`, `disposed` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `purchase_date`, `category` |
| `transactionledger` | `transaction_ledgers` | Read-only | 38 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `transaction_date`, `transaction_type`, `account_id`, `journal_id`, `cost_center_id` | `id`, `name`, `created_at`, `updated_at`, `transaction_date`, `journal_id`, `debit`, `credit` |
| `expense` | `expenses` | Read / Write | 27 | `draft`, `pending`, `approved`, `rejected`, `paid`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `expense_date` | `id`, `name`, `created_at`, `updated_at`, `expense_date` |
| `costcenter` | `cost_centers` | Read / Write | 16 | `active`, `inactive` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `code` |
| `withholdingtype` | `withholding_types` | Read / Write | 16 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `applies_to`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `code` |
| `taxreport` | `tax_reports` | Read-only | 39 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `report_type`, `period_end`, `due_date` | `id`, `name`, `created_at`, `updated_at`, `period_end`, `due_date` |
| `taxpayment` | `tax_payments` | Read-only | 18 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `tax_report_id`, `payment_date` | `id`, `name`, `created_at`, `updated_at`, `payment_date` |
| `openingbalance` | `opening_balances` | Read-only | 18 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `fiscalperiod` | `fiscal_periods` | Read / Write | 20 | `open`, `closed`, `locked` (default: `open`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `start_date` |
| `invoice` | `invoices` | Read / Write | 66 | `draft`, `sent`, `partially_paid`, `paid`, `overdue`, `voided`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `supplier_id`, `customer_id`, `invoice_date`, `due_at`, `invoice_number`, `invoice_type`, `sale_id`, `sales_order_id`, `sales_rep_id`, `credited_invoice_id`, `supplier_invoice_ref`, `is_opening` | `id`, `name`, `created_at`, `updated_at`, `invoice_date`, `due_at`, `paid_at` |
| `currency` | `currencies` | Read / Write | 17 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `exchangerate` | `exchange_rates` | Read / Write | 21 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `from_currency`, `to_currency`, `effective_date` | `id`, `name`, `created_at`, `updated_at`, `effective_date`, `from_currency` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `closeFiscalPeriod` | Mutating | `period_id`, `reason` |
| `lockFiscalPeriod` | Mutating | `period_id`, `reason` |
| `reopenFiscalPeriod` | Mutating | `period_id`, `reason` |
| `convertCurrency` | Read-only | `amount`, `from`, `to` |
| `getPostingAccounts` | Read-only | — |
| `setPostingAccount` | Mutating | `account_id`, `symbol` |
| `getCostCenterDefaults` | Read-only | — |
| `setCostCenterDefault` | Mutating | `cost_center_id`, `source_id`, `source_type` |
| `postJournal` | Mutating | `journal_id` |
| `reverseJournal` | Mutating | `journal_id`, `reason`, `reversal_date` |
| `getJournalSchedules` | Read-only | — |
| `setJournalRecurrence` | Mutating | `auto_post`, `end_date`, `frequency`, `journal_id`, `last_amount`, `next_date` |
| `stopJournalRecurrence` | Mutating | `journal_id` |
| `setJournalReversalDate` | Mutating | `journal_id`, `reverse_on` |
| `seedChartOfAccounts` | Mutating | — |
| `getFinanceMetrics` | Read-only | `company_id`, `tenant_id` |
| `getInvoiceMetrics` | Read-only | `invoice_type` |
| `revalueForeignCurrency` | Mutating | `as_of` |
| `importBankStatement` | Mutating | `account_id`, `lines` |
| `getBankReconciliation` | Read-only | `account_id`, `from`, `ledger_offset`, `ledger_search`, `open_only`, `page_size`, `statement_filter`, `statement_offset`, `statement_search`, `to` |
| `matchBankStatementLine` | Mutating | `ledger_id`, `statement_line_id` |
| `unmatchBankStatementLine` | Mutating | `statement_line_id` |
| `matchBankStatementLines` | Mutating | `difference_account_id`, `difference_note`, `ledger_ids`, `statement_line_id` |
| `removeBankStatementLines` | Mutating | `statement_line_ids` |
| `getUnsettledCardSales` | Read-only | `from`, `to` |
| `settleCardClearing` | Mutating | `bank_account_id`, `date`, `fee_account_id`, `idempotency_key`, `ledger_ids`, `notes`, `received_amount`, `reference`, `statement_line_id` |
| `getOnlinePaymentAttempts` | Read-only | `invoice_id`, `needs_review` |
| `markOnlinePaymentReviewed` | Mutating | `id` |
| `refundOnlineInvoicePayment` | Mutating | `amount`, `idempotency_key`, `invoice_id`, `reason` |
| `getOnlineRefundJobs` | Read-only | `status` |
| `retryOnlineRefundJob` | Mutating | `id` |
| `getBankSignOff` | Read-only | `account_id`, `closing_balance`, `earlier_ledger_ids`, `notes`, `opening_balance`, `period_start`, `statement_date` |
| `completeBankSignOff` | Mutating | `account_id`, `closing_balance`, `earlier_ledger_ids`, `notes`, `opening_balance`, `period_start`, `statement_date` |
| `reopenBankSignOff` | Mutating | `reason`, `sign_off_id` |
| `approveExpense` | Mutating | `expense_id` |
| `rejectExpense` | Mutating | `expense_id`, `reason` |
| `reimburseExpense` | Mutating | `expense_id`, `payment_account_id`, `payment_date` |
| `cancelExpense` | Mutating | `expense_id`, `reason` |
| `recordPettyCashExpense` | Mutating | `amount`, `approval_token`, `category`, `description`, `has_receipt`, `idempotency_key`, `notes`, `reference_number`, `session_id`, `supplier_id`, `supplier_name`, `tax_amount` |
| `recordPaidExpense` | Mutating | `amount`, `category`, `cost_center_id`, `description`, `expense_date`, `has_receipt`, `idempotency_key`, `notes`, `payment_account_id`, `payment_method`, `receipt_urls`, `reference_number` (+3 more) |
| `voidPaymentAccounting` | Mutating | `company_id`, `payment_id`, `reason`, `tenant_id` |
| `createSupplierCreditNote` | Mutating | `bill_id`, `date`, `draft`, `idempotency_key`, `lines`, `reason`, `supplier_reference` |
| `previewSupplierCreditNote` | Read-only | `bill_id` |
| `applyCreditNote` | Mutating | `amount`, `credit_note_id`, `date`, `idempotency_key`, `invoice_id` |
| `allocatePayment` | Mutating | `amount`, `date`, `idempotency_key`, `invoice_id`, `payment_id` |
| `applyPaymentToOpenInvoices` | Mutating | `payment_id` |
| `getSubledgerReconciliation` | Read-only | `as_of` |
| `getOpenItems` | Read-only | `as_of`, `party_id`, `side` |
| `transferFunds` | Mutating | `amount`, `currency`, `date`, `fee_account_id`, `fee_amount`, `from_account_id`, `idempotency_key`, `notes`, `received_amount`, `received_currency`, `reference`, `to_account_id` |
| `voidFundTransfer` | Mutating | `reason`, `transfer_id` |
| `getSisterCompanies` | Read-only | — |
| `setSisterCompany` | Mutating | `company_id`, `customer_id`, `supplier_id` |
| `getSisterDocument` | Read-only | `invoice_id` |
| `getSisterDocuments` | Read-only | — |
| `draftSisterBill` | Mutating | `company_id`, `invoice_id` |
| `getSisterPaymentChoices` | Read-only | `company_id` |
| `getSisterPayments` | Read-only | `page` |
| `recordSisterPayment` | Mutating | `account_id`, `amount`, `bill_id`, `company_id`, `currency`, `date`, `idempotency_key`, `kind`, `notes`, `partner_account_id`, `reference` |
| `voidSisterPayment` | Mutating | `payment_id`, `reason` |
| `getEInvoice` | Read-only | `invoice_id` |
| `makeEInvoice` | Mutating | `again`, `invoice_id` |
| `getEInvoiceFile` | Read-only | `invoice_id` |
| `getRefundableCredit` | Read-only | `party_id`, `side` |
| `refundCredit` | Mutating | `amount`, `currency`, `date`, `idempotency_key`, `notes`, `party_id`, `payment_account_id`, `reference`, `side`, `source_ids` |
| `getRevenueSchedule` | Read-only | `from`, `invoice_id`, `limit`, `subscription_id` |
| `submitExpenseForApproval` | Mutating | `company_id`, `expense_id`, `tenant_id` |
| `submitTaxReport` | Mutating | `id` |
| `approveTaxReport` | Mutating | `id` |
| `reopenTaxReport` | Mutating | `id`, `reason` |
| `payTaxReturn` | Mutating | `amount`, `id`, `idempotency_key`, `payment_account_id`, `payment_date`, `reference` |
| `reverseTaxPayment` | Mutating | `payment_id`, `reason` |
| `getPaymentWithholding` | Read-only | `amount`, `currency`, `customer_id`, `invoice_id`, `payment_type`, `supplier_id`, `withholding_type_id` |
| `recordWithholdingCertificate` | Mutating | `certificate_date`, `certificate_number`, `payment_id` |
| `getWithholdingReport` | Read-only | `company_id`, `date_from`, `date_to`, `side` |
| `previewCollectionNotice` | Read-only | `customer_id`, `message`, `stage`, `subject`, `to` |
| `sendCollectionNotice` | Mutating | `customer_id`, `message`, `stage`, `subject`, `to` |
| `logCollectionContact` | Mutating | `channel`, `customer_id`, `note`, `outcome`, `promised_date` |
| `getCollectionHistory` | Read-only | `customer_id` |
| `getOpeningBalances` | Read-only | — |
| `saveOpeningBalances` | Mutating | `cutover_date`, `documents`, `lines`, `revision` |
| `discardOpeningBalances` | Mutating | `id` |
| `postOpeningBalances` | Mutating | `accept_difference`, `id`, `revision` |
| `reverseOpeningBalances` | Mutating | `id`, `reason` |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/finance/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `journalentry` (view, create, edit, delete); `payment` (view, create, edit, delete); `account` (view, create, edit, delete); `budget` (view, create, edit, delete); `fixedasset` (view, create, edit, delete); `exchangerate` (view, create, edit, delete); `invoice` (view, create, edit); `currency` (view, edit); `sale` (view); `report` (view); `costcenter` (view, edit); `fiscalperiod` (admin); `accounts_payable` (edit); `goodsreceipt` (create, edit); `stockadjustment` (edit); `tax` (view); `taxreport` (view, edit); `cashmovement` (create); `expense` (view, create, edit, export, approve)
- **Workflow Business Rules (`logic/catalog`)**:
  - `finance.credit_note_policy` (**Credit note policy**) — Whether a customer may be given a credit note and who may issue it, by its amount, the age of the invoice, the reason and the role of who asks. One it neither approves by itself nor sends to a supervisor keeps to the credit note window in Settings. A supplier's credit notes are asked about only when the rule names vendor.
  - `finance.payment_terms` (**Finance payment terms**) — When a sales invoice is due, by its total, currency and the customer's loyalty tier. Terms or a due date set on the invoice, and the customer's own terms, come first. Supplier bills follow the supplier's terms.
  - `finance.payment_allocation` (**Payment allocation**) — How a payment, a credit note or the credit of a return is put against the party's open invoices or bills: which it settles first and whether it may part-pay one. The invoice or bill it names comes before the others. Allocating by hand picks the invoices yourself.
  - `finance.expense_policy` (**Expense policy**) — What an expense has to meet, by category, amount, receipt and the role of who enters it: a claim that is submitted, an expense entered as already paid, and one paid from petty cash. Who approves a claim that is not approved by itself is the approval rule's to say.

## Capabilities, Events & Tables

- **Provides**: `CapCurrencyExchange`, `CapDepositHolding`, `CapEInvoices`, `CapFinanceDocuments`, `CapFinanceLookup`, `CapFinancePost`, `CapFinanceProvisioning`, `CapFinanceReceivables`, `CapInvoiceUnits`, `CapJournalRequests`, `CapOrderDeposits`
- **Requires**: `CapAuthorization`, `CapTaxCalculation`
- **Uses (Optional)**: `CapAttachments`, `CapBookingBilling`, `CapBudgeting`, `CapCatalogLookup`, `CapCollectionContacts`, `CapCompanyActing`, `CapInvoiceContacts`, `CapInvoiceStock`, `CapMembershipBilling`, `CapPOSRegisters`, `CapPOSSessionOps`, `CapSalesOrderStock`, `CapSalesPolicy`, `CapSalesReporting`, `CapTicketBilling`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: `company.provisioned`, `finance.journal_post_requested`, `finance.journal_reverse_requested`
- **Owned Tables (`erp.*`)**: `bank_rules`, `bank_sign_offs`, `bank_statement_lines`, `bank_statement_matches`, `budgets`, `card_settlement_lines`, `chart_of_accounts`, `collection_notices`, `cost_center_defaults`, `cost_centers`, `credit_refund_allocations`, `currencies`, `deposit_uses`, `einvoice_documents`, `exchange_rates`, `expenses`, `fiscal_periods`, `fixed_assets`, `fund_transfers`, `intercompany_documents`, `intercompany_partners`, `intercompany_payments`, `invoice_allocations`, `invoices`, `journal_post_requests`, `journals`, `opening_balances`, `payments`, `posting_accounts`, `revenue_schedule_lines`, `tax_payments`, `tax_reports`, `transaction_ledgers`, `withholding_types`
- **Personal Data (`PersonalData`) Tables**: `collection_notices`, `deposit_uses`, `einvoice_documents`, `intercompany_partners`, `invoices`, `payments`, `transaction_ledgers`
