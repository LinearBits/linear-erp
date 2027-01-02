package loyalty

import (
	"context"
	"log/slog"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const salePaymentPageSize = int32(200)

// saleTender is one recorded payment line of a sale.
type saleTender struct {
	Method string
	Amount float64
}

// earnsPoints reports whether value paid through method earns points. Points,
// gift cards and store credit were already value the customer held, so paying
// with them earns nothing (a gift card earned when it was bought).
func earnsPoints(method string) bool {
	switch tender.Classify(method) {
	case tender.Loyalty, tender.GiftCard, tender.StoreCredit:
		return false
	}
	return true
}

// saleEarnableAmount is the pre-tax, post-discount sale value (net) that earns
// points: the share of the payment made with earning tenders. With no
// recorded tenders the sale's own payment method decides.
func saleEarnableAmount(net float64, tenders []saleTender, paymentMethod string) float64 {
	if net <= 0 {
		return 0
	}
	var paid, nonEarning float64
	for _, t := range tenders {
		if t.Amount <= 0 {
			continue
		}
		paid += t.Amount
		if !earnsPoints(t.Method) {
			nonEarning += t.Amount
		}
	}
	if paid <= 0 {
		if strings.TrimSpace(paymentMethod) != "" && !earnsPoints(paymentMethod) {
			return 0
		}
		return net
	}
	share := 1 - nonEarning/paid
	if share <= 0 {
		return 0
	}
	return net * share
}

// redeemIsDiscount reports whether the points a sale redeemed lowered its price
// instead of paying part of it. Points recorded as a loyalty tender are part of
// what the customer paid, so a return's refund already hands that value back
// (an original_payment refund turns the loyalty part into store credit; a cash
// or store-credit refund pays the whole returned value): restoring the points
// too would refund them twice. Points redeemed with no loyalty tender bought a
// discount the refund never returns, so the return restores them.
func redeemIsDiscount(tenders []saleTender, paymentMethod string) bool {
	paid := false
	for _, t := range tenders {
		if t.Amount <= 0 {
			continue
		}
		paid = true
		if tender.Classify(t.Method) == tender.Loyalty {
			return false
		}
	}
	return paid || tender.Classify(paymentMethod) != tender.Loyalty
}

// returnShareFields are the return columns the handlers read. A Return list
// leaves tax and subtotal out unless asked, and without the return's tax its
// share is its tax-inclusive total over the sale's pre-tax one.
var returnShareFields = []string{"id", "status", "voided", "voided_at", "sale_id", "customer_id", "total", "tax", "subtotal"}

func isVoidedReturnRecord(ret map[string]any) bool {
	return conv.ToBool(ret["voided"]) || ret["voided_at"] != nil
}

// returnedShare is the part of the sale a return refunded, compared pre-tax
// (total − tax) on both sides and capped at the whole sale.
func returnedShare(ret, sale map[string]any) float64 {
	retNet := conv.ToFloat64(ret["total"]) - conv.ToFloat64(ret["tax"])
	if conv.ToFloat64(ret["total"]) <= 0 {
		retNet = conv.ToFloat64(ret["subtotal"])
	}
	saleNet := conv.ToFloat64(sale["total"]) - conv.ToFloat64(sale["tax"])
	if retNet <= 0 || saleNet <= 0 {
		return 0
	}
	return math.Min(retNet/saleNet, 1)
}

func eventCompanyID(event events.Event) string {
	companyID := strings.TrimSpace(event.CompanyID)
	if companyID == "" {
		companyID = strings.TrimSpace(crud.Stringify(event.Payload["company_id"]))
	}
	return companyID
}

// retryable reports whether a handler error should make the outbox redeliver
// the event: infrastructure failures yes, rejected input no.
func retryable(err error) error {
	if err == nil || apperr.IsClientStatus(err) {
		return nil
	}
	return err
}

func (m *Module) saleTenders(ctx context.Context, tenantID, companyID, saleID string) ([]saleTender, error) {
	port := m.deps.CRUD
	filters := map[string]any{
		"tenant_id":      tenantID,
		"company_id":     companyID,
		"reference_type": "sale",
		"reference_id":   saleID,
		"payment_type":   "sale_payment",
		"__skip_total":   true,
	}
	var out []saleTender
	for offset := int32(0); ; offset += salePaymentPageSize {
		rows, _, err := port.List(ctx, "Payment", filters, salePaymentPageSize, offset)
		if err != nil {
			return nil, err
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
			return out, nil
		}
	}
}

// onSaleCreated awards the sale's points. Points are accounted on a cash
// basis: earning them posts no journal (no liability accrues), and points
// spent as a tender are booked by the sale journal as loyalty expense
// (Dr loyalty_expense) when they are redeemed.
func (m *Module) onSaleCreated(ctx context.Context, event events.Event) error {
	if !events.IsCheckoutSale(event.Payload) {
		return nil
	}
	customerID := strings.TrimSpace(crud.Stringify(event.Payload["customer_id"]))
	net := conv.ToFloat64(event.Payload["net_amount"])
	if customerID == "" || event.EntityID == "" || net <= 0 {
		return nil
	}
	logAttrs := []slog.Attr{
		slog.String("tenant_id", event.TenantID),
		slog.String("customer_id", customerID),
		slog.String("sale_id", event.EntityID),
		slog.String("module", "loyalty"),
		slog.String("operation", "award_points"),
	}

	companyID := eventCompanyID(event)
	if companyID == "" {
		logging.InfraEvent(ctx, slog.LevelWarn, "loyalty.award_points_skipped_no_company", append(logAttrs,
			slog.String(logging.FieldFailureLocation, "loyalty.module.sale_created.resolve_company"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindDomain)),
		)...)
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: companyID})

	tenders, err := m.saleTenders(ctx, event.TenantID, companyID, event.EntityID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "loyalty.award_points_tender_lookup_failed", append(logAttrs,
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "loyalty.module.sale_created.sale_tenders"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
		)...)
		return err
	}
	// This subscriber is the only automatic earn path for sales. It quotes
	// the one earn rule (QuoteEarn), which earns nothing without an active
	// program. AwardPoints is idempotent per sale, so a failure returns the
	// error and the outbox redelivers.
	earnable := saleEarnableAmount(net, tenders, crud.Stringify(event.Payload["payment_method"]))
	// The published loyalty.calculate rule that decides the points is recorded
	// on the sale it earned them (raw_payload.logic_applied), beside the
	// pricing and promotion rules the checkout recorded.
	channel := strings.ToLower(strings.TrimSpace(crud.Stringify(event.Payload["channel"])))
	if channel == "" {
		channel = "pos"
	}
	quoteCtx, decisions := logicinvoke.WithDecisions(ctx)
	quote, err := m.domain.QuoteEarn(quoteCtx, event.TenantID, companyID, customerID, earnable, channel)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "loyalty.award_points_quote_failed", append(logAttrs,
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "loyalty.module.sale_created.quote_earn"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
		)...)
		return err
	}
	// One transaction: AwardPoints locks the account, so a return completing
	// meanwhile is reversed either here or by its own event, never both.
	err = m.award(ctx, earned{
		tenantID: event.TenantID, companyID: companyID, customerID: customerID,
		entity: "Sale", refType: "SALE", id: event.EntityID, quote: quote, decisions: decisions.List(),
	}, func(txCtx context.Context) error {
		return m.reverseEarlierReturns(txCtx, event.TenantID, companyID, customerID, event.EntityID)
	})
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "loyalty.award_points_failed", append(logAttrs,
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "loyalty.module.sale_created.award_points"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
		)...)
		return retryable(err)
	}
	return nil
}

