package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const (
	refundOriginalPayment = "original_payment"
	// exchangeCreditTender carries a return's value to the exchange sale that
	// spends it (both post it to undeposited funds, so it nets out).
	exchangeCreditTender = "exchange_credit"
)

func returnRefundMethodLabel(requested string, tenders []returnRefundTender) string {
	switch len(tenders) {
	case 0:
		return requested
	case 1:
		return tenders[0].Method
	}
	return "split"
}

// allocateReturnRefund decides which tenders the refund goes back through.
// What the sale paid in points goes back as points first, whatever the
// method: a cash, card, store-credit or exchange refund of it would turn
// points into money (exchange credit not spent on the replacement is later
// refunded as money). An exchange then holds up to the replacement goods'
// value as exchange credit, and the rest goes through the refund method.
// original_payment spreads it over what the sale's tenders took, less what
// earlier returns already gave back through them; gift-card portions are
// loaded back onto the cards the sale charged.
func (s *DefaultService) allocateReturnRefund(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID string,
	saleRow map[string]any,
	req ProcessReturnRequest,
	net float64,
) (*saleRefundHistory, []returnRefundTender, error) {
	d := saleRowDecimals(saleRow)
	net = money.Round(net, d)
	if net <= 0 {
		return &saleRefundHistory{}, nil, nil
	}
	if req.ExchangeCredit < 0 || math.IsNaN(req.ExchangeCredit) || math.IsInf(req.ExchangeCredit, 0) {
		return nil, nil, apperr.Validation("exchange_credit cannot be negative")
	}
	hasCustomer := strings.TrimSpace(crud.Stringify(saleRow["customer_id"])) != ""
	if err := checkRefundMethod(req.RefundMethod, hasCustomer); err != nil {
		return nil, nil, err
	}
	history, err := s.loadSaleRefundHistory(ctx, repo, tenantID, companyID, saleRow)
	if err != nil {
		return nil, nil, err
	}
	remaining := history.remaining
	var out []returnRefundTender
	for _, t := range remaining {
		if tender.Classify(t.Method) != tender.Loyalty || t.Amount <= 0 || money.ToMinor(net, d) <= 0 {
			continue
		}
		take := money.Round(math.Min(net, t.Amount), d)
		out = append(out, returnRefundTender{Method: tender.KeyLoyalty, Amount: take})
		net = money.Round(net-take, d)
	}
	if money.ToMinor(net, d) <= 0 {
		return history, out, nil
	}
	if exchange := money.Round(math.Min(req.ExchangeCredit, net), d); exchange > 0 {
		out = append(out, returnRefundTender{Method: exchangeCreditTender, Amount: exchange})
		net = money.Round(net-exchange, d)
		if net <= 0 {
			return history, out, nil
		}
	}
	allowPrepaid := false
	for _, t := range remaining {
		if t.Method == prepaidOrderTender && t.Amount > 0 {
			allowPrepaid, err = s.canRefundPrepaidOnlineOrder(ctx, crud.Stringify(saleRow["id"]))
			if err != nil {
				return nil, nil, err
			}
			break
		}
	}
	rest, err := allocateRefundTendersWithPrepaid(saleRow, remaining, req.RefundMethod, net, allowPrepaid)
	if err != nil {
		return nil, nil, err
	}
	return history, append(out, rest...), nil
}

func checkRefundMethod(method string, hasCustomer bool) error {
	switch {
	case strings.EqualFold(strings.TrimSpace(method), exchangeCreditTender):
	case tender.Classify(method) == tender.StoreCredit:
		if !hasCustomer {
			return apperr.Validation("store credit needs a customer on the sale; choose another refund method")
		}
	case tender.Classify(method) == tender.Cash:
	case method == refundOriginalPayment || method == "original":
	case tender.Classify(method) == tender.Card:
	default:
		return apperr.Validation("unsupported refund method: " + method)
	}
	return nil
}

// allocateRefundTenders refunds net, the part not given back as points or
// held as exchange credit, through one refund method.
func allocateRefundTenders(saleRow map[string]any, remaining []voidTender, method string, net float64) ([]returnRefundTender, error) {
	return allocateRefundTendersWithPrepaid(saleRow, remaining, method, net, false)
}

