// Package stockpost is how finance moves stock and drawer cash it does not
// own without depending on supply (inventory) or POS being built or on for the
// tenant. While their port resolves it is called in the caller's transaction,
// as before. When it does not, the request goes on the transactional outbox
// with the document that needs it, and inventory or POS applies it from there
// (inventory.invoice_stock_requested, pos.register_cash_requested). A company
// with inventory off keeps no stock, so a new invoice moves none there; what
// left stock before still comes back, and an open drawer still gives the cash
// it gave, or both would be wrong once the app is on again. Both sides are idempotent (invoice stock skips lines
// already moved; a drawer movement carries an idempotency key), so a
// redelivery moves nothing twice. The outbox delivers in creation order, but a
// delivery that fails is retried later, so a void can, rarely, reach inventory
// before the issue it reverses.
package stockpost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// EventInvoiceStockRequested carries an InvoiceStockRequest.
	EventInvoiceStockRequested events.Type = "inventory.invoice_stock_requested"
	// EventRegisterCashRequested carries a plugincaps.AdjustRegisterCashOpsRequest.
	EventRegisterCashRequested events.Type = "pos.register_cash_requested"
)

// Invoice stock operations, one per plugincaps.InvoiceStockPort method.
const (
	OpIssueInvoice         = "issue_invoice"
	OpRestockVoidedInvoice = "restock_voided_invoice"
	OpRestockCreditNote    = "restock_credit_note"
	//nolint:gosec // G101: operation name constant, not credentials.
	OpUnstockVoidedCreditNote = "unstock_voided_credit_note"
)

// InvoiceStockRequest is one deferred invoice stock operation.
type InvoiceStockRequest struct {
	Op       string         `json:"op"`
	Document map[string]any `json:"document"`
}

// DeferringInvoiceStock is inventory's invoice stock port for finance.
func DeferringInvoiceStock(reg pluginkit.ServiceRegistry, outbox events.OutboxWriter) plugincaps.InvoiceStockPort {
	return &deferringInvoiceStock{port: pluginkit.InvoiceStockFromRegistry(reg), outbox: outbox}
}

type deferringInvoiceStock struct {
	port   plugincaps.InvoiceStockPort
	outbox events.OutboxWriter
}

func (d *deferringInvoiceStock) IssueInvoiceStock(ctx context.Context, invoice map[string]any) error {
	return d.call(ctx, OpIssueInvoice, invoice, d.port.IssueInvoiceStock)
}

func (d *deferringInvoiceStock) RestockVoidedInvoice(ctx context.Context, invoice map[string]any) error {
	return d.call(ctx, OpRestockVoidedInvoice, invoice, d.port.RestockVoidedInvoice)
}

func (d *deferringInvoiceStock) RestockCreditNote(ctx context.Context, note map[string]any) error {
	return d.call(ctx, OpRestockCreditNote, note, d.port.RestockCreditNote)
}

func (d *deferringInvoiceStock) UnstockVoidedCreditNote(ctx context.Context, note map[string]any) error {
	return d.call(ctx, OpUnstockVoidedCreditNote, note, d.port.UnstockVoidedCreditNote)
}

func (d *deferringInvoiceStock) call(ctx context.Context, op string, doc map[string]any, direct func(context.Context, map[string]any) error) error {
	err := direct(ctx, doc)
	if err == nil || !errors.Is(err, plugincaps.ErrCapabilityUnavailable) || d.outbox == nil {
		return err
	}
	id := text(doc["id"])
	if id == "" {
		return err
	}
	company := text(doc["company_id"])
	if company == "" {
		company = tenant.FromContext(ctx).CompanyID
	}
	if derr := enqueue(ctx, d.outbox, EventInvoiceStockRequested, company, id, op+":"+id, InvoiceStockRequest{Op: op, Document: doc}); derr != nil {
		return errors.Join(err, derr)
	}
	return nil
}

// DecodeInvoiceStock reads a deferred invoice stock request.
func DecodeInvoiceStock(ev events.Event) (InvoiceStockRequest, error) {
	var req InvoiceStockRequest
	if ev.Type != EventInvoiceStockRequested {
		return req, fmt.Errorf("stockpost: %s is not %s", ev.Type, EventInvoiceStockRequested)
	}
	return req, decode(ev, &req)
}

