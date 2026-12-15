package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type stubSalesRepo struct {
	testutil.StubEntityRepository
}

// stubPOSLookupPort satisfies plugincaps.POSLookupPort for registry-backed
// sales tests. With a CRUD port it serves the seeded CashierSession rows the
// way POS does (open sessions only); without one any session is open and
// belongs to testCashierID.
type stubPOSLookupPort struct {
	crud plugincaps.CRUDPort
}

func (s stubPOSLookupPort) AuthorizeSaleSession(ctx context.Context, sessionID string, queuedAt *time.Time) (plugincaps.SaleSession, error) {
	if s.crud == nil {
		return plugincaps.SaleSession{ID: sessionID, CashierID: testCashierID, QueuedAt: queuedAt}, nil
	}
	scope := tenant.FromContext(ctx)
	rows, _, err := s.crud.List(ctx, "CashierSession", map[string]any{"id": sessionID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID}, 1, 0)
	if err != nil {
		return plugincaps.SaleSession{}, err
	}
	if len(rows) == 0 {
		return plugincaps.SaleSession{}, apperr.NotFound("CashierSession", sessionID)
	}
	if crud.Stringify(rows[0]["status"]) != "open" {
		return plugincaps.SaleSession{}, apperr.Conflict("the cashier session is not open")
	}
	return plugincaps.SaleSession{
		ID:          sessionID,
		RegisterID:  crud.Stringify(rows[0]["register_id"]),
		CashierID:   crud.Stringify(rows[0]["cashier_id"]),
		CashierName: crud.Stringify(rows[0]["cashier_name"]),
		QueuedAt:    queuedAt,
	}, nil
}

func (stubPOSLookupPort) IncrementSessionTotals(_ context.Context, _, _, _ string, _ float64, _ int, _, _, _ float64) error {
	return nil
}

func (stubPOSLookupPort) AdjustSessionTotalsForVoid(_ context.Context, _, _, _ string, _, _, _, _ float64) error {
	return nil
}

func (stubPOSLookupPort) AddSessionRefund(_ context.Context, _, _, _ string, _ float64) error {
	return nil
}

func (stubPOSLookupPort) GetRegister(_ context.Context, _ string) (map[string]any, error) {
	return nil, nil
}

func (stubPOSLookupPort) IncrementRegisterBalance(_ context.Context, _, _, _ string, _ float64) error {
	return nil
}

func registerTestLookupPorts(r pluginkit.ServiceRegistry, crudPort plugincaps.CRUDPort) {
	registerTestLookupPortsWithAuth(r, crudPort, permissiveAuthPort{})
}

func registerTestLookupPortsWithAuth(r pluginkit.ServiceRegistry, crudPort plugincaps.CRUDPort, auth plugincaps.AuthorizationPort) {
	r.Register(plugincaps.CapPOSLookup, stubPOSLookupPort{crud: crudPort})
	r.Register(plugincaps.CapAuthorization, auth)
	if crudPort != nil {
		r.Register(plugincaps.CapCustomerCredit, crudCustomerCreditPort{crud: crudPort})
		r.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(crudPort))
		r.Register(plugincaps.CapCustomerLookup, plugincaps.NewCRUDCustomerLookup(crudPort))
		r.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(crudPort))
		r.Register(plugincaps.CapInventoryStock, crudInventoryWrite{crud: crudPort})
		r.Register(plugincaps.CapFinanceLookup, plugincaps.NewCRUDFinanceLookup(crudPort))
		r.Register(plugincaps.CapGiftCard, crudGiftCardPort{crud: crudPort})
		r.Register(plugincaps.CapLoyaltyPoints, crudLoyaltyPointsPort{crud: crudPort})
		r.Register(plugincaps.CapFinancePost, &fakeFinancePost{repo: crudPort})
		r.Register(plugincaps.CapTaxCalculation, mockTaxPort{repo: crudPort})
		r.Register(plugincaps.CapFinanceReceivables, newFakeReceivables(crudPort))
		if !r.Has(plugincaps.CapTaxCalculation) {
			r.Register(plugincaps.CapTaxCalculation, mockTaxPort{repo: crudPort})
		}
	}
}

type crudGiftCardPort struct {
	crud plugincaps.CRUDPort
}

func (p crudGiftCardPort) ChargeByID(ctx context.Context, tenantID, companyID, cardID, _ string, amount float64, referenceType, referenceID string) error {
	row, err := p.crud.Get(ctx, "GiftCard", cardID)
	if err != nil || row == nil {
		return apperr.NotFound("GiftCard", cardID)
	}
	bal := conv.ToFloat64(row["current_balance"])
	if bal == 0 {
		bal = conv.ToFloat64(row["balance"])
	}
	newBal := bal - amount
	_, err = p.crud.Update(ctx, "GiftCard", cardID, map[string]any{"current_balance": newBal, "balance": newBal})
	if err != nil {
		return err
	}
	_, err = p.crud.Create(ctx, "GiftCardTransaction", map[string]any{
		"gift_card_id": cardID, "amount": -amount, "tenant_id": tenantID, "company_id": companyID,
		"reference_type": referenceType, "reference_id": referenceID,
	})
	return err
}