func allocateRefundTendersWithPrepaid(saleRow map[string]any, remaining []voidTender, method string, net float64, allowPrepaid bool) ([]returnRefundTender, error) {
	d := saleRowDecimals(saleRow)
	switch {
	case strings.EqualFold(strings.TrimSpace(method), exchangeCreditTender):
		return []returnRefundTender{{Method: exchangeCreditTender, Amount: net}}, nil
	case tender.Classify(method) == tender.StoreCredit:
		return []returnRefundTender{{Method: tender.KeyStoreCredit, Amount: net}}, nil
	case tender.Classify(method) == tender.Cash:
		return []returnRefundTender{{Method: "cash", Amount: net}}, nil
	}
	cardOnly := tender.Classify(method) == tender.Card
	var out []returnRefundTender
	add := func(m string, amount float64) {
		if tender.Classify(m) == tender.Account {
			m = tender.KeyAccountCredit
		}
		for i := range out {
			if out[i].Method == m {
				out[i].Amount = money.Round(out[i].Amount+amount, d)
				return
			}
		}
		out = append(out, returnRefundTender{Method: m, Amount: money.Round(amount, d)})
	}
	left := money.Round(net, d)
	for _, t := range remaining {
		if money.ToMinor(left, d) <= 0 {
			break
		}
		// An exchange_credit tender moved no money: it spent an earlier
		// return's credit. Giving it back as "exchange credit" would book a
		// completed refund that pays nothing and make the credit spendable
		// again, so that part is refunded in cash or store credit. Points
		// were given back before this. What a guest paid on the ordering page
		// goes back through the durable refund-job queue only when the online
		// order is confirmed paid.
		if t.Amount <= 0 || t.Method == exchangeCreditTender || (t.Method == prepaidOrderTender && !allowPrepaid) || tender.Classify(t.Method) == tender.Loyalty ||
			(cardOnly && tender.Classify(t.Method) != tender.Card && (!allowPrepaid || t.Method != prepaidOrderTender)) {
			continue
		}
		take := math.Min(left, t.Amount)
		add(t.Method, take)
		left = money.Round(left-take, d)
	}
	if money.ToMinor(left, d) > 0 {
		if cardOnly {
			return nil, apperr.Validation(fmt.Sprintf("the sale's card payments cannot take back %.*f more; choose another refund method", d, left))
		}
		return nil, apperr.Validation(fmt.Sprintf("the refund is %.*f more than the sale's payments can take back; choose cash or store credit", d, left))
	}
	return out, nil
}

type saleRefundHistory struct {
	remaining       []voidTender
	reloaded        map[string]float64
	loyaltyTendered float64
}

func (s *DefaultService) loadSaleRefundHistory(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID string,
	saleRow map[string]any,
) (*saleRefundHistory, error) {
	saleID := crud.Stringify(saleRow["id"])
	tenders, err := loadSalePaymentTenders(ctx, repo, tenantID, companyID, saleID)
	if err != nil {
		return nil, err
	}
	d := saleRowDecimals(saleRow)
	history := &saleRefundHistory{remaining: make([]voidTender, 0, len(tenders)), reloaded: map[string]float64{}}
	refunded := map[string]float64{}
	filters := map[string]any{
		"tenant_id":      tenantID,
		"company_id":     companyID,
		"reference_type": "sale",
		"reference_id":   saleID,
		"payment_type":   paymentTypeReturnRefund,
		"__skip_total":   true,
		"__fields":       []string{"status", "amount", "payment_method", "raw_payload"},
	}
	for offset := int32(0); ; offset += refundPage {
		rows, _, err := repo.List(ctx, "Payment", filters, refundPage, offset)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "sales.return.refunds_list_failed", "sales.service", "return_refunds", err)
		}
		for _, row := range rows {
			switch strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"]))) {
			case "cancelled", "failed":
				continue
			}
			amount, valid := conv.AsFloat64(row["amount"])
			if !valid {
				return nil, apperr.Validation("a prior return refund has an invalid amount")
			}
			amount = math.Abs(amount)
			if _, ok := money.ToMinorChecked(amount, d); !ok {
				return nil, apperr.Validation("a prior return refund exceeds the supported range")
			}
			method := strings.TrimSpace(crud.Stringify(row["payment_method"]))
			if method == "" && amount > 0 {
				return nil, apperr.Validation("a prior return refund has no payment method")
			}
			refunded[tender.Key(method)] += amount
			for _, card := range conv.ExtractItems(asObject(row["raw_payload"])["gift_cards"]) {
				if c, ok := card.(map[string]any); ok {
					history.reloaded[crud.Stringify(c["key"])] += conv.ToFloat64(c["amount"])
				}
			}
		}
		if int32(len(rows)) < refundPage {
			break
		}
	}
	for _, t := range tenders {
		if tender.Classify(t.Method) == tender.Loyalty {
			history.loyaltyTendered += t.Amount
		}
		key := tender.Key(t.Method)
		take := math.Min(refunded[key], t.Amount)
		refunded[key] -= take
		history.remaining = append(history.remaining, voidTender{Method: t.Method, Amount: money.Round(t.Amount-take, d)})
	}
	return history, nil
}
