package loyalty

import (
	"context"
	"log/slog"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	invoiceRefType    = "INVOICE"
	creditNoteRefType = "CREDIT_NOTE"
	// invoiceChannel is the channel the points rule reads for a paid invoice,
	// as "pos" is a sale's at the till.
	invoiceChannel = "invoice"
)

// invoicePointFields are what the points of an invoice or a credit note go by.
// A list of invoices leaves most of them out unless they are named.
var invoicePointFields = []string{
	"id", "customer_id", "invoice_type", "status", "total", "subtotal", "tax", "payment_method",
	"is_opening", "sale_id", "sales_order_id", "credited_invoice_id",
}

// isEligibleLoyaltyInvoice filters out non-sales invoices, POS sale invoices
// (already rewarded on SaleCreated), and opening balances.
func isEligibleLoyaltyInvoice(invoice map[string]any) bool {
	if invoice == nil {
		return false
	}
	if invoicekind.Classify(crud.Stringify(invoice["invoice_type"])) != invoicekind.Sales {
		return false
	}
	if strings.TrimSpace(crud.Stringify(invoice["sale_id"])) != "" || conv.ToBool(invoice["is_opening"]) {
		return false
	}
	return strings.TrimSpace(crud.Stringify(invoice["customer_id"])) != ""
}

func invoiceNet(doc map[string]any) float64 {
	total := conv.ToFloat64(doc["total"])
	if total <= 0 {
		return max(conv.ToFloat64(doc["subtotal"]), 0)
	}
	return max(total-conv.ToFloat64(doc["tax"]), 0)
}

func creditNoteShare(note, invoice map[string]any) float64 {
	invNet := invoiceNet(invoice)
	cnNet := invoiceNet(note)
	if invNet <= 0 || cnNet <= 0 {
		return 0
	}
	return math.Min(cnNet/invNet, 1)
}

func (m *Module) loadScopedInvoice(ctx context.Context, tenantID, companyID, invoiceID string) (map[string]any, error) {
	rows, _, err := m.deps.CRUD.List(ctx, "Invoice", map[string]any{
		"id": invoiceID, "tenant_id": tenantID, "company_id": companyID, "__fields": invoicePointFields,
	}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

// invoiceTenders gathers completed payments linked directly to the invoice and
// customer deposits collected against its sales order (covering layaways).
func (m *Module) invoiceTenders(ctx context.Context, tenantID, companyID, invoiceID, salesOrderID string) ([]saleTender, error) {
	var out []saleTender
	load := func(filters map[string]any) error {
		filters["tenant_id"] = tenantID
		filters["company_id"] = companyID
		filters["__skip_total"] = true
		for offset := int32(0); ; offset += salePaymentPageSize {
			rows, _, err := m.deps.CRUD.List(ctx, "Payment", filters, salePaymentPageSize, offset)
			if err != nil {
				return err
			}
			for _, row := range rows {
				status := strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"])))
				if status != "" && status != "completed" {
					continue
				}
				out = append(out, saleTender{
					Method: crud.Stringify(row["payment_method"]),
					Amount: conv.ToFloat64(row["amount"]),
				})
			}
			if int32(len(rows)) < salePaymentPageSize {
				return nil
			}
		}
	}
	if err := load(map[string]any{"reference_type": "invoice", "reference_id": invoiceID}); err != nil {
		return nil, err
	}
	if strings.TrimSpace(salesOrderID) != "" && m.deps.Registry != nil {
		depositsPort, ok, err := pluginkit.ResolveOptional(ctx, m.deps.Registry, pluginkit.OrderDepositsCapability)
		if err != nil {
			return nil, err
		}
		if ok {
			docs, err := depositsPort.DocumentDeposits(ctx, plugincaps.DepositOwner{
				Type: plugincaps.DepositForSalesOrder,
				ID:   strings.TrimSpace(salesOrderID),
			})
			if err != nil {
				return nil, err
			}
			for _, dep := range docs.Deposits {
				for _, use := range dep.Uses {
					if use.Kind == plugincaps.DepositApplied && use.InvoiceID == invoiceID && use.Amount > 0 {
						out = append(out, saleTender{Method: dep.PaymentMethod, Amount: use.Amount})
					}
				}
			}
		}
	}
	return out, nil
}

// onInvoicePaid awards loyalty points when a sales invoice (including a
// collected layaway settled by its deposits) is paid in full.
func (m *Module) onInvoicePaid(ctx context.Context, event events.Event) error {
	companyID := eventCompanyID(event)
	if event.TenantID == "" || companyID == "" || event.EntityID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: companyID})
	invoice, err := m.loadScopedInvoice(ctx, event.TenantID, companyID, event.EntityID)
	if err != nil {
		return retryable(err)
	}
	if !isEligibleLoyaltyInvoice(invoice) {
		return nil
	}
	if !strings.EqualFold(strings.TrimSpace(crud.Stringify(invoice["status"])), "paid") {
		return nil
	}
	customerID := strings.TrimSpace(crud.Stringify(invoice["customer_id"]))
	net := invoiceNet(invoice)
	if net <= 0 {
		return nil
	}
	tenders, err := m.invoiceTenders(ctx, event.TenantID, companyID, event.EntityID, crud.Stringify(invoice["sales_order_id"]))
	if err != nil {
		return retryable(err)
	}
	earnable := saleEarnableAmount(net, tenders, crud.Stringify(invoice["payment_method"]))
	if earnable <= 0 {
		return nil
	}
	quoteCtx, decisions := logicinvoke.WithDecisions(ctx)
	quote, err := m.domain.QuoteEarn(quoteCtx, event.TenantID, companyID, customerID, earnable, invoiceChannel)
	if err != nil {
		return retryable(err)
	}
	err = m.award(ctx, earned{
		tenantID: event.TenantID, companyID: companyID, customerID: customerID,
		entity: "Invoice", refType: invoiceRefType, id: event.EntityID, quote: quote, decisions: decisions.List(),
	}, func(txCtx context.Context) error {
		return m.reverseEarlierCreditNotes(txCtx, event.TenantID, companyID, customerID, invoice)
	})
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "loyalty.invoice_award_failed",
			slog.String("tenant_id", event.TenantID),
			slog.String("invoice_id", event.EntityID),
			logging.ErrorAttr(err),
		)
		return retryable(err)
	}
	return nil
}