func (p crudGiftCardPort) RefundCharges(ctx context.Context, tenantID, companyID, referenceType, referenceID string) (float64, error) {
	rows, _, err := p.crud.List(ctx, "GiftCardTransaction", map[string]any{"tenant_id": tenantID}, 500, 0)
	if err != nil {
		return 0, err
	}
	refunded := map[string]bool{}
	for _, row := range rows {
		if crud.Stringify(row["transaction_type"]) == "REFUND" {
			refunded[crud.Stringify(row["reference_id"])] = true
		}
	}
	var total float64
	for _, row := range rows {
		ref := crud.Stringify(row["reference_id"])
		amount := conv.ToFloat64(row["amount"])
		if amount >= 0 || refunded[ref] || crud.Stringify(row["reference_type"]) != referenceType {
			continue
		}
		if ref != referenceID && !strings.HasPrefix(ref, referenceID+":") {
			continue
		}
		cardID := crud.Stringify(row["gift_card_id"])
		card, err := p.crud.Get(ctx, "GiftCard", cardID)
		if err != nil || card == nil {
			return 0, apperr.NotFound("GiftCard", cardID)
		}
		newBal := conv.ToFloat64(card["current_balance"]) - amount
		if _, err := p.crud.Update(ctx, "GiftCard", cardID, map[string]any{"current_balance": newBal, "balance": newBal}); err != nil {
			return 0, err
		}
		if _, err := p.crud.Create(ctx, "GiftCardTransaction", map[string]any{
			"gift_card_id": cardID, "amount": -amount, "tenant_id": tenantID, "company_id": companyID,
			"transaction_type": "REFUND", "reference_type": referenceType, "reference_id": ref,
		}); err != nil {
			return 0, err
		}
		total -= amount
	}
	return total, nil
}

// IssueCard issues (or loads CardNumber) through CRUD; the ISSUE/LOAD
// transaction row carries the reference so replays return the same card.
func (p crudGiftCardPort) IssueCard(ctx context.Context, req plugincaps.GiftCardIssueRequest) (*plugincaps.GiftCardIssueResult, error) {
	if req.Amount <= 0 {
		return nil, apperr.Validation("gift card amount must be greater than zero")
	}
	if req.ReferenceType == "" || req.ReferenceID == "" {
		return nil, apperr.Validation("gift card issue requires reference_type and reference_id")
	}
	rows, _, err := p.crud.List(ctx, "GiftCardTransaction", map[string]any{"tenant_id": req.TenantID}, 500, 0)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		kind := crud.Stringify(row["transaction_type"])
		if (kind != "ISSUE" && kind != "LOAD") || crud.Stringify(row["reference_type"]) != req.ReferenceType || crud.Stringify(row["reference_id"]) != req.ReferenceID {
			continue
		}
		cardID := crud.Stringify(row["gift_card_id"])
		card, err := p.crud.Get(ctx, "GiftCard", cardID)
		if err != nil || card == nil {
			return nil, apperr.NotFound("GiftCard", cardID)
		}
		return &plugincaps.GiftCardIssueResult{
			CardID: cardID, CardNumber: crud.Stringify(card["code"]), Balance: conv.ToFloat64(card["current_balance"]),
			Currency: req.Currency, Reloaded: kind == "LOAD", Idempotent: true,
		}, nil
	}
	if req.CardNumber != "" {
		items, _, err := p.crud.List(ctx, "GiftCard", map[string]any{"code": req.CardNumber, "tenant_id": req.TenantID}, 1, 0)
		if err != nil || len(items) == 0 {
			return nil, apperr.NotFound("GiftCard", req.CardNumber)
		}
		cardID := crud.Stringify(items[0]["id"])
		newBal := conv.ToFloat64(items[0]["current_balance"]) + req.Amount
		if _, err := p.crud.Update(ctx, "GiftCard", cardID, map[string]any{"current_balance": newBal, "balance": newBal, "status": "ACTIVE"}); err != nil {
			return nil, err
		}
		if _, err := p.crud.Create(ctx, "GiftCardTransaction", map[string]any{
			"gift_card_id": cardID, "amount": req.Amount, "tenant_id": req.TenantID, "company_id": req.CompanyID,
			"transaction_type": "LOAD", "reference_type": req.ReferenceType, "reference_id": req.ReferenceID,
		}); err != nil {
			return nil, err
		}
		return &plugincaps.GiftCardIssueResult{CardID: cardID, CardNumber: req.CardNumber, Balance: newBal, Currency: req.Currency, Reloaded: true}, nil
	}
	code := fmt.Sprintf("GC%014d", len(rows)+1)
	card, err := p.crud.Create(ctx, "GiftCard", map[string]any{
		"id": "gc-" + code, "code": code, "card_number": code, "tenant_id": req.TenantID, "company_id": req.CompanyID, "customer_id": req.CustomerID,
		"initial_balance": req.Amount, "current_balance": req.Amount, "balance": req.Amount, "status": "ACTIVE",
	})
	if err != nil {
		return nil, err
	}
	cardID := crud.Stringify(card["id"])
	if _, err := p.crud.Create(ctx, "GiftCardTransaction", map[string]any{
		"gift_card_id": cardID, "amount": req.Amount, "tenant_id": req.TenantID, "company_id": req.CompanyID,
		"transaction_type": "ISSUE", "reference_type": req.ReferenceType, "reference_id": req.ReferenceID,
	}); err != nil {
		return nil, err
	}
	return &plugincaps.GiftCardIssueResult{CardID: cardID, CardNumber: code, PIN: "000000", Balance: req.Amount, Currency: req.Currency}, nil
}

