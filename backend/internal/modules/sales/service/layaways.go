package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Layaways: goods set aside at the till for a customer who pays for them in
// parts. A layaway is a sales order confirmed at the till's prices, so its stock
// is held in the till's warehouse and nobody else is sold it; what is paid is a
// deposit of that order. Nothing is sold until the customer collects: the
// invoice made then books the revenue, the tax and the cost, and the deposits
// settle it.

const maxLayawayLines = 100

// layawayPlan is a layaway priced and checked, before anything is written.
type layawayPlan struct {
	till      saleParams
	settings  salessettings.Settings
	warehouse string
	order     map[string]any
	products  map[string]*types.Product
	decimals  int
	quote     types.LayawayQuote
	today     time.Time
}

// QuoteLayaway is what the lines come to at the till's prices, and the first
// payment and last day the company's rule asks for.
func (s *DefaultService) QuoteLayaway(ctx context.Context, req types.LayawayQuoteRequest) (*types.LayawayQuote, error) {
	if _, err := s.tillOrdersPort(ctx); err != nil {
		return nil, err
	}
	plan, err := s.planLayaway(ctx, req)
	if err != nil {
		return nil, err
	}
	return &plan.quote, nil
}

func (s *DefaultService) planLayaway(ctx context.Context, req types.LayawayQuoteRequest) (*layawayPlan, error) {
	if len(req.Lines) == 0 || len(req.Lines) > maxLayawayLines {
		return nil, apperr.Validation(fmt.Sprintf("set aside 1 to %d items at a time", maxLayawayLines))
	}
	scope := tenant.FromContext(ctx)
	till, err := s.bindSaleSession(ctx, saleParams{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, RegisterID: req.RegisterID, SessionID: req.SessionID,
	})
	if err != nil {
		return nil, err
	}
	plan := &layawayPlan{till: till, products: map[string]*types.Product{}}
	if plan.settings, err = salessettings.Load(ctx, s.Repo(), scope.CompanyID); err != nil {
		return nil, err
	}
	if !plan.settings.Layaway {
		return nil, apperr.Conflict("Setting goods aside is off. Turn it on in Settings, Sales.")
	}
	if plan.settings.LayawayKeepPercent > 0 {
		if _, err := s.layawayKeepAccount(ctx, plan.settings.LayawayKeepAccountID); err != nil {
			return nil, err
		}
	}
	if plan.till.CustomerID, err = invoiceCustomerID(ctx, s.customerLookup, req.CustomerID, false); err != nil {
		return nil, err
	}
	if plan.till.CustomerID == "" {
		return nil, apperr.Validation("Choose the customer the goods are set aside for.")
	}
	if plan.warehouse, err = s.resolveSaleWarehouseID(ctx, plan.till); err != nil {
		return nil, err
	}
	items, err := s.layawayItems(ctx, plan, req.Lines)
	if err != nil {
		return nil, err
	}
	plan.order = map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "customer_id": plan.till.CustomerID, "items": items,
	}
	hooks := salesDocumentHooks{deps: s.deps, doc: salesOrderDocument, catalog: s.catalogLookup, taxer: docpricing.CatalogTaxer(s.catalogLookup, s.taxCalc)}
	if err := hooks.price(ctx, scope.CompanyID, plan.order); err != nil {
		return nil, err
	}
	pricing, err := s.companySalePricing(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	plan.decimals = money.Decimals(pricing.Currency)
	forbidden, err := s.pricesTheRuleForbids(ctx, plan.order, plan.decimals)
	if err != nil {
		return nil, err
	}
	if forbidden != "" {
		return nil, logicinvoke.Refused(ctx, minPriceGuardLogicKey,
			apperr.Validation(forbidden+". These goods cannot be set aside at this price. Sell them now, and a manager can approve it."))
	}
	plan.today = s.companyToday(ctx)
	total := money.Round(conv.ToFloat64(plan.order["total"]), plan.decimals)
	if total <= 0 {
		return nil, apperr.Validation("There is nothing to pay for these goods.")
	}
	if err := s.refuseUnapprovedLayaway(ctx, pricing.Currency, total, plan.decimals); err != nil {
		return nil, err
	}
	plan.quote = types.LayawayQuote{
		Currency: pricing.Currency, Total: total, Tax: money.Round(conv.ToFloat64(plan.order["tax_amount"]), plan.decimals),
		FirstPayment: money.Round(total*float64(plan.settings.LayawayFirstPercent)/100, plan.decimals),
		CollectBy:    plan.today.AddDate(0, 0, plan.settings.LayawayDays).Format(time.DateOnly),
		KeepPercent:  float64(plan.settings.LayawayKeepPercent),
	}
	if plan.quote.Lines, err = s.tillOrderLines(ctx, plan.order, plan.decimals); err != nil {
		return nil, err
	}
	return plan, nil
}