// earned is what one sale or invoice earns its customer.
type earned struct {
	tenantID, companyID, customerID string
	// entity and refType name the document in the data and in the ledger.
	entity, refType, id string
	quote               plugincaps.LoyaltyEarnQuote
	decisions           []logicinvoke.Decision
}

// award books what a document earned, and what the company's own rule decided
// with it: the tier it moves the customer to, and that it earned nothing.
// reverse then takes back the points of what was returned before they landed.
func (m *Module) award(ctx context.Context, e earned, reverse func(context.Context) error) error {
	if e.quote.Points <= 0 && len(e.decisions) == 0 {
		return nil
	}
	return m.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		if e.quote.Points > 0 {
			if err := m.svc.AwardPoints(ctx, e.tenantID, e.customerID, e.quote.Points, e.refType, e.id); err != nil {
				return err
			}
		}
		counts, err := m.recordDecisions(ctx, e)
		if err != nil {
			return err
		}
		if e.quote.MovesTo != "" && counts {
			if err := m.svc.MoveToTier(ctx, e.tenantID, e.customerID, e.quote.MovesTo); err != nil {
				return err
			}
		}
		if e.quote.Points <= 0 {
			return nil
		}
		return reverse(ctx)
	})
}

// recordDecisions adds the rule decisions of the earn to the document's
// raw_payload.logic_applied, next to the decisions its checkout stored. It
// reports whether the tier they name counts: not when the document was voided
// meanwhile, and not on a repeat of the event, whose rule read the tier it
// moved the customer to the first time.
func (m *Module) recordDecisions(ctx context.Context, e earned) (counts bool, err error) {
	if len(e.decisions) == 0 {
		return false, nil
	}
	rows, _, err := m.deps.CRUD.List(ctx, e.entity, map[string]any{
		"id": e.id, "tenant_id": e.tenantID, "company_id": e.companyID, "__fields": []string{"id", "status", "raw_payload"},
	}, 1, 0)
	if err != nil || len(rows) == 0 {
		return false, err
	}
	for _, earlier := range logicinvoke.DecisionsFromPayload(rows[0]["raw_payload"]) {
		if earlier.Key == e.decisions[0].Key {
			return false, nil
		}
	}
	if raw, ok := logicinvoke.PayloadWithDecisions(rows[0]["raw_payload"], e.decisions); ok {
		if _, err := m.deps.CRUD.Update(ctx, e.entity, e.id, map[string]any{"raw_payload": raw}); err != nil {
			return false, err
		}
	}
	return !strings.EqualFold(strings.TrimSpace(crud.Stringify(rows[0]["status"])), "voided"), nil
}

