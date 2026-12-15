package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// claimExchangeCredit backs an exchange_credit tender with the return it
// comes from: the exchange sale must name a completed return of this company
// (payment_details.exchange_return_id) whose refund went to exchange credit,
// and spend no more than the credit still left on it. The return row is
// locked and records each sale's claim, so the credit is spent once, only by
// the return's customer, and what one sale leaves stays for the next (a
// failed or smaller exchange forfeits nothing). Without this any sale could
// be "paid" with an exchange_credit tender that no return funded.
func (s *DefaultService) claimExchangeCredit(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) error {
	var credit float64
	for _, t := range p.Tenders {
		if t.Method == exchangeCreditTender {
			credit += t.Amount.InexactFloat64()
		}
	}
	if credit = saleRound(p, credit); credit <= 0 {
		return nil
	}
	returnID := p.ExchangeReturnID
	if returnID == "" {
		return apperr.Validation("an exchange_credit payment needs the return it comes from (exchange_return_id)")
	}
	rows, _, err := repo.ListForUpdate(ctx, "Return", map[string]any{
		"id": returnID, "tenant_id": p.TenantID, "company_id": p.CompanyID,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return apperr.Validation("the return this exchange credit comes from was not found")
	}
	ret := rows[0]
	if strings.TrimSpace(crud.Stringify(ret["customer_id"])) != strings.TrimSpace(p.CustomerID) {
		return apperr.Validation("the exchange credit belongs to another customer's return")
	}
	origin := strings.TrimSpace(crud.Stringify(ret["sale_id"]))
	if origin == "" || strings.TrimSpace(p.OriginalSaleID) != origin {
		return apperr.Validation("the exchange credit belongs to another sale's return")
	}
	if !strings.EqualFold(strings.TrimSpace(crud.Stringify(ret["status"])), plugincaps.ReturnStatusCompleted) {
		return apperr.Validation("the return this exchange credit comes from is not completed")
	}
	raw := map[string]any{}
	for k, v := range asObject(ret["raw_payload"]) {
		raw[k] = v
	}
	var available float64
	for _, r := range conv.ExtractItems(raw["refunds"]) {
		if m, ok := r.(map[string]any); ok && crud.Stringify(m["method"]) == exchangeCreditTender {
			available += conv.ToFloat64(m["amount"])
		}
	}
	number := crud.Stringify(ret["return_number"])
	claims := exchangeClaims(raw)
	left := saleRound(p, available-exchangeClaimsTotal(claims, money.Decimals(p.Currency)))
	if saleMinor(p, credit) > saleMinor(p, left) {
		return apperr.Validation(fmt.Sprintf("exchange credit %v is more than the %v left on return %s", credit, left, number))
	}
	setExchangeClaims(raw, append(claims, exchangeClaim{SaleID: p.SaleID, Amount: credit}), money.Decimals(p.Currency))
	if _, err := repo.Update(ctx, "Return", returnID, map[string]any{"raw_payload": raw, "updated_at": time.Now().UTC()}); err != nil {
		return err
	}
	return nil
}

// exchangeClaim is one sale's spend of a return's exchange credit.
type exchangeClaim struct {
	SaleID string  `json:"sale_id"`
	Amount float64 `json:"amount"`
}

func exchangeClaims(raw map[string]any) []exchangeClaim {
	var out []exchangeClaim
	for _, c := range conv.ExtractItems(raw["exchange_claims"]) {
		if m, ok := c.(map[string]any); ok {
			out = append(out, exchangeClaim{SaleID: crud.Stringify(m["sale_id"]), Amount: conv.ToFloat64(m["amount"])})
		}
	}
	return out
}

func exchangeClaimsTotal(claims []exchangeClaim, decimals int) float64 {
	var sum float64
	for _, c := range claims {
		sum += c.Amount
	}
	return money.Round(sum, decimals)
}

// setExchangeClaims records the claims and the credit they used.
func setExchangeClaims(raw map[string]any, claims []exchangeClaim, decimals int) {
	rows := make([]any, len(claims))
	for i, c := range claims {
		rows[i] = map[string]any{"sale_id": c.SaleID, "amount": c.Amount}
	}
	raw["exchange_claims"] = rows
	raw["exchange_credit_used"] = exchangeClaimsTotal(claims, decimals)
}
