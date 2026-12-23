package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Tender keys used by session summaries and end-of-day snapshots.
const (
	tenderCash        = tender.KeyCash
	tenderCard        = tender.KeyCard
	tenderMobile      = tender.KeyMobile
	tenderUnallocated = tender.KeyUnallocated
)

// otherTakings is what a session took in tenders that are not cash, card,
// mobile or unallocated (gift cards, store credit, account, loyalty, bank):
// the "Other takings" of the session and of the day's end-of-day report.
func otherTakings(tenders map[string]float64) float64 {
	var total float64
	for key, amount := range tenders {
		switch key {
		case tenderCash, tenderCard, tenderMobile, tenderUnallocated:
		default:
			total += amount
		}
	}
	return total
}

// roundedTenders is the shift's takings per tender key, as its report prints them.
func roundedTenders(tenders map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(tenders))
	for key, amount := range tenders {
		out[key] = roundSnapshotMoney(amount)
	}
	return out
}

// normalizeTenderKey buckets a payment method into a stable tender key with
// the classifier POS, checkout, voids and returns share: "credit" is the
// customer's account (account_credit), gift cards, loyalty and store credit
// keep their own keys, and mobile wallets are card-like but reported apart.
func normalizeTenderKey(method string) string {
	return tender.Key(method)
}

// rowLister is the read slice of CRUDPort / EntityRepository the tender
// helpers need, so the reconciliation job can share them.
type rowLister interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// salePaymentChunk bounds the $in list when loading a session's payment rows.
const salePaymentChunk = 200

// salePaymentsBySale loads the sale_payment rows of the given sales, keyed by
// sale id. These rows are the authoritative per-tender record of a sale (net of
// change, including tips); void reversals and outflows are not sale takings.
func salePaymentsBySale(ctx context.Context, crudPort rowLister, sales []map[string]any) (map[string][]map[string]any, error) {
	out := map[string][]map[string]any{}
	if crudPort == nil || len(sales) == 0 {
		return out, nil
	}
	ids := make([]any, 0, len(sales))
	for _, sale := range sales {
		if id := crud.Stringify(sale["id"]); id != "" {
			ids = append(ids, id)
		}
	}
	for start := 0; start < len(ids); start += salePaymentChunk {
		end := min(start+salePaymentChunk, len(ids))
		filters := pagination.SkipTotal(map[string]any{
			"reference_type": "sale",
			"reference_id":   map[string]any{"$in": ids[start:end]},
		})
		rows, err := scanSessionRowsCapped(maxSalesPerSession*4, "Payment", func(limit, offset int32) ([]map[string]any, error) {
			page, _, err := crudPort.List(ctx, "Payment", filters, limit, offset)
			return page, err
		})
		if err != nil {
			return out, err
		}
		for _, row := range rows {
			if crud.Stringify(row["payment_type"]) != "sale_payment" || row["deleted_at"] != nil {
				continue
			}
			saleID := crud.Stringify(row["reference_id"])
			out[saleID] = append(out[saleID], row)
		}
	}
	return out, nil
}

func paymentIsSaleTaking(p map[string]any) bool {
	return crud.Stringify(p["payment_type"]) == "sale_payment" &&
		crud.Stringify(p["status"]) == "completed" &&
		crud.Stringify(p["direction"]) == paymentflow.In
}

// saleTenderAmounts splits one sale into per-tender amounts from its payment
// rows, the authoritative per-tender record of a sale.
func saleTenderAmounts(payments []map[string]any) (map[string]float64, error) {
	out := map[string]float64{}
	for _, p := range payments {
		if !paymentIsSaleTaking(p) {
			continue
		}
		amount, ok := conv.AsFloat64(p["amount"])
		if !ok || amount < 0 {
			return nil, fmt.Errorf("sale payment %s has an invalid amount", crud.Stringify(p["id"]))
		}
		out[normalizeTenderKey(crud.Stringify(p["payment_method"]))] += amount
	}
	return out, nil
}

// ledgerSales keeps the sales that count toward a session's takings
// (voided/cancelled/pending sales and refunds excluded).
func ledgerSales(sales []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(sales))
	for _, sale := range sales {
		if saleCountsForSessionLedger(sale) && !saleIsRefund(sale) {
			out = append(out, sale)
		}
	}
	return out
}

func sessionReturnCompleted(ret map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(crud.Stringify(ret["status"])), plugincaps.ReturnStatusCompleted)
}

func completedSessionReturns(returns []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(returns))
	for _, ret := range returns {
		if sessionReturnCompleted(ret) {
			out = append(out, ret)
		}
	}
	return out
}

// sessionReturnRefunds sums the refunds of the returns a session paid out,
// in total and per tender (from each return's refund allocation, as the
// session paid it: see refundsPaidOnSession).
func sessionReturnRefunds(sessionID string, returns []map[string]any) (float64, map[string]float64, error) {
	var total float64
	byTender := map[string]float64{}
	for _, ret := range returns {
		if !sessionReturnCompleted(ret) {
			continue
		}
		amount, ok := conv.AsFloat64(ret["total"])
		if !ok || amount < 0 {
			return 0, nil, fmt.Errorf("return %s has an invalid refund total", crud.Stringify(ret["id"]))
		}
		allocation, err := returnRefundAllocation(ret["raw_payload"])
		if err != nil {
			return 0, nil, err
		}
		refunds := refundsPaidOnSession(allocation, sessionID)
		var allocated float64
		for _, r := range refunds {
			if strings.TrimSpace(r.Method) == "" || r.Amount <= 0 {
				return 0, nil, fmt.Errorf("return %s has an invalid refund allocation", crud.Stringify(ret["id"]))
			}
			allocated += r.Amount
			byTender[normalizeTenderKey(r.Method)] += r.Amount
		}
		unallocated := roundSnapshotMoney(amount - allocated)
		if unallocated < 0 {
			return 0, nil, fmt.Errorf("return %s refund allocations exceed its total", crud.Stringify(ret["id"]))
		}
		if unallocated > 0 {
			byTender["unknown"] += unallocated
		}
		total += amount
	}
	for k, v := range byTender {
		byTender[k] = roundSnapshotMoney(v)
	}
	return total, byTender, nil
}