// VoidIssue reverses ISSUE/LOAD rows for the reference (exact or "ref:<n>").
func (p crudGiftCardPort) VoidIssue(ctx context.Context, tenantID, companyID, referenceType, referenceID string) (float64, error) {
	rows, _, err := p.crud.List(ctx, "GiftCardTransaction", map[string]any{"tenant_id": tenantID}, 500, 0)
	if err != nil {
		return 0, err
	}
	voided := map[string]bool{}
	for _, row := range rows {
		if crud.Stringify(row["transaction_type"]) == "VOID" {
			voided[crud.Stringify(row["gift_card_id"])+"|"+crud.Stringify(row["reference_id"])] = true
		}
	}
	var total float64
	for _, row := range rows {
		kind := crud.Stringify(row["transaction_type"])
		ref := crud.Stringify(row["reference_id"])
		cardID := crud.Stringify(row["gift_card_id"])
		if (kind != "ISSUE" && kind != "LOAD") || crud.Stringify(row["reference_type"]) != referenceType || voided[cardID+"|"+ref] {
			continue
		}
		if ref != referenceID && !strings.HasPrefix(ref, referenceID+":") {
			continue
		}
		amount := conv.ToFloat64(row["amount"])
		card, err := p.crud.Get(ctx, "GiftCard", cardID)
		if err != nil || card == nil {
			return 0, apperr.NotFound("GiftCard", cardID)
		}
		bal := conv.ToFloat64(card["current_balance"])
		if bal < amount {
			return 0, apperr.Validation("gift card has already been used; it cannot be voided")
		}
		newBal := bal - amount
		if _, err := p.crud.Update(ctx, "GiftCard", cardID, map[string]any{"current_balance": newBal, "balance": newBal}); err != nil {
			return 0, err
		}
		if _, err := p.crud.Create(ctx, "GiftCardTransaction", map[string]any{
			"gift_card_id": cardID, "amount": -amount, "tenant_id": tenantID, "company_id": companyID,
			"transaction_type": "VOID", "reference_type": referenceType, "reference_id": ref,
		}); err != nil {
			return 0, err
		}
		total += amount
	}
	return total, nil
}

type crudLoyaltyPointsPort struct {
	crud plugincaps.CRUDPort
}

func (p crudLoyaltyPointsPort) AwardPoints(context.Context, string, string, float64, string, string) error {
	return nil
}

func (p crudLoyaltyPointsPort) QuoteEarn(context.Context, string, string, string, float64, string) (plugincaps.LoyaltyEarnQuote, error) {
	return plugincaps.LoyaltyEarnQuote{Multiplier: 1, Tier: "bronze"}, nil
}

func (p crudLoyaltyPointsPort) RedeemPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error {
	items, _, err := p.crud.List(ctx, "LoyaltyAccount", map[string]any{"customer_id": customerID, "tenant_id": tenantID}, 1, 0)
	if err != nil || len(items) == 0 {
		return apperr.NotFound("LoyaltyAccount", customerID)
	}
	id := crud.Stringify(items[0]["id"])
	bal := conv.ToFloat64(items[0]["total_points"]) - points
	if _, err := p.crud.Update(ctx, "LoyaltyAccount", id, map[string]any{"total_points": bal}); err != nil {
		return err
	}
	_, err = p.crud.Create(ctx, "LoyaltyLedger", map[string]any{
		"customer_id": customerID, "points": -points, "tenant_id": tenantID,
		"reference_type": referenceType, "reference_id": referenceID, "transaction_type": "redeem",
	})
	return err
}

func (p crudLoyaltyPointsPort) RestoreReturnPoints(_ context.Context, _, _, _, _, _ string, points float64) (float64, error) {
	return points, nil
}