// layawayItems prices the lines as a sale at this till would.
func (s *DefaultService) layawayItems(ctx context.Context, plan *layawayPlan, lines []types.LayawayLine) ([]any, error) {
	items := make([]any, 0, len(lines))
	for _, line := range lines {
		productID, variantID := strings.TrimSpace(line.ProductID), strings.TrimSpace(line.ProductVariantID)
		if productID == "" || !(line.Quantity > 0) {
			return nil, apperr.Validation("each item needs a product and a quantity above zero")
		}
		product := plan.products[productID]
		if product == nil {
			row, err := s.catalogLookup.GetProductRecord(ctx, productID)
			if err != nil {
				return nil, err
			}
			if product, err = conv.ToStructResult[*types.Product](row); err != nil {
				return nil, apperr.Wrap("read product", err)
			}
			plan.products[productID] = product
		}
		if isGiftCardProduct(product) {
			return nil, apperr.Validation(product.Name + " is a gift card. Sell it at once; it cannot be set aside.")
		}
		price, err := s.saleLineUnitPrice(ctx, plan.till, types.ProcessSaleItem{ProductID: productID, VariantID: variantID, Quantity: line.Quantity})
		if err != nil {
			return nil, err
		}
		item := map[string]any{"product_id": productID, "quantity": line.Quantity, "unit_price": price}
		if variantID != "" {
			item["product_variant_id"] = variantID
		}
		items = append(items, item)
	}
	return items, nil
}