type returnRefund struct {
	Method string  `json:"method"`
	Amount float64 `json:"amount"`
}

// returnAllocation is a return's refund: the tenders it was paid back through
// and the exchange credit it held that was paid out later (exchange_refunds),
// each by the session that paid it.
type returnAllocation struct {
	Refunds         []returnRefund `json:"refunds"`
	ExchangeRefunds []struct {
		SessionID string         `json:"session_id"`
		Refunds   []returnRefund `json:"refunds"`
	} `json:"exchange_refunds"`
}

// exchangeCreditTender is the tender a return holds exchange credit under.
const exchangeCreditTender = "exchange_credit"

// refundsPaidOnSession is a return's refund as the session it was rung on
// paid it out. Exchange credit the return held and another session paid out
// later (cash from that session's drawer, or store credit) moved to that
// tender on the return; on this session it is still exchange credit. A payout
// with no session recorded stays where the return shows it.
func refundsPaidOnSession(allocation returnAllocation, sessionID string) []returnRefund {
	refunds := append([]returnRefund(nil), allocation.Refunds...)
	if sessionID == "" {
		return refunds
	}
	var held float64
	for _, payout := range allocation.ExchangeRefunds {
		if payout.SessionID == "" || payout.SessionID == sessionID {
			continue
		}
		for _, paid := range payout.Refunds {
			left := paid.Amount
			for i := range refunds {
				if left <= 0 {
					break
				}
				if normalizeTenderKey(refunds[i].Method) != normalizeTenderKey(paid.Method) || refunds[i].Amount <= 0 {
					continue
				}
				take := math.Min(left, refunds[i].Amount)
				refunds[i].Amount = roundSnapshotMoney(refunds[i].Amount - take)
				left = roundSnapshotMoney(left - take)
				held += take
			}
		}
	}
	if held <= 0 {
		return refunds
	}
	out := refunds[:0]
	merged := false
	for _, r := range refunds {
		if normalizeTenderKey(r.Method) == exchangeCreditTender {
			r.Amount = roundSnapshotMoney(r.Amount + held)
			merged = true
		}
		if r.Amount > 0 {
			out = append(out, r)
		}
	}
	if !merged {
		out = append(out, returnRefund{Method: exchangeCreditTender, Amount: roundSnapshotMoney(held)})
	}
	return out
}

// returnRefundAllocation reads the tenders a return refunded through from its
// raw_payload (a JSON object, as stored or as decoded).
func returnRefundAllocation(raw any) (returnAllocation, error) {
	var data []byte
	switch v := raw.(type) {
	case nil:
		return returnAllocation{}, nil
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		var err error
		if data, err = json.Marshal(v); err != nil {
			return returnAllocation{}, fmt.Errorf("return refund allocation: %w", err)
		}
	}
	var payload returnAllocation
	if err := json.Unmarshal(data, &payload); err != nil {
		return returnAllocation{}, fmt.Errorf("return refund allocation: %w", err)
	}
	return payload, nil
}

// sessionTenderTotals sums per-tender takings over a session's ledger sales.
func sessionTenderTotals(ctx context.Context, crudPort rowLister, sales []map[string]any) (map[string]float64, error) {
	ledger := ledgerSales(sales)
	payments, err := salePaymentsBySale(ctx, crudPort, ledger)
	if err != nil {
		return nil, fmt.Errorf("load sale payments: %w", err)
	}
	totals := map[string]float64{}
	for _, sale := range ledger {
		saleID := crud.Stringify(sale["id"])
		amounts, err := saleTenderAmounts(payments[saleID])
		if err != nil {
			return nil, fmt.Errorf("sale %s tender totals: %w", saleID, err)
		}
		if len(payments[saleID]) == 0 {
			method := strings.TrimSpace(crud.Stringify(sale["payment_method"]))
			if method != "" {
				amount, ok := conv.AsFloat64(sale["total"])
				if !ok || amount < 0 {
					return nil, fmt.Errorf("sale %s has an invalid legacy tender total", saleID)
				}
				amounts[normalizeTenderKey(method)] += amount
			}
		}
		for k, v := range amounts {
			totals[k] += v
		}
	}
	return totals, nil
}

// sessionOtherPayments is what the session took besides sales, net and without
// cash, per tender key; nothing when the company keeps no books here.
func (s *DefaultService) sessionOtherPayments(ctx context.Context, session map[string]any, sessionID string) (map[string]float64, error) {
	out := map[string]float64{}
	finance, err := pluginkit.ResolveCapability(ctx, s.deps.Registry, pluginkit.FinanceDocumentsCapability)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	paid, err := finance.SessionPayments(ctx, crud.Stringify(session["tenant_id"]), crud.Stringify(session["company_id"]), sessionID, conv.ToTime(session["opened_at"]))
	if err != nil {
		return nil, err
	}
	for method, amount := range paid {
		if key := normalizeTenderKey(method); key != tenderCash {
			out[key] += amount.InexactFloat64()
		}
	}
	return out, nil
}