// ApplyInvoiceStock runs a deferred invoice stock request on inventory's port.
func ApplyInvoiceStock(ctx context.Context, port plugincaps.InvoiceStockPort, ev events.Event) error {
	req, err := DecodeInvoiceStock(ev)
	if err != nil {
		return err
	}
	switch req.Op {
	case OpIssueInvoice:
		return port.IssueInvoiceStock(ctx, req.Document)
	case OpRestockVoidedInvoice:
		return port.RestockVoidedInvoice(ctx, req.Document)
	case OpRestockCreditNote:
		return port.RestockCreditNote(ctx, req.Document)
	case OpUnstockVoidedCreditNote:
		return port.UnstockVoidedCreditNote(ctx, req.Document)
	}
	return fmt.Errorf("stockpost: unknown invoice stock operation %q", req.Op)
}

// DeferringRegisterCash is POS's drawer port for a cash document POS does not
// own, such as a voided settlement's refund out of the drawer. A movement the
// cashier makes now (petty cash paid from the drawer) needs POS on instead.
func DeferringRegisterCash(reg pluginkit.ServiceRegistry, outbox events.OutboxWriter) plugincaps.POSSessionOpsPort {
	return &deferringRegisterCash{port: pluginkit.POSSessionOpsFromRegistry(reg), outbox: outbox}
}

type deferringRegisterCash struct {
	port   plugincaps.POSSessionOpsPort
	outbox events.OutboxWriter
}

func (d *deferringRegisterCash) AdjustRegisterCash(ctx context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	out, err := d.port.AdjustRegisterCash(ctx, req)
	if err == nil || !errors.Is(err, plugincaps.ErrCapabilityUnavailable) || d.outbox == nil || strings.TrimSpace(req.IdempotencyKey) == "" {
		return out, err
	}
	company := strings.TrimSpace(req.CompanyID)
	if company == "" {
		company = tenant.FromContext(ctx).CompanyID
	}
	if derr := enqueue(ctx, d.outbox, EventRegisterCashRequested, company, req.RegisterID, req.IdempotencyKey, req); derr != nil {
		return nil, errors.Join(err, derr)
	}
	return nil, nil
}

// ApplyRegisterCash runs a deferred drawer movement on POS's port. A session
// that closed in the meantime takes no movement: its cash was counted.
func ApplyRegisterCash(ctx context.Context, port plugincaps.POSSessionOpsPort, ev events.Event) error {
	if ev.Type != EventRegisterCashRequested {
		return fmt.Errorf("stockpost: %s is not %s", ev.Type, EventRegisterCashRequested)
	}
	var req plugincaps.AdjustRegisterCashOpsRequest
	if err := decode(ev, &req); err != nil {
		return err
	}
	_, err := port.AdjustRegisterCash(ctx, req)
	if sessionClosed(err) {
		return nil
	}
	return err
}

func sessionClosed(err error) bool {
	var appErr *apperr.AppError
	if !apperr.IsConflict(err) || !errors.As(err, &appErr) {
		return false
	}
	details, ok := appErr.Details.(map[string]any)
	return ok && details["reason"] == "session_not_open"
}

// enqueue puts the request on the outbox in the caller's transaction, keyed
// per company so two companies' documents never collide.
func enqueue(ctx context.Context, outbox events.OutboxWriter, typ events.Type, companyID, entityID, key string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	if err := outbox.Enqueue(ctx, events.Event{
		Type:      typ,
		Version:   1,
		TenantID:  tenant.FromContext(ctx).TenantID,
		CompanyID: companyID,
		EntityID:  entityID,
		Payload:   payload,
		DedupKey:  string(typ) + ":" + companyID + ":" + key,
	}); err != nil {
		return fmt.Errorf("stockpost: enqueue %s: %w", typ, err)
	}
	return nil
}

func decode(ev events.Event, into any) error {
	raw, err := json.Marshal(ev.Payload)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

func text(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}
