---
sidebar_position: 7
---

# Domain Events, Outbox & Live Sync

State transitions enqueue versioned `Event` envelopes (`linearbits.events.v1`) into `event_outbox` inside the originating database transaction.

## Delivery, Retries & Dead Letters

- **Transactional Outbox (`OUTBOX_POLL_INTERVAL_MS`, default `5000`)**: Guarantees events are never lost on crash or rolled back when a write fails.
- **Per-Subscriber Retry & DLQ (`event_outbox_deliveries`, `event_outbox_dead`)**: Failing subscribers retry independently with exponential backoff before moving to the dead-letter queue (inspectable via `/admin/erp` or `cmd/outbox-dlq`).
- **Module Gate (`events.WithSubscriberPluginGate`)**: Skips new-work subscribers when the target tenant/company has disabled the subscriber app, while reversal/void handlers continue operating cleanly.
- **Cluster Invalidation (`internal/platform/cluster`, `changenotify`)**: Broadcasts cache invalidations, sign-outs, role updates, and automation publishes across replicas via Redis or PostgreSQL `LISTEN`/`NOTIFY`.

## Registered Domain Event Types (139)

| Event Type | Go Constant |
| --- | --- |
| `sale.created` | `SaleCreated` |
| `sale.voided` | `SaleVoided` |
| `stock.updated` | `StockUpdated` |
| `stock.adjusted` | `StockAdjusted` |
| `stock.low` | `StockLow` |
| `payment.received` | `PaymentReceived` |
| `invoice.created` | `InvoiceCreated` |
| `invoice.paid` | `InvoicePaid` |
| `payment.sent` | `PaymentSent` |
| `bill.issued` | `BillIssued` |
| `bill.approved` | `BillApproved` |
| `bill.paid` | `BillPaid` |
| `credit_note.issued` | `CreditNoteIssued` |
| `order.created` | `OrderCreated` |
| `customer.created` | `CustomerCreated` |
| `customer.updated` | `CustomerUpdated` |
| `customer.credit_limit_changed` | `CustomerCreditLimitChanged` |
| `customer.credit_limit_exceeded` | `CustomerCreditLimitExceeded` |
| `loyalty.tier_changed` | `LoyaltyTierChanged` |
| `gift_card.issued` | `GiftCardIssued` |
| `gift_card.redeemed` | `GiftCardRedeemed` |
| `product.created` | `ProductCreated` |
| `product.updated` | `ProductUpdated` |
| `product.price_changed` | `ProductPriceChanged` |
| `user.created` | `UserCreated` |
| `user.status_changed` | `UserStatusChanged` |
| `session.opened` | `SessionOpened` |
| `session.closed` | `SessionClosed` |
| `auth.login.succeeded` | `AuthLoginSucceeded` |
| `auth.login.failed` | `AuthLoginFailed` |
| `auth.logout` | `AuthLogout` |
| `auth.session.timeout` | `AuthSessionTimeout` |
| `auth.refresh.reuse` | `AuthRefreshReuse` |
| `auth.refresh.succeeded` | `AuthRefreshSucceeded` |
| `auth.mfa.required` | `AuthMFARequired` |
| `pos.session.opened` | `POSessionOpened` |
| `pos.session.closed` | `POSessionClosed` |
| `pos.session.force_closed` | `POSessionForceClosed` |
| `pos.session.variance_exceeded` | `POSessionVarianceExceeded` |
| `pos.cash.adjusted` | `POSCashAdjusted` |
| `sale.discount.applied` | `SaleDiscountApplied` |
| `entity.archived` | `EntityArchived` |
| `entity.restored` | `EntityRestored` |
| `entity.created` | `EntityCreated` |
| `entity.updated` | `EntityUpdated` |
| `entity.status_changed` | `EntityStatusChanged` |
| `entity.deleted` | `EntityDeleted` |
| `transaction.voided` | `TransactionVoided` |
| `journal.created` | `JournalCreated` |
| `journal.posted` | `JournalPosted` |
| `journal.reversed` | `JournalReversed` |
| `fiscal_period.closed` | `FiscalPeriodClosed` |
| `fiscal_period.reopened` | `FiscalPeriodReopened` |
| `fiscal_period.locked` | `FiscalPeriodLocked` |
| `budget.approved` | `BudgetApproved` |
| `account.reconciled` | `AccountReconciled` |
| `task.created` | `TaskCreated` |
| `rfq.created` | `RFQCreated` |
| `rfq.sent` | `RFQSent` |
| `rfq.awarded` | `RFQAwarded` |
| `rfq.cancelled` | `RFQCancelled` |
| `vendor_quotation.received` | `VendorQuotationReceived` |
| `payroll_run.created` | `PayrollRunCreated` |
| `payroll_run.calculated` | `PayrollRunCalculated` |
| `payroll_run.submitted` | `PayrollRunSubmitted` |
| `payroll_run.approved` | `PayrollRunApproved` |
| `payroll_run.paid` | `PayrollRunPaid` |
| `payroll_run.cancelled` | `PayrollRunCancelled` |
| `payroll_run.reversed` | `PayrollRunReversed` |
| `payslip.finalized` | `PayslipFinalized` |
| `payslip.paid` | `PayslipPaid` |
| `invoice.voided` | `InvoiceVoided` |
| `payment.failed` | `PaymentFailed` |
| `payment.refunded` | `PaymentRefunded` |
| `expense.submitted` | `ExpenseSubmitted` |
| `expense.approved` | `ExpenseApproved` |
| `expense.rejected` | `ExpenseRejected` |
| `expense.recorded` | `ExpenseRecorded` |
| `employee.hired` | `EmployeeHired` |
| `employee.terminated` | `EmployeeTerminated` |
| `employee.termination_date_changed` | `EmployeeTerminationDateChanged` |
| `leave.requested` | `LeaveRequested` |
| `task.completed` | `TaskCompleted` |
| `invoice.overdue` | `InvoiceOverdue` |
| `invoice.became_overdue` | `InvoiceBecameOverdue` |
| `task.overdue` | `TaskOverdue` |
| `budget.warning` | `BudgetWarning` |
| `budget.exceeded` | `BudgetExceeded` |
| `return.completed` | `ReturnCompleted` |
| `purchase_order.submitted` | `PurchaseOrderSubmitted` |
| `purchase_order.approved` | `PurchaseOrderApproved` |
| `purchase_order.rejected` | `PurchaseOrderRejected` |
| `purchase_order.sent` | `PurchaseOrderSent` |
| `purchase_order.received` | `PurchaseOrderReceived` |
| `purchase_order.closed` | `PurchaseOrderClosed` |
| `purchase_order.cancelled` | `PurchaseOrderCancelled` |
| `goods_receipt.posted` | `GoodsReceiptPosted` |
| `leave.approved` | `LeaveApproved` |
| `leave.rejected` | `LeaveRejected` |
| `leave.cancelled` | `LeaveCancelled` |
| `quotation.sent` | `QuotationSent` |
| `quotation.accepted` | `QuotationAccepted` |
| `quotation.rejected` | `QuotationRejected` |
| `quotation.converted` | `QuotationConverted` |
| `quotation.expired` | `QuotationExpired` |
| `sales_order.confirmed` | `SalesOrderConfirmed` |
| `sales_order.cancelled` | `SalesOrderCancelled` |
| `stock_transfer.shipped` | `StockTransferShipped` |
| `stock_transfer.received` | `StockTransferReceived` |
| `stock_transfer.cancelled` | `StockTransferCancelled` |
| `stock_count.submitted` | `StockCountSubmitted` |
| `stock_count.approved` | `StockCountApproved` |
| `approval.requested` | `ApprovalRequested` |
| `approval.decided` | `ApprovalDecided` |
| `approval.escalated` | `ApprovalEscalated` |
| `approval.reminded` | `ApprovalReminded` |
| `rma.submitted` | `RmaSubmitted` |
| `rma.approved` | `RmaApproved` |
| `rma.rejected` | `RmaRejected` |
| `promotion.launched` | `PromotionLaunched` |
| `promotion.paused` | `PromotionPaused` |
| `promotion.expired` | `PromotionExpired` |
| `promotion.cancelled` | `PromotionCancelled` |
| `support_case.created` | `SupportCaseCreated` |
| `support_case.resolved` | `SupportCaseResolved` |
| `support_case.closed` | `SupportCaseClosed` |
| `ticket.created` | `TicketCreated` |
| `ticket.resolved` | `TicketResolved` |
| `ticket.closed` | `TicketClosed` |
| `ticket.sla_breached` | `TicketSLABreached` |
| `support_case.sla_breached` | `SupportCaseSLABreached` |
| `plugin.registered` | `PluginRegistered` |
| `plugin.enabled` | `PluginEnabled` |
| `plugin.disabled` | `PluginDisabled` |
| `plugin.deleted` | `PluginDeleted` |
| `entity.voided` | `EntityVoided` |
| `company.provisioned` | `CompanyProvisioned` |
| `workflow.run.completed` | `WorkflowRunCompleted` |
| `workflow.run.failed` | `WorkflowRunFailed` |
