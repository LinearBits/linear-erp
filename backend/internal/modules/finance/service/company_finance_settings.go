package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/financesettings"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// companyFinanceSettings is the company's row (base currency and the settings
// jsonb that Settings → Finance saves). A company that is gone has no settings
// and its readers use their defaults; one that cannot be read is an error.
func (s *DefaultService) companyFinanceSettings(ctx context.Context, companyID string) (base string, settings map[string]any, err error) {
	settings = map[string]any{}
	if s.Repo() == nil || strings.TrimSpace(companyID) == "" {
		return "", settings, nil
	}
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil && !apperr.IsClientStatus(err) {
		return "", settings, err
	}
	if err != nil || company == nil {
		//nolint:nilerr // intentional fallback/not-found return
		return "", settings, nil
	}
	return crud.Stringify(company["currency"]), financesettings.Settings(company["settings"]), nil
}

// checkDocumentCurrency refuses an invoice in a currency the company does not
// allow on documents (Settings → Finance → Currencies). No currency means the
// base currency. A credit note follows its invoice and is not checked.
func (s *DefaultService) checkDocumentCurrency(ctx context.Context, doc map[string]any) error {
	code := normalizeCurrencyCode(conv.AsString(doc["currency"]))
	if code == "" || invoicekind.Classify(conv.AsString(doc["invoice_type"])).IsCredit() {
		return nil
	}
	companyID := conv.AsString(doc["company_id"])
	if companyID == "" {
		companyID = tenant.FromContext(ctx).CompanyID
	}
	base, settings, err := s.companyFinanceSettings(ctx, companyID)
	if err != nil {
		return err
	}
	if base == "" || financesettings.CurrencyAllowed(settings, base, code) {
		return nil
	}
	return apperr.Validation(fmt.Sprintf(
		"%s is not one of the company's document currencies; allow it under Settings, Finance, Currencies", code))
}

// fillBillPaymentTerms gives a supplier bill being issued without a due date
// or terms its supplier's payment terms, else the company's default bill
// terms (Settings → Finance → Bills).
func (s *DefaultService) fillBillPaymentTerms(ctx context.Context, doc map[string]any) error {
	if !isSupplierBill(doc) || dateValueProvided(doc["due_at"]) ||
		strings.TrimSpace(conv.AsString(doc["payment_terms"])) != "" {
		return nil
	}
	if supplierID := strings.TrimSpace(conv.AsString(doc["supplier_id"])); supplierID != "" && s.Repo() != nil {
		supplier, err := s.Repo().Get(ctx, "Vendor", supplierID)
		if err != nil && !apperr.IsClientStatus(err) {
			return err
		}
		if err == nil && supplier != nil {
			if terms := strings.TrimSpace(conv.AsString(supplier["payment_terms"])); terms != "" {
				if _, err := paymentTermDays(terms); err == nil {
					doc["payment_terms"] = terms
					return nil
				}
			}
		}
	}
	companyID := conv.AsString(doc["company_id"])
	if companyID == "" {
		companyID = tenant.FromContext(ctx).CompanyID
	}
	_, settings, err := s.companyFinanceSettings(ctx, companyID)
	if err != nil {
		return err
	}
	doc["payment_terms"] = financesettings.BillTerms(settings)
	return nil
}