// CreateLayaway sets the goods aside and takes the first payment, in one step.
func (s *DefaultService) CreateLayaway(ctx context.Context, req types.CreateLayawayRequest) (*types.CreateLayawayResponse, error) {
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	port, err := s.tillOrdersPort(ctx)
	if err != nil {
		return nil, err
	}
	var out *types.CreateLayawayResponse
	attempt := func() error {
		return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
			made, err := s.layaways.OfRequest(txCtx, key)
			if err != nil {
				return err
			}
			if made == nil {
				if made, err = s.makeLayaway(txCtx, port, req, key); err != nil {
					return err
				}
			}
			out, err = s.layawayMade(txCtx, port, made, key)
			return err
		})
	}
	err = attempt()
	if pgerr.IsUniqueViolationOf(err, "layaways_request_key") {
		// The same request got there first: answer with what it made.
		err = attempt()
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

func layawayDepositKey(key string) string { return "layaway:" + key }

func (s *DefaultService) makeLayaway(ctx context.Context, port plugincaps.OrderDepositsPort, req types.CreateLayawayRequest, key string) (*types.Layaway, error) {
	rulesCtx, decisions := logicinvoke.WithDecisions(ctx)
	plan, err := s.planLayaway(rulesCtx, types.LayawayQuoteRequest{
		RegisterID: req.RegisterID, SessionID: req.SessionID, CustomerID: req.CustomerID, Lines: req.Lines,
	})
	if err != nil {
		return nil, err
	}
	d, quote := plan.decimals, plan.quote
	if money.ToMinor(req.Total, d) != money.ToMinor(quote.Total, d) {
		return nil, apperr.Conflict(fmt.Sprintf("A price changed: the goods now come to %s %.*f. Tell the customer and try again.", quote.Currency, d, quote.Total)).
			WithDetails(map[string]any{"reason": "total_changed", "total": quote.Total})
	}
	if money.ToMinor(req.Amount, d) < money.ToMinor(quote.FirstPayment, d) || req.Amount <= 0 {
		return nil, apperr.Validation(fmt.Sprintf("The first payment is at least %s %.*f.", quote.Currency, d, quote.FirstPayment))
	}
	collectBy, err := layawayDay(req.CollectBy, plan.today)
	if err != nil {
		return nil, err
	}
	if collectBy == "" {
		collectBy = quote.CollectBy
	}
	if collectBy > quote.CollectBy {
		return nil, apperr.Validation("The last day to collect is at most " + quote.CollectBy + ".")
	}
	// The customer before the goods, as confirming an order locks them: the
	// first payment changes their balance.
	if err := s.lockCustomer(ctx, plan.till.CustomerID); err != nil {
		return nil, err
	}
	ctx = audit.OnlyCommitted(ctx)
	order, err := s.setGoodsAside(ctx, plan, quote.FirstPayment, req.Notes, decisions.List())
	if err != nil {
		return nil, err
	}
	made := types.Layaway{
		SalesOrderID: conv.AsString(order["id"]), RegisterID: plan.till.RegisterID, CollectBy: collectBy,
		KeepPercent: quote.KeepPercent, RequestKey: key, CreatedBy: tenant.FromContext(ctx).UserID,
	}
	if made.KeepPercent > 0 {
		made.KeepAccountID = plan.settings.LayawayKeepAccountID
	}
	if err := s.layaways.Create(ctx, made); err != nil {
		return nil, err
	}
	opened, err := s.openDepositDocument(ctx, made.SalesOrderID, "", true)
	if err != nil {
		return nil, err
	}
	method := strings.ToLower(strings.TrimSpace(req.PaymentMethod))
	if method == "" {
		method = "cash"
	}
	if _, err := s.takeDeposit(ctx, port, opened, types.TakeOrderDepositRequest{
		SalesOrderID: made.SalesOrderID, Amount: req.Amount, Reference: req.Reference,
		RegisterID: plan.till.RegisterID, SessionID: plan.till.SessionID,
	}, method, layawayDepositKey(key)); err != nil {
		return nil, err
	}
	s.WriteAudit(ctx, "layaway_created", made.SalesOrderID, map[string]any{
		"order_number": order["order_number"], "register_id": made.RegisterID, "collect_by": made.CollectBy, "total": quote.Total, "first_payment": req.Amount,
	})
	layaway, err := s.layawayOf(ctx, opened)
	if err != nil {
		return nil, err
	}
	return layaway, announceLayaway(ctx, order, nil, layaway)
}

// announceLayaway tells workflows of goods set aside, handed over or put back,
// and of another last day. before is nil for new ones. The events of the sales
// order do not say that its goods were set aside.
func announceLayaway(ctx context.Context, order map[string]any, before, layaway *types.Layaway) error {
	if before == nil {
		return crud.PublishCreated(ctx, "Layaway", layaway.ID, layawayRecord(order, layaway))
	}
	return crud.PublishUpdated(ctx, "Layaway", layaway.ID, layawayRecord(order, before), layawayRecord(order, layaway))
}

func layawayRecord(order map[string]any, l *types.Layaway) map[string]any {
	return map[string]any{
		"id": l.ID, "status": l.State, "sales_order_id": l.SalesOrderID, "order_number": order["order_number"],
		"customer_id": order["customer_id"], "customer_name": order["customer_name"], "total": order["total"],
		"register_id": l.RegisterID, "collect_by": l.CollectBy, "keep_percent": l.KeepPercent, "cancel_reason": l.CancelReason,
	}
}

// layawayDay is a day the customer may be given, today or later; "" when none
// is asked for.
func layawayDay(asked string, today time.Time) (string, error) {
	if asked = strings.TrimSpace(asked); asked == "" {
		return "", nil
	}
	day, err := time.Parse(time.DateOnly, asked)
	if err != nil {
		return "", apperr.Validation("collect_by must be a date (YYYY-MM-DD)")
	}
	if day.Before(today) {
		return "", apperr.Validation("The last day to collect is today or later.")
	}
	return asked, nil
}

// setGoodsAside makes the sales order and holds its stock. The prices are the
// shop's own and the goods stay until they are paid for, so it is not submitted
// for approval and takes no credit; goods the shop does not have are refused,
// also when orders may wait for stock. What the business rules decided about it
// stays on the order.
func (s *DefaultService) setGoodsAside(ctx context.Context, plan *layawayPlan, first float64, notes string, ruled []logicinvoke.Decision) (map[string]any, error) {
	data := map[string]any{
		"tenant_id": plan.till.TenantID, "company_id": plan.till.CompanyID, "customer_id": plan.till.CustomerID,
		"items": plan.order["items"], "warehouse_id": orNil(plan.warehouse), "notes": strings.TrimSpace(notes),
		"payment_terms": "immediate", "sales_rep_id": orNil(plan.till.CashierID), "created_by_id": orNil(tenant.FromContext(ctx).UserID),
	}
	if first > 0 {
		data[fieldDepositAmount] = first
	}
	created, err := s.salesOrders.Create(ctx, data)
	if err != nil {
		return nil, err
	}
	id := conv.AsString(created["id"])
	port, err := s.salesOrderStock(ctx)
	if err == nil {
		err = holdWhatIsHere(ctx, port, created, plan)
	}
	if err != nil && !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, err
	}
	patch := map[string]any{"status": salesOrderConfirmed}
	if raw, ok := logicinvoke.PayloadWithDecisions(created["raw_payload"], ruled); ok {
		patch["raw_payload"] = raw
	}
	confirmed, err := s.Repo().Update(ctx, entitySalesOrder, id, patch)
	if err != nil {
		return nil, err
	}
	return confirmed, crud.PublishStatusChange(ctx, entitySalesOrder, id, created, confirmed)
}