func (p crudLoyaltyPointsPort) ReverseSale(ctx context.Context, tenantID, _, customerID, saleID string) error {
	rows, _, err := p.crud.List(ctx, "LoyaltyLedger", map[string]any{"customer_id": customerID, "tenant_id": tenantID}, 500, 0)
	if err != nil {
		return err
	}
	var net float64
	for _, row := range rows {
		if crud.Stringify(row["reference_id"]) != saleID {
			continue
		}
		if crud.Stringify(row["transaction_type"]) == "void" {
			return nil
		}
		net += conv.ToFloat64(row["points"])
	}
	items, _, err := p.crud.List(ctx, "LoyaltyAccount", map[string]any{"customer_id": customerID, "tenant_id": tenantID}, 1, 0)
	if err != nil || len(items) == 0 {
		return err
	}
	bal := max(conv.ToFloat64(items[0]["total_points"])-net, 0)
	if _, err := p.crud.Update(ctx, "LoyaltyAccount", crud.Stringify(items[0]["id"]), map[string]any{"total_points": bal}); err != nil {
		return err
	}
	_, err = p.crud.Create(ctx, "LoyaltyLedger", map[string]any{
		"customer_id": customerID, "points": -net, "tenant_id": tenantID,
		"reference_type": "sale", "reference_id": saleID, "transaction_type": "void",
	})
	return err
}

// crudCustomerCreditPort mutates Customer.account_balance via CRUD for tests using MockEntityRepository.
type crudCustomerCreditPort struct {
	crud plugincaps.CRUDPort
}

// IssueStoreCredit / RedeemStoreCredit mirror the customers service on
// Customer.store_credit_balance plus a CustomerTransaction row, idempotent on
// (customer, reference_type, reference_id, transaction_type).
func (p crudCustomerCreditPort) IssueStoreCredit(ctx context.Context, req plugincaps.StoreCreditRequest) (*plugincaps.StoreCreditResult, error) {
	return p.moveStoreCredit(ctx, req, req.Amount, "store_credit_issue")
}

func (p crudCustomerCreditPort) RedeemStoreCredit(ctx context.Context, req plugincaps.StoreCreditRequest) (*plugincaps.StoreCreditResult, error) {
	return p.moveStoreCredit(ctx, req, -req.Amount, "store_credit_redemption")
}

func (p crudCustomerCreditPort) moveStoreCredit(ctx context.Context, req plugincaps.StoreCreditRequest, delta float64, defaultType string) (*plugincaps.StoreCreditResult, error) {
	txType := req.TransactionType
	if txType == "" {
		txType = defaultType
	}
	if req.ReferenceID != "" {
		prior, _, err := p.crud.List(ctx, "CustomerTransaction", map[string]any{
			"customer_id": req.CustomerID, "reference_type": req.ReferenceType,
			"reference_id": req.ReferenceID, "transaction_type": txType,
		}, 1, 0)
		if err != nil {
			return nil, err
		}
		if len(prior) > 0 {
			after := conv.ToFloat64(prior[0]["balance_after"])
			return &plugincaps.StoreCreditResult{BalanceBefore: after - conv.ToFloat64(prior[0]["amount"]), BalanceAfter: after, TransactionID: crud.Stringify(prior[0]["id"]), Idempotent: true}, nil
		}
	}
	row, err := p.crud.Get(ctx, "Customer", req.CustomerID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFound("Customer", req.CustomerID)
	}
	bal := conv.ToFloat64(row["store_credit_balance"])
	if bal+delta < -1e-9 {
		return nil, apperr.InsufficientBalance(fmt.Sprintf("insufficient store credit: %.2f available, %.2f requested", bal, -delta))
	}
	newBal := bal + delta
	if _, err := p.crud.Update(ctx, "Customer", req.CustomerID, map[string]any{"store_credit_balance": newBal}); err != nil {
		return nil, err
	}
	id := "sc-" + req.ReferenceType + "-" + req.ReferenceID + "-" + txType
	if _, err := p.crud.Create(ctx, "CustomerTransaction", map[string]any{
		"id": id, "tenant_id": req.TenantID, "company_id": req.CompanyID, "customer_id": req.CustomerID,
		"transaction_type": txType, "reference_type": req.ReferenceType, "reference_id": req.ReferenceID,
		"payment_method": "store_credit", "amount": delta, "balance_after": newBal, "notes": req.Notes,
	}); err != nil {
		return nil, err
	}
	return &plugincaps.StoreCreditResult{BalanceBefore: bal, BalanceAfter: newBal, TransactionID: id}, nil
}

var _ plugincaps.CustomerCreditPort = crudCustomerCreditPort{}

type stubTxManager struct{}

func (s *stubTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, nil)
}

func (s *stubTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, nil)
}
