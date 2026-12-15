package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// invoicePayload is a document's raw_payload object, however it was read.
func invoicePayload(doc map[string]any) map[string]any {
	payload, _ := conv.JSONObject(doc["raw_payload"])
	return payload
}

// returnedGoodsValue is what the receipt had accrued for the goods a
// supplier credit note credits, when the note was raised by sending them
// back (receiving's returnToSupplier): the value the return recorded on the
// receipt, which debited goods received not invoiced. ok is false for any
// other credit note.
func (s *DefaultService) returnedGoodsValue(ctx context.Context, tenantID, companyID string, raw map[string]any) (float64, bool, error) {
	grID := crud.Stringify(raw["goods_receipt_id"])
	returnID := crud.Stringify(invoicePayload(raw)["supplier_return_id"])
	if grID == "" || returnID == "" {
		return 0, false, nil
	}
	gr, err := s.fetchJournalSourceEntity(ctx, "GoodsReceipt", tenantID, companyID, grID)
	if err != nil {
		return 0, false, err
	}
	var stored []map[string]any
	if b, err := json.Marshal(invoicePayload(gr)["supplier_returns"]); err == nil {
		_ = json.Unmarshal(b, &stored)
	}
	for _, ret := range stored {
		if conv.AsString(ret["id"]) != returnID {
			continue
		}
		// The return names the one credit note it raised; another note
		// quoting it would clear the same accrual twice.
		if conv.AsString(ret["credit_note_id"]) != crud.Stringify(raw["id"]) {
			return 0, false, apperr.Validation(fmt.Sprintf("supplier return %s was credited by another note", returnID))
		}
		return conv.ToFloat64(ret["value"]), true, nil
	}
	return 0, false, apperr.Validation(fmt.Sprintf("goods receipt %s has no supplier return %s", grID, returnID))
}

// returnedGoodsCreditLines posts a supplier credit note for goods sent back:
// Dr accounts payable / Cr input tax and Cr goods received not invoiced with
// what the receipt accrued for the goods (their return debited it); the
// difference from the credited price is a purchase price variance.
func (s *DefaultService) returnedGoodsCreditLines(ctx context.Context, tenantID, companyID string, invoice *types.Invoice, total, taxAmount, returned float64, apAccount, inputTaxAccount string) ([]types.TransactionLedger, error) {
	decimals, err := s.ledgerDecimals(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	number := invoice.InvoiceNumber
	grni, err := s.postingAccount(ctx, tenantID, companyID, plugincaps.GoodsReceivedNotInvoicedAccount)
	if err != nil {
		return nil, err
	}
	entry := func(account, accountType string, debit, credit float64, notes string) types.TransactionLedger {
		kind, amount := "debit", debit
		if credit > 0 {
			kind, amount = "credit", credit
		}
		return types.TransactionLedger{
			BaseModel: types.BaseModel{TenantID: tenantID, CompanyID: companyID},
			AccountID: account, AccountType: accountType, TransactionType: kind,
			Debit: debit, Credit: credit, Amount: amount, SupplierID: invoice.SupplierID, Notes: notes,
		}
	}
	returned = money.Round(returned, decimals)
	out := []types.TransactionLedger{
		entry(apAccount, "accounts_payable", total, 0, "Payable reduced by supplier credit note "+number),
	}
	if returned > 0 {
		out = append(out, entry(grni, plugincaps.GoodsReceivedNotInvoicedAccount, 0, returned, "Returned goods credited by supplier credit note "+number))
	}
	if taxAmount > 0 {
		out = append(out, entry(inputTaxAccount, "input_tax", 0, taxAmount, "Input tax reversed by supplier credit note "+number))
	}
	if variance := money.Round(total-taxAmount-returned, decimals); variance != 0 {
		ppv, err := s.postingAccount(ctx, tenantID, companyID, plugincaps.PurchasePriceVarianceAccount)
		if err != nil {
			return nil, err
		}
		notes := "Purchase price variance for supplier credit note " + number
		if variance > 0 {
			out = append(out, entry(ppv, plugincaps.PurchasePriceVarianceAccount, 0, variance, notes))
		} else {
			out = append(out, entry(ppv, plugincaps.PurchasePriceVarianceAccount, -variance, 0, notes))
		}
	}
	return out, nil
}
