package events

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Type is the event type. Modules publish these after mutations; subscribers (e.g. webhooks,
// analytics, cache invalidation) subscribe via Bus.Subscribe. See docs/events-pubsub.md for
// which modules publish/subscribe to each type.
type Type string

const (
	SaleCreated     Type = "sale.created"
	SaleVoided      Type = "sale.voided"
	StockUpdated    Type = "stock.updated"
	StockAdjusted   Type = "stock.adjusted"
	StockLow        Type = "stock.low" // product/warehouse below threshold
	PaymentReceived Type = "payment.received"
	InvoiceCreated  Type = "invoice.created"
	InvoicePaid     Type = "invoice.paid"
	// PaymentSent is a payment to a supplier (a disbursement) posted; payment
	// received is money in only.
	PaymentSent Type = "payment.sent"
	// Supplier bills (purchase invoices): issued (journaled to accounts
	// payable), approved by their approval chain, and paid in full.
	BillIssued   Type = "bill.issued"
	BillApproved Type = "bill.approved"
	BillPaid     Type = "bill.paid"
	// CreditNoteIssued is a customer credit note issued (journaled).
	CreditNoteIssued Type = "credit_note.issued"
	OrderCreated     Type = "order.created" // sales order / purchase order
	CustomerCreated  Type = "customer.created"
	CustomerUpdated  Type = "customer.updated"
	// CustomerCreditLimitChanged is published when a customer's credit limit
	// or credit permission changes (a manager's save, or an approved request).
	CustomerCreditLimitChanged Type = "customer.credit_limit_changed"
	// CustomerCreditLimitExceeded is published when what a customer owes goes
	// above their credit limit.
	CustomerCreditLimitExceeded Type = "customer.credit_limit_exceeded"
	// LoyaltyTierChanged is published when a loyalty account moves tier.
	LoyaltyTierChanged Type = "loyalty.tier_changed"
	// GiftCardIssued is published when a gift card is issued (sold or given).
	GiftCardIssued Type = "gift_card.issued"
	// GiftCardRedeemed is published when a gift card pays for a sale.
	GiftCardRedeemed Type = "gift_card.redeemed"
	ProductCreated   Type = "product.created"
	ProductUpdated   Type = "product.updated"
	// ProductPriceChanged is published next to product.updated when the save
	// moved the selling price or the cost price (the price history row).
	ProductPriceChanged Type = "product.price_changed"
	UserCreated         Type = "user.created"
	// UserStatusChanged is published when an administrator deactivates or
	// reactivates a login (payload: previous_status, status, email).
	UserStatusChanged    Type = "user.status_changed"
	SessionOpened        Type = "session.opened"
	SessionClosed        Type = "session.closed"
	AuthLoginSucceeded   Type = "auth.login.succeeded"
	AuthLoginFailed      Type = "auth.login.failed"
	AuthLogout           Type = "auth.logout"
	AuthSessionTimeout   Type = "auth.session.timeout"
	AuthRefreshReuse     Type = "auth.refresh.reuse"
	AuthRefreshSucceeded Type = "auth.refresh.succeeded"
	AuthMFARequired      Type = "auth.mfa.required"
	POSessionOpened      Type = "pos.session.opened"
	POSessionClosed      Type = "pos.session.closed"
	// POSessionForceClosed fires beside pos.session.closed when a manager or
	// supervisor force closes a session; POSessionVarianceExceeded when a
	// counted close is off by more than the company's reason threshold.
	POSessionForceClosed      Type = "pos.session.force_closed"
	POSessionVarianceExceeded Type = "pos.session.variance_exceeded"
	// POSCashAdjusted fires for every drawer cash movement (cash in, drop,
	// refund, payout); EntityID is the cash movement id.
	POSCashAdjusted Type = "pos.cash.adjusted"
	// SaleDiscountApplied fires when a completed sale carries a cashier-entered
	// discount (beyond promotions and coupons). Payload: discount, discount_pct,
	// over_limit, approved_by (the manager who approved it over the limit).
	// EntityID is the sale id.
	SaleDiscountApplied Type = "sale.discount.applied"
	EntityArchived      Type = "entity.archived" // archive-not-delete
	EntityRestored      Type = "entity.restored"
	// EntityCreated, EntityUpdated, EntityStatusChanged and EntityDeleted are the
	// generic record events of the CRUD service (see MarkRecordChange): a write
	// publishes one of them only when its entity names no event of its own
	// for that change.
	EntityCreated       Type = "entity.created"
	EntityUpdated       Type = "entity.updated"
	EntityStatusChanged Type = "entity.status_changed"
	// EntityDeleted carries the record as it was before the delete.
	EntityDeleted     Type = "entity.deleted"
	TransactionVoided Type = "transaction.voided" // sale, invoice, payment, etc.
	JournalCreated    Type = "journal.created"
	// Ledger lifecycle (finance): a manual journal posted (directly or when
	// its approval chain approves it) or reversed; a fiscal period closed,
	// reopened or locked; a budget approved.
	JournalPosted        Type = "journal.posted"
	JournalReversed      Type = "journal.reversed"
	FiscalPeriodClosed   Type = "fiscal_period.closed"
	FiscalPeriodReopened Type = "fiscal_period.reopened"
	FiscalPeriodLocked   Type = "fiscal_period.locked"
	BudgetApproved       Type = "budget.approved"
	AccountReconciled    Type = "account.reconciled"
	TaskCreated          Type = "task.created"

	// Requests for quotation (purchasing). RFQCreated is the RFQ service's
	// created event; sent, awarded and cancelled are its status events (an RFQ
	// is draft, sent, awarded or cancelled; awardRfq publishes awarded through
	// crud.PublishStatusChange). VendorQuotationReceived is the created event
	// of the VendorQuotation service: a supplier's quotation logged against an
	// RFQ.
	RFQCreated              Type = "rfq.created"
	RFQSent                 Type = "rfq.sent"
	RFQAwarded              Type = "rfq.awarded"
	RFQCancelled            Type = "rfq.cancelled"
	VendorQuotationReceived Type = "vendor_quotation.received"

	// Payroll. The payroll module publishes each run move: created, then
	// calculated (draft payslips) or failed; submitted for approval through
	// the workflow; approved (the accrual journal is posted, payslips are
	// finalized); paid (the payment journal is posted); cancelled; reversed
	// (the mirror journal is posted and the run is cancelled).
	PayrollRunCreated    Type = "payroll_run.created"
	PayrollRunCalculated Type = "payroll_run.calculated"
	PayrollRunSubmitted  Type = "payroll_run.submitted"
	PayrollRunApproved   Type = "payroll_run.approved"
	PayrollRunPaid       Type = "payroll_run.paid"
	PayrollRunCancelled  Type = "payroll_run.cancelled"
	PayrollRunReversed   Type = "payroll_run.reversed"
	PayslipFinalized     Type = "payslip.finalized"
	PayslipPaid          Type = "payslip.paid"

	// Phase 2 ERP lifecycle events (workflow triggers).
	InvoiceVoided    Type = "invoice.voided"
	PaymentFailed    Type = "payment.failed"
	PaymentRefunded  Type = "payment.refunded"
	ExpenseSubmitted Type = "expense.submitted"
	ExpenseApproved  Type = "expense.approved"
	ExpenseRejected  Type = "expense.rejected"
	// ExpenseRecorded: a shop expense recorded as already paid (no approval).
	ExpenseRecorded                Type = "expense.recorded"
	EmployeeHired                  Type = "employee.hired"
	EmployeeTerminated             Type = "employee.terminated"
	EmployeeTerminationDateChanged Type = "employee.termination_date_changed"
	LeaveRequested                 Type = "leave.requested"
	TaskCompleted                  Type = "task.completed"

	// Scheduled monitor events (erp-domain-monitors job).
	// InvoiceOverdue repeats every day an invoice stays unpaid past its due day;
	// InvoiceBecameOverdue is sent once, when that day has passed.
	InvoiceOverdue       Type = "invoice.overdue"
	InvoiceBecameOverdue Type = "invoice.became_overdue"
	TaskOverdue          Type = "task.overdue"
	BudgetWarning        Type = "budget.warning"
	BudgetExceeded       Type = "budget.exceeded"

	// Returns lifecycle events. A sales return is processed at once; return
	// requests that are reviewed first are RMAs (rma.*).
	ReturnCompleted Type = "return.completed"

	// Purchase order lifecycle (status events of the PurchaseOrder service;
	// received when receiving posts the last open quantity).
	PurchaseOrderSubmitted Type = "purchase_order.submitted"
	PurchaseOrderApproved  Type = "purchase_order.approved"
	PurchaseOrderRejected  Type = "purchase_order.rejected"
	PurchaseOrderSent      Type = "purchase_order.sent"
	PurchaseOrderReceived  Type = "purchase_order.received"
	PurchaseOrderClosed    Type = "purchase_order.closed"
	PurchaseOrderCancelled Type = "purchase_order.cancelled"
	GoodsReceiptPosted     Type = "goods_receipt.posted"

	// Leave decisions (status events of the LeaveRequest service).
	LeaveApproved  Type = "leave.approved"
	LeaveRejected  Type = "leave.rejected"
	LeaveCancelled Type = "leave.cancelled"

	// Quotation and sales order lifecycle (status events of their services).
	QuotationSent      Type = "quotation.sent"
	QuotationAccepted  Type = "quotation.accepted"
	QuotationRejected  Type = "quotation.rejected"
	QuotationConverted Type = "quotation.converted"
	// QuotationExpired fires when a sent quotation passes its valid-until day
	// unanswered (the sales quotation-expiry job).
	QuotationExpired    Type = "quotation.expired"
	SalesOrderConfirmed Type = "sales_order.confirmed"
	SalesOrderCancelled Type = "sales_order.cancelled"

	// Stock transfer lifecycle (status events of the StockTransfer service).
	StockTransferShipped   Type = "stock_transfer.shipped"
	StockTransferReceived  Type = "stock_transfer.received"
	StockTransferCancelled Type = "stock_transfer.cancelled"

	// Stock count lifecycle: a count submitted for approval (counted), and
	// one approved, its variances posted to stock.
	StockCountSubmitted Type = "stock_count.submitted"
	StockCountApproved  Type = "stock_count.approved"

	// Approval requests (ApprovalWorkflow): created, closed by its last
	// decision, escalated when a chain stage runs past its time limit, and
	// reminded when it still waits after the company's reminder interval.
	ApprovalRequested Type = "approval.requested"
	ApprovalDecided   Type = "approval.decided"
	ApprovalEscalated Type = "approval.escalated"
	ApprovalReminded  Type = "approval.reminded"

	// RMA request lifecycle events (approve/submit/reject outbox).
	RmaSubmitted Type = "rma.submitted"
	RmaApproved  Type = "rma.approved"
	RmaRejected  Type = "rma.rejected"

	// Promotion lifecycle events.
	PromotionLaunched  Type = "promotion.launched"
	PromotionPaused    Type = "promotion.paused"
	PromotionExpired   Type = "promotion.expired"
	PromotionCancelled Type = "promotion.cancelled"

	// Support case & ticket lifecycle events.
	SupportCaseCreated  Type = "support_case.created"
	SupportCaseResolved Type = "support_case.resolved"
	SupportCaseClosed   Type = "support_case.closed"
	TicketCreated       Type = "ticket.created"
	TicketResolved      Type = "ticket.resolved"
	TicketClosed        Type = "ticket.closed"

	// A reply or resolution target ran out (payload "clock": first_reply or
	// resolution), told once per record and target by the ERP monitors.
	TicketSLABreached      Type = "ticket.sla_breached"
	SupportCaseSLABreached Type = "support_case.sla_breached"

	// Canvas plugin lifecycle (workflow marketplace plugins).
	PluginRegistered Type = "plugin.registered"
	PluginEnabled    Type = "plugin.enabled"
	PluginDisabled   Type = "plugin.disabled"
	PluginDeleted    Type = "plugin.deleted"

	// EntityVoided is emitted when a non-transaction entity is voided via the generic lifecycle API.
	EntityVoided Type = "entity.voided"

	// CompanyProvisioned is emitted when signup provisioning finishes a new
	// company; modules seed their per-company defaults (chart of accounts,
	// default tax zone) from it.
	CompanyProvisioned Type = "company.provisioned"

	// A workflow run that reached its end: completed, or failed with an error
	// (a cancelled run was stopped on purpose and raises nothing). EntityID is
	// the run id; the payload names the workflow, how the run went and, for a
	// failure, the error and the step that failed. Another workflow may start
	// on them (the trigger depth guard caps chains).
	WorkflowRunCompleted Type = "workflow.run.completed"
	WorkflowRunFailed    Type = "workflow.run.failed"
)

type Event struct {
	Type             Type           `json:"type"`
	Version          int            `json:"version,omitempty"`
	SchemaVersion    string         `json:"schema_version,omitempty"`
	TenantID         string         `json:"tenant_id"`
	CompanyID        string         `json:"company_id"`
	ActorID          string         `json:"actor_id,omitempty"`
	ImpersonatorID   string         `json:"impersonator_id,omitempty"`
	ImpersonatorRole string         `json:"impersonator_role,omitempty"`
	EntityID         string         `json:"entity_id,omitempty"`
	Payload          map[string]any `json:"payload,omitempty"`
	Timestamp        time.Time      `json:"timestamp"`
	TraceID          string         `json:"trace_id,omitempty"`  // Trace propagation across plugin boundaries
	DedupKey         string         `json:"dedup_key,omitempty"` // Stable key for at-least-once deduplication; callers should set to a deterministic value (e.g. entity_id + action + timestamp.Unix())
}

// Handler processes a published event. Handlers run synchronously inside
// Publish; a slow handler blocks all subsequent handlers and the caller, so do
// lightweight work here and delegate heavy work to queues. A non-nil error
// counts as a failed delivery (like a panic or timeout): the outbox keeps the
// event and retries this subscriber alone with backoff, and dead-letters the
// event once the retry budget is used up. Handlers must be idempotent: a
// delivery can repeat (at-least-once).
type Handler func(ctx context.Context, event Event) error

// OutboxWriter persists events in the same transaction as business data (transactional outbox).
// A separate poller drains the outbox and publishes each record on the Bus.
type OutboxWriter interface {
	Enqueue(ctx context.Context, event Event) error
}

// BatchOutboxWriter is an OutboxWriter that can persist several events, in
// order, in one statement.
type BatchOutboxWriter interface {
	EnqueueBatch(ctx context.Context, batch []Event) error
}

// defaultHandlerTimeout bounds how long any single subscriber is *expected* to run.
// It is advisory: handlers that respect ctx will be cancelled, but a handler that
// ignores ctx cannot be force-killed (Go has no goroutine preemption for this). The
// per-handler panic recovery below is the hard guarantee that one bad subscriber can
// never crash the publisher or starve the remaining (synchronous, in-order) handlers.
// It is the default for the per-Bus handlerTimeout.
const defaultHandlerTimeout = 5 * time.Second

// defaultHandlerConcurrency limits how many subscriber handlers may run concurrently
// across the process, preventing resource exhaustion during burst event delivery.
const defaultHandlerConcurrency = 32

// unroutableSubscriberName is the delivery name of the unroutable handler.
const unroutableSubscriberName = "eventbus.unroutable"

// subscription pairs a handler with a bus-unique ID so a specific registration
// can be removed later, and a stable name under which the outbox records that
// this subscriber already handled an event (so a retry on any replica skips it).
type subscription struct {
	id      uint64
	name    string
	handler Handler
}

// Bus is a synchronous in-process event bus. The zero value (&Bus{} / Bus{}) is
// safe to use directly: handlers is lazily initialized on first Subscribe and a
// zero handlerTimeout falls back to defaultHandlerTimeout. NewBus is the
// preferred constructor and pre-initializes the handler map.
type Bus struct {
	mu                 sync.RWMutex
	handlers           map[Type][]subscription
	nextSubscriptionID uint64
	handlerTimeout     time.Duration
	handlerSem         chan struct{}
	// unroutableHandler, when set, is called for events that have no
	// registered subscriber (neither type-specific nor wildcard). It allows
	// operators to capture or dead-letter missed events (GAP-172).
	unroutableHandler Handler
}

func NewBus() *Bus {
	return &Bus{
		handlers:   make(map[Type][]subscription),
		handlerSem: make(chan struct{}, defaultHandlerConcurrency),
	}
}

// SetUnroutableHandler registers a fallback handler that is invoked when an
// event has no type-specific or wildcard subscriber (GAP-172). Passing nil
// clears the handler.
func (b *Bus) SetUnroutableHandler(h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.unroutableHandler = h
	logging.InfraEvent(
		logging.RootContext("eventbus", "subscribe"),
		slog.LevelInfo, "eventbus.unroutable_handler_configured",
		slog.Bool("enabled", h != nil),
	)
}

func (b *Bus) effectiveHandlerTimeout() time.Duration {
	if b.handlerTimeout > 0 {
		return b.handlerTimeout
	}
	return defaultHandlerTimeout
}

func (b *Bus) ensureHandlerSemLocked() {
	if b.handlerSem == nil {
		b.handlerSem = make(chan struct{}, defaultHandlerConcurrency)
	}
}

// Subscription is a handle for one registered handler. Unsubscribe removes
// exactly that registration, regardless of how many other subscribers were
// built from the same function or method.
type Subscription struct {
	bus       *Bus
	eventType Type
	id        uint64
	// Name is the subscriber's delivery name (unique among the subscribers an
	// event of eventType reaches).
	Name string
}

// Unsubscribe removes the handler this handle was returned for. Safe to call
// on a nil handle and idempotent once removed.
func (s *Subscription) Unsubscribe() {
	if s == nil || s.bus == nil {
		return
	}
	s.bus.unsubscribeID(s.eventType, s.id)
}

// Subscribe registers handler for eventType ("*" for every event) under a
// stable subscriber name such as "webhooks.delivery". The outbox records the
// name once the handler succeeds for an event, so a retry (on any replica)
// re-runs only the subscribers that have not succeeded yet. The name must be
// stable across restarts; a name already taken by a subscriber the same
// events reach gets a "#n" suffix in registration order.
func (b *Bus) Subscribe(eventType Type, name string, handler Handler) *Subscription {
	name = strings.TrimSpace(name)
	if name == "" || handler == nil {
		panic("events: Subscribe needs a subscriber name and a handler")
	}
	id, name := b.subscribeSub(eventType, subscription{name: name, handler: handler})
	return &Subscription{bus: b, eventType: eventType, id: id, Name: name}
}

func (b *Bus) subscribeSub(eventType Type, sub subscription) (uint64, string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	// Lazily initialize so the zero-value Bus is usable: a write to a nil map panics.
	if b.handlers == nil {
		b.handlers = make(map[Type][]subscription)
	}
	b.ensureHandlerSemLocked()
	b.nextSubscriptionID++
	id := b.nextSubscriptionID
	sub.name = b.uniqueNameLocked(eventType, sub.name)
	// Copy-on-write: Publish snapshots the slice header under RLock and iterates it
	// after releasing the lock, so the backing array must never be mutated in place.
	existing := b.handlers[eventType]
	next := make([]subscription, len(existing)+1)
	copy(next, existing)
	sub.id = id
	next[len(existing)] = sub
	b.handlers[eventType] = next
	logging.InfraEvent(
		logging.RootContext("eventbus", "subscribe"),
		slog.LevelDebug, "eventbus.subscriber_registered",
		slog.String("event_type", string(eventType)),
		slog.String("subscriber", sub.name),
		slog.Int("subscriber_count", len(next)),
	)
	return id, sub.name
}

// uniqueNameLocked returns name, suffixed "#2", "#3", ... when a subscriber
// that shares events with eventType (same type, or either side "*") already
// uses it.
func (b *Bus) uniqueNameLocked(eventType Type, name string) string {
	taken := func(n string) bool {
		if n == unroutableSubscriberName {
			return true
		}
		for t, subs := range b.handlers {
			if t != eventType && t != "*" && eventType != "*" {
				continue
			}
			for _, s := range subs {
				if s.name == n {
					return true
				}
			}
		}
		return false
	}
	if !taken(name) {
		return name
	}
	for i := 2; ; i++ {
		if n := fmt.Sprintf("%s#%d", name, i); !taken(n) {
			return n
		}
	}
}

// unsubscribeID removes the subscription with the given ID for the event type.
// No-op when the ID is not present (already removed).
func (b *Bus) unsubscribeID(eventType Type, id uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	subs := b.handlers[eventType]
	for i, s := range subs {
		if s.id == id {
			// Copy-on-write: build a fresh slice excluding the matched handler so an
			// in-flight Publish iterating the old backing array is never disturbed.
			next := make([]subscription, 0, len(subs)-1)
			next = append(next, subs[:i]...)
			next = append(next, subs[i+1:]...)
			b.handlers[eventType] = next
			return
		}
	}
}