// reverseEarlierReturns takes back the new earn for returns of the sale that
// completed before it landed: their own events found no earn to reverse.
func (m *Module) reverseEarlierReturns(ctx context.Context, tenantID, companyID, customerID, saleID string) error {
	port := m.deps.CRUD
	scope := map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "sale_id": saleID,
		"__skip_total": true, "__fields": returnShareFields,
	}
	var sale map[string]any
	for offset := int32(0); ; offset += salePaymentPageSize {
		rets, _, err := port.List(ctx, "Return", scope, salePaymentPageSize, offset)
		if err != nil {
			return err
		}
		for _, ret := range rets {
			returnID := strings.TrimSpace(crud.Stringify(ret["id"]))
			if returnID == "" || isVoidedReturnRecord(ret) || !strings.EqualFold(strings.TrimSpace(crud.Stringify(ret["status"])), plugincaps.ReturnStatusCompleted) {
				continue
			}
			if sale == nil {
				sales, _, err := port.List(ctx, "Sale", map[string]any{"id": saleID, "tenant_id": tenantID, "company_id": companyID}, 1, 0)
				if err != nil {
					return err
				}
				if len(sales) == 0 {
					return nil
				}
				sale = sales[0]
			}
			share := returnedShare(ret, sale)
			if share <= 0 {
				continue
			}
			if err := m.svc.ReverseReturn(ctx, tenantID, customerID, saleID, returnID, share, false); err != nil {
				return err
			}
		}
		if int32(len(rets)) < salePaymentPageSize {
			return nil
		}
	}
}

// onSaleVoided takes back what a voided sale earned. With loyalty on the void
// did so itself (the reversal is once per sale); with it off nobody could.
func (m *Module) onSaleVoided(ctx context.Context, event events.Event) error {
	customerID, companyID := strings.TrimSpace(crud.Stringify(event.Payload["customer_id"])), eventCompanyID(event)
	if customerID == "" || companyID == "" || event.TenantID == "" || event.EntityID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: companyID})
	return retryable(m.svc.ReverseSale(ctx, event.TenantID, customerID, event.EntityID))
}

func (m *Module) onReturnCompleted(ctx context.Context, event events.Event) error {
	returnID := strings.TrimSpace(crud.Stringify(event.Payload["return_id"]))
	if returnID == "" {
		returnID = strings.TrimSpace(event.EntityID)
	}
	companyID := eventCompanyID(event)
	if returnID == "" || event.TenantID == "" || companyID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: companyID})
	logAttrs := []slog.Attr{
		slog.String("tenant_id", event.TenantID),
		slog.String("return_id", returnID),
		slog.String("module", "loyalty"),
		slog.String("operation", "reverse_return"),
	}
	fail := func(step string, err error) error {
		logging.InfraEvent(ctx, slog.LevelWarn, "loyalty.return_reversal_failed", append(logAttrs,
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "loyalty.module.return_completed."+step),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
		)...)
		return retryable(err)
	}

	port := m.deps.CRUD
	scoped := func(id string) map[string]any {
		return map[string]any{"id": id, "tenant_id": event.TenantID, "company_id": companyID}
	}
	returnFilter := scoped(returnID)
	returnFilter["__fields"] = returnShareFields
	rets, _, err := port.List(ctx, "Return", returnFilter, 1, 0)
	if err != nil {
		return fail("load_return", err)
	}
	if len(rets) == 0 || isVoidedReturnRecord(rets[0]) || !strings.EqualFold(strings.TrimSpace(crud.Stringify(rets[0]["status"])), plugincaps.ReturnStatusCompleted) {
		return nil
	}
	ret := rets[0]
	saleID := strings.TrimSpace(crud.Stringify(ret["sale_id"]))
	if saleID == "" {
		return nil
	}
	sales, _, err := port.List(ctx, "Sale", scoped(saleID), 1, 0)
	if err != nil {
		return fail("load_sale", err)
	}
	if len(sales) == 0 {
		return nil
	}
	customerID := strings.TrimSpace(crud.Stringify(sales[0]["customer_id"]))
	if customerID == "" {
		customerID = strings.TrimSpace(crud.Stringify(ret["customer_id"]))
	}
	share := returnedShare(ret, sales[0])
	if customerID == "" || share <= 0 {
		return nil
	}
	tenders, err := m.saleTenders(ctx, event.TenantID, companyID, saleID)
	if err != nil {
		return fail("sale_tenders", err)
	}
	restore := redeemIsDiscount(tenders, crud.Stringify(sales[0]["payment_method"]))
	if err := m.svc.ReverseReturn(ctx, event.TenantID, customerID, saleID, returnID, share, restore); err != nil {
		return fail("reverse_return", err)
	}
	return nil
}
