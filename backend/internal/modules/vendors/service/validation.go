package service

import (
	"context"
	"net/mail"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var taxIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9\-./ ]{2,30}$`)

var nameRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
}

// NormalizeVendorCreate validates vendor records.
func NormalizeVendorCreate(_ context.Context, data map[string]any) error {
	return normalizeVendor(data, false)
}

// NormalizeVendorUpdate validates partial vendor updates.
func NormalizeVendorUpdate(_ context.Context, data map[string]any) error {
	return normalizeVendor(data, true)
}

func normalizeVendor(data map[string]any, isUpdate bool) error {
	if err := entityplugin.RequireTrimmedStrings(data, nameRequiredStrings, isUpdate); err != nil {
		return err
	}
	for _, field := range []string{
		"vendor_code", "contact_name", "phone", "tax_id", "registration_number", "address", "city", "country",
	} {
		entityplugin.NormalizeNullableString(data, field)
	}
	if taxID := conv.AsString(data["tax_id"]); taxID != "" && !taxIDPattern.MatchString(taxID) {
		return apperr.Validation("invalid tax_id format").WithDetails(map[string]any{"field": "tax_id"})
	}
	if err := normalizeTaxTreatment(data, isUpdate); err != nil {
		return err
	}
	if err := normalizeBankDetails(data); err != nil {
		return err
	}
	if email := strings.ToLower(strings.TrimSpace(conv.AsString(data["email"]))); email != "" {
		if _, err := mail.ParseAddress(email); err != nil || strings.Contains(email, " ") {
			return apperr.Validation("invalid vendor email")
		}
		data["email"] = email
	}
	if err := entityplugin.NormalizeCurrency(data, !isUpdate); err != nil {
		return err
	}
	if terms := strings.TrimSpace(conv.AsString(data["payment_terms"])); terms != "" {
		data["payment_terms"] = terms
	}
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: vendorStatuses, Default: "active", Message: "invalid vendor status"}, isUpdate); err != nil {
		return err
	}
	if !isUpdate && !strings.EqualFold(conv.AsString(data["status"]), "active") {
		return apperr.Validation("a vendor must be created as active")
	}
	return nil
}

// normalizeTaxTreatment keeps how the supplier charges tax to the known
// treatments; a new supplier without one is standard.
func normalizeTaxTreatment(data map[string]any, isUpdate bool) error {
	raw, sent := data["tax_treatment"]
	treatment := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	if treatment == "" {
		if sent || !isUpdate {
			data["tax_treatment"] = plugincaps.VendorTaxStandard
		}
		return nil
	}
	switch treatment {
	case plugincaps.VendorTaxStandard, plugincaps.VendorTaxExempt, plugincaps.VendorTaxNotRegistered:
		data["tax_treatment"] = treatment
		return nil
	}
	return apperr.Validation("tax_treatment must be standard, exempt or not_registered").WithDetails(map[string]any{"field": "tax_treatment"})
}

// NormalizeVendorContractCreate validates vendor contract records.
func NormalizeVendorContractCreate(_ context.Context, data map[string]any) error {
	return normalizeVendorContract(data, false)
}

// NormalizeVendorContractUpdate validates partial vendor contract updates.
func NormalizeVendorContractUpdate(_ context.Context, data map[string]any) error {
	return normalizeVendorContract(data, true)
}

func normalizeVendorContract(data map[string]any, isUpdate bool) error {
	// The contracts form captures contract_number but no name; name the
	// contract after its number so the record gets a display label. A partial
	// update without a name key keeps the stored name.
	_, hasName := data["name"]
	if name := strings.TrimSpace(conv.AsString(data["name"])); name == "" && (hasName || !isUpdate) {
		if number := strings.TrimSpace(conv.AsString(data["contract_number"])); number != "" {
			data["name"] = number
		}
	}
	if err := entityplugin.RequireTrimmedStrings(data, nameRequiredStrings, isUpdate); err != nil {
		return err
	}
	entityplugin.NormalizeNullableString(data, "contract_number")
	entityplugin.NormalizeNullableString(data, "vendor_id")
	if err := entityplugin.NormalizeDatePeriod(data, "start_date", "end_date"); err != nil {
		return err
	}
	if err := entityplugin.NormalizeNonNegativeFloat(data, "minimum_order_amount"); err != nil {
		return err
	}
	entityplugin.NormalizeNullableString(data, "currency")
	if data["currency"] != nil {
		if err := entityplugin.NormalizeCurrency(data, false); err != nil {
			return err
		}
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: vendorContractStatuses, Default: "draft", Message: "invalid vendor contract status"}, isUpdate)
}

// NormalizeContractCreate validates a new vendor contract, whose vendor must
// be a vendor of the caller's company.
func (s *Service) NormalizeContractCreate(ctx context.Context, data map[string]any) error {
	if err := NormalizeVendorContractCreate(ctx, data); err != nil {
		return err
	}
	return s.requireContractVendor(ctx, data, true)
}

// NormalizeContractUpdate validates a vendor contract patch; a changed vendor
// must be a vendor of the caller's company.
func (s *Service) NormalizeContractUpdate(ctx context.Context, data map[string]any) error {
	if err := NormalizeVendorContractUpdate(ctx, data); err != nil {
		return err
	}
	_, present := data["vendor_id"]
	return s.requireContractVendor(ctx, data, present)
}

func (s *Service) requireContractVendor(ctx context.Context, data map[string]any, required bool) error {
	vendorID := strings.TrimSpace(conv.AsString(data["vendor_id"]))
	if vendorID == "" {
		if required {
			return apperr.Validation("choose the vendor of the contract")
		}
		return nil
	}
	if _, err := s.GetVendor(ctx, vendorID); err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation("vendor " + vendorID + " was not found")
		}
		return err
	}
	return nil
}

// The vendor contracts page offers these four. Archive and void are flags.
// A blank create becomes draft.
var vendorContractStatuses = []string{"draft", "active", "expired", "terminated"}

// Archiving is the archived flag (archiveOnly), never a status.
var vendorStatuses = []string{"active", "inactive", "draft", "pending", "suspended"}

// vendorUniqueFields are the vendor fields no two live vendors of a company
// may share (trimmed, case-insensitive): two "Cairo Beverages" rows split one
// supplier's orders, bills and payables.
var vendorUniqueFields = []struct{ field, message string }{
	{field: "name", message: "a supplier with this name already exists"},
	{field: "vendor_code", message: "a supplier with this code already exists"},
}

// DefaultVendorPaymentTerms are the terms a new supplier gets when none are
// given: 30 days, the PO form's and the sales module's default too.
const DefaultVendorPaymentTerms = "net_30"

// NormalizeCreate validates a new vendor and refuses a duplicate name or code.
// A supplier created without a currency trades in the company's base
// currency, and without terms on net 30.
func (s *Service) NormalizeCreate(ctx context.Context, data map[string]any) error {
	if err := s.guardBankWrite(ctx, data, false); err != nil {
		return err
	}
	if err := s.applyVendorCreateDefaults(ctx, data); err != nil {
		return err
	}
	if err := NormalizeVendorCreate(ctx, data); err != nil {
		return err
	}
	return s.rejectDuplicateVendor(ctx, conv.AsString(data["id"]), data)
}

// NormalizeUpdate validates a vendor patch and refuses a name or code another
// vendor of the company already uses.
func (s *Service) NormalizeUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := s.guardBankWrite(ctx, data, true); err != nil {
		return err
	}
	if err := NormalizeVendorUpdate(ctx, data); err != nil {
		return err
	}
	return s.rejectDuplicateVendor(ctx, id, data)
}

func (s *Service) applyVendorCreateDefaults(ctx context.Context, data map[string]any) error {
	if strings.TrimSpace(conv.AsString(data["payment_terms"])) == "" {
		data["payment_terms"] = DefaultVendorPaymentTerms
	}
	if strings.TrimSpace(conv.AsString(data["currency"])) != "" || s == nil || s.deps.CRUD == nil {
		return nil
	}
	companyID := strings.TrimSpace(conv.AsString(data["company_id"]))
	if companyID == "" {
		companyID = tenant.FromContext(ctx).CompanyID
	}
	if companyID == "" {
		return nil
	}
	currency, err := plugincaps.CompanyCurrency(ctx, s.deps.CRUD, companyID)
	if err != nil && !apperr.IsClientStatus(err) {
		return err
	}
	if strings.TrimSpace(currency) != "" {
		data["currency"] = currency
	}
	return nil
}

func (s *Service) rejectDuplicateVendor(ctx context.Context, id string, data map[string]any) error {
	if s == nil || s.deps.CRUD == nil {
		return nil
	}
	id = strings.TrimSpace(id)
	companyID := strings.TrimSpace(conv.AsString(data["company_id"]))
	if companyID == "" && id != "" {
		if existing, err := s.deps.CRUD.Get(ctx, "Vendor", id); err == nil && existing != nil {
			companyID = strings.TrimSpace(conv.AsString(existing["company_id"]))
		}
	}
	if companyID == "" {
		companyID = tenant.FromContext(ctx).CompanyID
	}
	for _, f := range vendorUniqueFields {
		value := strings.TrimSpace(conv.AsString(data[f.field]))
		if value == "" {
			continue
		}
		includeArchived := f.field == "vendor_code"
		filters := map[string]any{f.field: map[string]any{"$ieq": value}}
		if includeArchived {
			filters["include_archived"] = true
		}
		if companyID != "" {
			filters["company_id"] = companyID
		}
		rows, _, err := s.deps.CRUD.List(ctx, "Vendor", filters, 50, 0)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if id != "" && conv.AsString(row["id"]) == id {
				continue
			}
			if !includeArchived && conv.ToBool(row["archived"]) {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(conv.AsString(row[f.field])), value) {
				return apperr.Conflict(f.message).WithDetails(map[string]any{"field": f.field})
			}
		}
	}
	return nil
}
