package receiving

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// BillPurchaseOrder issues an order's draft receipt bills together as the
// supplier's one invoice (see BillPurchaseOrderRequest), in one transaction.
func (r *receiver) BillPurchaseOrder(ctx context.Context, req receivingtypes.BillPurchaseOrderRequest) (receivingtypes.BillPurchaseOrderResult, error) {
	var out receivingtypes.BillPurchaseOrderResult
	scope, err := scopeFrom(ctx)
	if err != nil {
		return out, err
	}
	req.PurchaseOrderID = strings.TrimSpace(req.PurchaseOrderID)
	req.SupplierInvoiceRef = strings.TrimSpace(req.SupplierInvoiceRef)
	switch {
	case req.PurchaseOrderID == "":
		return out, apperr.Validation("purchase_order_id is required")
	case req.SupplierInvoiceRef == "":
		return out, apperr.Validation("enter the supplier's invoice number")
	case !(req.Total > 0) || math.IsInf(req.Total, 0):
		return out, apperr.Validation("enter the supplier invoice's total")
	}
	for name, day := range map[string]string{"invoice_date": req.InvoiceDate, "due_at": req.DueDate} {
		if day = strings.TrimSpace(day); day != "" {
			if _, err := time.Parse(time.DateOnly, day); err != nil {
				return out, apperr.Validation(name + " must be a date (YYYY-MM-DD)")
			}
		}
	}
	if r.receipts == nil {
		return out, apperr.ServiceUnavailable("goods receipt persistence is unavailable")
	}
	err = r.receipts.InTx(ctx, func(txCtx context.Context) error {
		// The order is locked so no receipt or return changes its bills meanwhile.
		po, _, err := r.receipts.LockPurchaseOrder(txCtx, scope, req.PurchaseOrderID)
		if err != nil {
			return err
		}
		receiptIDs, err := r.receipts.OrderReceiptIDs(txCtx, scope, po.ID)
		if err != nil {
			return err
		}
		var drafts []receiptBillDoc
		var receiptOf []string
		var sum float64
		for _, id := range receiptIDs {
			bill, found, err := r.receipts.ReceiptBill(txCtx, scope, id)
			if err != nil {
				return err
			}
			if found && bill.Status == "draft" {
				drafts = append(drafts, bill)
				receiptOf = append(receiptOf, id)
				sum += bill.Total
			}
		}
		if len(drafts) == 0 {
			return apperr.Validation("purchase order " + po.OrderNumber + " has no draft receipt bills to issue")
		}
		decimals, err := r.currencyDecimals(txCtx, scope, po.Currency)
		if err != nil {
			return err
		}
		sum = money.Round(sum, decimals)
		if money.ToMinor(sum, decimals) != money.ToMinor(req.Total, decimals) {
			return apperr.Validation("the order's draft bills come to " + strconv.FormatFloat(sum, 'f', decimals, 64) + ", not the " +
				strconv.FormatFloat(req.Total, 'f', decimals, 64) + " on the supplier's invoice; correct a bill (or receive what is missing) first")
		}
		patch := map[string]any{"supplier_invoice_ref": req.SupplierInvoiceRef, "status": "sent"}
		if d := strings.TrimSpace(req.InvoiceDate); d != "" {
			patch["invoice_date"] = d
		}
		if d := strings.TrimSpace(req.DueDate); d != "" {
			patch["due_at"] = d
		}
		out = receivingtypes.BillPurchaseOrderResult{PurchaseOrderID: po.ID, Total: sum}
		// The supplier's invoice goes to approval as a whole: the chain
		// covering the bills' combined total routes every one of them, each
		// on a request of its own (a request is about one record).
		billCtx := txCtx
		chained := false
		if len(drafts) > 1 {
			var err error
			if chained, err = approvalchain.HasActive(txCtx, r.crud, approvalchain.RecordSupplierBill); err != nil {
				return err
			}
		}
		if chained {
			amount, err := r.billsApprovalAmount(txCtx, scope, drafts)
			if err != nil {
				return err
			}
			ids := make([]string, len(drafts))
			for i, bill := range drafts {
				ids[i] = bill.ID
			}
			billCtx = approvalchain.WithBatch(txCtx, approvalchain.Batch{
				RecordType: approvalchain.RecordSupplierBill, RecordIDs: ids, Amount: amount,
			})
		}
		for i, bill := range drafts {
			saved, err := r.receipts.UpdateBill(billCtx, bill.ID, patch)
			if err != nil {
				return err
			}
			out.Bills = append(out.Bills, receivingtypes.BillPurchaseOrderBill{
				ID: bill.ID, ReceiptID: receiptOf[i], Status: conv.AsString(saved["status"]), Total: bill.Total,
			})
		}
		return nil
	})
	if err != nil {
		return receivingtypes.BillPurchaseOrderResult{}, err
	}
	return out, nil
}

// billsApprovalAmount is the bills' combined total in the company's base
// currency, which approval chains' amounts are kept in: each bill at its own
// exchange rate when it has one, else at today's (as finance converts a bill
// issued alone). Without finance a bill counts at face value.
func (r *receiver) billsApprovalAmount(ctx context.Context, scope receiptScope, bills []receiptBillDoc) (float64, error) {
	base, err := plugincaps.CompanyCurrency(ctx, r.crud, scope.CompanyID)
	if err != nil {
		return 0, err
	}
	decimals := money.Decimals(base)
	today := companyday.Today(ctx, r.crud, scope.CompanyID, time.Now())
	todayRates := map[string]float64{}
	var total float64
	for _, bill := range bills {
		currency := strings.ToUpper(strings.TrimSpace(bill.Currency))
		rate := 1.0
		switch {
		case currency == "" || base == "" || strings.EqualFold(currency, base):
		case bill.ExchangeRate > 0 && !math.IsInf(bill.ExchangeRate, 0):
			rate = bill.ExchangeRate
		default:
			if _, ok := todayRates[currency]; !ok {
				fx, err := r.finance.BaseCurrencyRate(ctx, plugincaps.BaseCurrencyRateRequest{
					TenantID: scope.TenantID, CompanyID: scope.CompanyID, Currency: currency, Date: today,
					Label: "The supplier invoice",
				})
				if err != nil && !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
					return 0, err
				}
				todayRates[currency] = 1
				if err == nil && fx.Foreign && fx.Rate > 0 {
					todayRates[currency] = fx.Rate
				}
			}
			rate = todayRates[currency]
		}
		total += money.Round(bill.Total*rate, decimals)
	}
	return money.Round(total, decimals), nil
}