// holdWhatIsHere holds the order's stock and refuses goods the till's warehouse
// does not have, also in a company that sells below zero.
func holdWhatIsHere(ctx context.Context, port plugincaps.SalesOrderStockPort, order map[string]any, plan *layawayPlan) error {
	if err := port.KeepSetAsideBundles(ctx, order); err != nil {
		return err
	}
	if err := port.HoldSalesOrderStock(ctx, order, plan.warehouse); err != nil {
		return err
	}
	held, err := port.SalesOrderStock(ctx, order, plan.warehouse)
	if err != nil {
		return err
	}
	var short []string
	for _, stock := range held {
		if stock.Waiting() > 0 && stock.Line < len(plan.quote.Lines) {
			short = append(short, plan.quote.Lines[stock.Line].Name)
		}
	}
	if len(short) > 0 {
		return apperr.InsufficientStock("There is not enough of these here to set aside: " + strings.Join(short, ", ") + ".")
	}
	return nil
}

// layawayMade is the answer to the request that made it, repeated or not.
func (s *DefaultService) layawayMade(ctx context.Context, port plugincaps.OrderDepositsPort, made *types.Layaway, key string) (*types.CreateLayawayResponse, error) {
	opened, err := s.openDepositDocument(ctx, made.SalesOrderID, "", false)
	if err != nil {
		return nil, err
	}
	view, err := s.tillOrder(ctx, port, opened)
	if err != nil {
		return nil, err
	}
	out := &types.CreateLayawayResponse{TillOrder: *view}
	for _, deposit := range view.Order.Deposits {
		if deposit.RequestKey == layawayDepositKey(key) {
			out.Deposit = deposit
		}
	}
	return out, nil
}

// refuseUnpaidLayaway keeps goods set aside in the shop until they are paid for.
func (s *DefaultService) refuseUnpaidLayaway(ctx context.Context, order map[string]any) error {
	if s.layaways == nil {
		return nil
	}
	id := conv.AsString(order["id"])
	layaway, err := s.layaways.OfOrder(ctx, id)
	if err != nil || layaway == nil {
		return err
	}
	port, err := s.depositsNeedFinance(ctx)
	if err != nil {
		return err
	}
	opened, err := s.openDepositDocument(ctx, id, "", false)
	if err != nil {
		return err
	}
	at, err := s.orderDeposits(ctx, port, opened)
	if err != nil {
		return err
	}
	switch {
	case at.LeftToPay > 0:
		return apperr.Conflict(fmt.Sprintf("These goods are set aside until they are paid for. %s %.*f is left to pay.", at.Currency, opened.decimals, at.LeftToPay)).
			WithDetails(map[string]any{"reason": "layaway_unpaid", "left_to_pay": at.LeftToPay})
	case at.AwaitingRefund > 0:
		return apperr.Conflict("A refund of what was paid for these goods is waiting for approval. Settle it first.")
	}
	return nil
}

// tillOrderLines are the items of an order as the till shows them.
func (s *DefaultService) tillOrderLines(ctx context.Context, order map[string]any, decimals int) ([]types.TillOrderLine, error) {
	lines, err := decodeSalesDocumentLines(order["items"])
	if err != nil {
		return nil, err
	}
	refs := make([]types.ProcessSaleItem, 0, len(lines))
	for _, l := range lines {
		if l.ProductID != "" {
			refs = append(refs, types.ProcessSaleItem{ProductID: l.ProductID, VariantID: l.VariantID})
		}
	}
	rows, err := loadSaleTracking(ctx, s.Repo(), refs)
	if err != nil {
		return nil, err
	}
	raw := conv.ExtractItems(order["items"])
	out := make([]types.TillOrderLine, 0, len(lines))
	for i, l := range lines {
		discount := l.Discount
		gross := l.Quantity * l.UnitPrice
		if strings.EqualFold(strings.TrimSpace(l.DiscountType), "percent") {
			discount = gross * discount / 100
		}
		line := types.TillOrderLine{
			Line: i, ProductID: l.ProductID, ProductVariantID: l.VariantID, Name: l.ProductName,
			Quantity: l.Quantity, UnitPrice: l.UnitPrice, Total: money.Round(gross-discount, decimals), ToCollect: l.Quantity,
		}
		if i < len(raw) {
			if item, ok := raw[i].(map[string]any); ok {
				line.ToCollect = orderbilling.ToShip(item)
			}
		}
		product, variant := saleLineRefs(types.ProcessSaleItem{ProductID: l.ProductID, VariantID: l.VariantID})
		switch t := newLineTracking(rows[product], rows[variant]); {
		case t.serial:
			line.Tracks = "serial"
		case t.batch:
			line.Tracks = "batch"
		}
		if row := rows[product]; row != nil {
			item, err := conv.ToStructResult[*catalogrow.Product](row)
			if err != nil {
				return nil, apperr.Wrap("read product", err)
			}
			line.MinAge = item.RequiredAge()
		}
		out = append(out, line)
	}
	return out, nil
}