func (m *Module) reverseEarlierCreditNotes(ctx context.Context, tenantID, companyID, customerID string, invoice map[string]any) error {
	invoiceID := strings.TrimSpace(crud.Stringify(invoice["id"]))
	filters := map[string]any{
		"tenant_id": tenantID, "company_id": companyID,
		"credited_invoice_id": invoiceID, "__skip_total": true, "__fields": invoicePointFields,
	}
	for offset := int32(0); ; offset += salePaymentPageSize {
		notes, _, err := m.deps.CRUD.List(ctx, "Invoice", filters, salePaymentPageSize, offset)
		if err != nil {
			return err
		}
		for _, note := range notes {
			if invoicekind.Classify(crud.Stringify(note["invoice_type"])) != invoicekind.SalesCredit {
				continue
			}
			status := strings.ToLower(strings.TrimSpace(crud.Stringify(note["status"])))
			if status == "draft" || status == "voided" || status == "cancelled" {
				continue
			}
			share := creditNoteShare(note, invoice)
			if share <= 0 {
				continue
			}
			if err := m.svc.ReverseDocumentReturn(ctx, tenantID, customerID, invoiceRefType, invoiceID, creditNoteRefType, crud.Stringify(note["id"]), share, false); err != nil {
				return err
			}
		}
		if int32(len(notes)) < salePaymentPageSize {
			return nil
		}
	}
}

func (m *Module) onCreditNoteIssued(ctx context.Context, event events.Event) error {
	companyID := eventCompanyID(event)
	if event.TenantID == "" || companyID == "" || event.EntityID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: companyID})
	note, err := m.loadScopedInvoice(ctx, event.TenantID, companyID, event.EntityID)
	if err != nil || note == nil {
		return retryable(err)
	}
	if invoicekind.Classify(crud.Stringify(note["invoice_type"])) != invoicekind.SalesCredit {
		return nil
	}
	noteStatus := strings.ToLower(strings.TrimSpace(crud.Stringify(note["status"])))
	if noteStatus == "draft" || noteStatus == "voided" || noteStatus == "cancelled" {
		return nil
	}
	invoiceID := strings.TrimSpace(crud.Stringify(note["credited_invoice_id"]))
	if invoiceID == "" {
		return nil
	}
	invoice, err := m.loadScopedInvoice(ctx, event.TenantID, companyID, invoiceID)
	if err != nil || !isEligibleLoyaltyInvoice(invoice) {
		return retryable(err)
	}
	share := creditNoteShare(note, invoice)
	if share <= 0 {
		return nil
	}
	customerID := strings.TrimSpace(crud.Stringify(invoice["customer_id"]))
	return retryable(m.svc.ReverseDocumentReturn(ctx, event.TenantID, customerID, invoiceRefType, invoiceID, creditNoteRefType, event.EntityID, share, false))
}

func (m *Module) onInvoiceVoided(ctx context.Context, event events.Event) error {
	companyID := eventCompanyID(event)
	if event.TenantID == "" || companyID == "" || event.EntityID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: companyID})
	doc, err := m.loadScopedInvoice(ctx, event.TenantID, companyID, event.EntityID)
	if err != nil {
		return retryable(err)
	}
	kind := invoicekind.Classify(crud.Stringify(doc["invoice_type"]))
	if doc == nil {
		kind = invoicekind.Classify(crud.Stringify(event.Payload["invoice_type"]))
	}
	if kind == invoicekind.SalesCredit {
		invoiceID := strings.TrimSpace(crud.Stringify(doc["credited_invoice_id"]))
		if invoiceID == "" {
			invoiceID = strings.TrimSpace(crud.Stringify(event.Payload["credited_invoice_id"]))
		}
		customerID := strings.TrimSpace(crud.Stringify(doc["customer_id"]))
		if customerID == "" {
			customerID = strings.TrimSpace(crud.Stringify(event.Payload["customer_id"]))
		}
		if invoiceID == "" || customerID == "" {
			return nil
		}
		return retryable(m.svc.RestoreVoidedCreditNotePoints(ctx, event.TenantID, customerID, invoiceID, event.EntityID))
	}
	if doc != nil && !isEligibleLoyaltyInvoice(doc) {
		return nil
	}
	customerID := strings.TrimSpace(crud.Stringify(doc["customer_id"]))
	if customerID == "" {
		customerID = strings.TrimSpace(crud.Stringify(event.Payload["customer_id"]))
	}
	if customerID == "" || (doc == nil && strings.TrimSpace(crud.Stringify(event.Payload["sale_id"])) != "") {
		return nil
	}
	return retryable(m.svc.ReverseDocument(ctx, event.TenantID, customerID, invoiceRefType, event.EntityID, "Invoice voided"))
}
