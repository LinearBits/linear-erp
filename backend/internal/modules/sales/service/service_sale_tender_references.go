package service

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// tenderMethodCheck is a cheque, under the name finance records its payments by.
const tenderMethodCheck = "check"

// maxTenderReferenceLen bounds a wallet, bank or cheque reference: it prints
// on the receipt.
const maxTenderReferenceLen = 64

// referencedTenders are the tenders a sale keeps a reference for besides
// cards: the wallet's or bank's transaction number, or the cheque number.
var referencedTenders = map[string]bool{
	"mobile_payment": true, "bank_transfer": true, tenderMethodCheck: true,
}

func cleanTenderReferences(refs []types.SaleTenderReference) ([]types.SaleTenderReference, error) {
	out := make([]types.SaleTenderReference, 0, len(refs))
	for _, ref := range refs {
		ref.Method = strings.TrimSpace(ref.Method)
		ref.Reference = strings.TrimSpace(ref.Reference)
		if !referencedTenders[ref.Method] {
			return nil, apperr.Validation(fmt.Sprintf("a tender reference needs the method mobile_payment, bank_transfer or check, not %q", ref.Method))
		}
		if ref.Reference == "" {
			return nil, apperr.Validation("a tender reference cannot be empty")
		}
		if utf8.RuneCountInString(ref.Reference) > maxTenderReferenceLen {
			return nil, apperr.Validation(fmt.Sprintf("a tender reference has at most %d characters", maxTenderReferenceLen))
		}
		out = append(out, ref)
	}
	return out, nil
}

// checkTenderReferences refuses a cheque without its number, and a reference
// for a tender the sale was not paid with. Wallet and bank payments may still
// come without one: API callers have always sent them that way.
func checkTenderReferences(p saleParams) error {
	details, err := parseSaleTenderEffectDetails(p.PaymentDetails)
	if err != nil {
		return apperr.BadRequest("invalid payment details")
	}
	paidWith := map[string]bool{}
	for _, t := range p.Tenders {
		paidWith[t.Method] = true
	}
	given := map[string]bool{}
	for _, ref := range details.TenderReferences {
		if !paidWith[ref.Method] {
			return apperr.Validation(fmt.Sprintf("the sale has a %s reference but no %s payment", ref.Method, ref.Method))
		}
		given[ref.Method] = true
	}
	if paidWith[tenderMethodCheck] && !given[tenderMethodCheck] {
		return apperr.Validation("a cheque payment needs the cheque number (payment_details.tender_references)")
	}
	return nil
}

// saleTenderReferences are the references kept on a sale, by tender method.
func saleTenderReferences(saleRow map[string]any) map[string]string {
	out := map[string]string{}
	for _, raw := range conv.ExtractItems(extractPaymentDetails(saleRow)["tender_references"]) {
		ref, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		method := strings.TrimSpace(crud.Stringify(ref["method"]))
		number := strings.TrimSpace(crud.Stringify(ref["reference"]))
		if method == "" || number == "" {
			continue
		}
		if out[method] != "" {
			number = out[method] + ", " + number
		}
		out[method] = number
	}
	return out
}
