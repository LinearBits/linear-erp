package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"

	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) LookupBarcode(
	ctx context.Context,
	req types.LookupBarcodeRequest,
) (*types.LookupBarcodeResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.LookupBarcode")
	defer span.End()

	code := strings.TrimSpace(req.Barcode)
	if code == "" {
		return &types.LookupBarcodeResponse{Matches: nil}, nil
	}

	resolved, err := tenant.ResolveScope(ctx, "", req.CompanyID)
	if err != nil {
		return nil, err
	}
	companyID := resolved.CompanyID

	var matches []types.BarcodeLookupMatch

	// Products and variants: one indexed query (barcode registry, SKUs,
	// scale numbers).
	hit, err := s.scanCodes.LookupScanCode(ctx, resolved.TenantID, companyID, code)
	if err != nil {
		return nil, err
	}
	if hit.Variant != nil {
		matches = append(matches, withPack(variantToBarcodeMatch(hit.Variant), scannedPack(nil, hit.Variant, code)))
	}
	if hit.Product != nil {
		matches = append(matches, withPack(productToBarcodeMatch(hit.Product), scannedPack(hit.Product, nil, code)))
	}

	for _, spec := range barcodeEntitySpecs {
		if req.FirstMatch && len(matches) > 0 {
			break
		}
		// The function is gated by product:view; a serial number, customer, gift
		// card, coupon or employee is named only to a caller who may see that record.
		if !s.mayView(ctx, spec.entity) {
			continue
		}
		for _, field := range spec.fields {
			row, err := s.lookupEntityByCode(ctx, spec.entity, companyID, code, field)
			if err != nil {
				return nil, err
			}
			if row != nil {
				match := entityToBarcodeMatch(spec.entityType, row, field)
				if spec.entityType == "serial" {
					// The till sells this very unit, when its status allows.
					match.Label, match.Sublabel = crud.Stringify(row["serial"]), crud.Stringify(row["status"])
					match.ProductID, match.VariantID = crud.Stringify(row["product_id"]), crud.Stringify(row["product_variant_id"])
				}
				matches = append(matches, match)
				break
			}
		}
	}

	resp := &types.LookupBarcodeResponse{Matches: matches}
	if len(matches) == 1 && matches[0].EntityType == "variant" {
		resp.Variant = map[string]any{
			"id":         matches[0].EntityID,
			"name":       matches[0].Label,
			"sku":        matches[0].Sublabel,
			"product_id": matches[0].ProductID,
		}
	}
	if len(matches) == 1 && matches[0].EntityType == "product" {
		resp.Product = map[string]any{
			"id":   matches[0].EntityID,
			"name": matches[0].Label,
			"sku":  matches[0].Sublabel,
		}
	}
	return resp, nil
}

// mayView reports whether the caller may view entity (a silent probe: a
// denial here narrows the lookup, it does not refuse the request).
func (s *DefaultService) mayView(ctx context.Context, entity string) bool {
	if s.authz == nil {
		return false
	}
	return plugincaps.CheckEntityPermission(plugincaps.WithSilentPermissionCheck(ctx), s.authz, entity, plugincaps.ActionView) == nil
}

type barcodeEntitySpec struct {
	entity     string
	entityType string
	fields     []string // looked up in order; the first match wins
}

var barcodeEntitySpecs = []barcodeEntitySpec{
	{entity: "SerialNumber", entityType: "serial", fields: []string{"serial"}},
	{entity: "Customer", entityType: "customer", fields: []string{"barcode", "customer_number"}},
	{entity: "GiftCard", entityType: "giftcard", fields: []string{"card_number"}},
	{entity: "Coupon", entityType: "coupon", fields: []string{"code"}},
	{entity: "Employee", entityType: "employee", fields: []string{"barcode", "employee_number"}},
	{entity: "Sale", entityType: "sale", fields: []string{"sale_number", "invoice_number"}},
	{entity: "Invoice", entityType: "invoice", fields: []string{"invoice_number"}},
}

func (s *DefaultService) lookupEntityByCode(
	ctx context.Context,
	entity, companyID, code, field string,
) (map[string]any, error) {
	target := strings.TrimSpace(code)
	if target == "" {
		return nil, nil
	}
	if entity == "Coupon" {
		// Coupon codes are stored upper-case; a code is printed or typed in any case.
		target = strings.ToUpper(target)
	}
	// The matched column is asked for by name: a Customer or Employee list
	// carries no barcode otherwise, and the check below could never match one.
	fields := []string{"id", field, "full_name", "name", "code"}
	switch entity {
	case "SerialNumber":
		fields = []string{"id", field, "status", "product_id", "product_variant_id"}
	case "Sale":
		fields = []string{"id", field, "sale_number", "invoice_number", "customer_name", "status"}
	case "Invoice":
		fields = []string{"id", field, "invoice_number", "customer_name", "status"}
	}
	filters := map[string]any{field: target, "__fields": fields}
	if strings.TrimSpace(companyID) != "" {
		filters["company_id"] = companyID
	}
	items, _, err := s.repo.List(ctx, entity, pagination.SkipTotal(filters), 5, 0)
	if err != nil {
		return nil, err
	}
	for _, row := range items {
		if strings.TrimSpace(crud.Stringify(row[field])) == target {
			return row, nil
		}
	}
	return nil, nil
}

func variantToBarcodeMatch(row map[string]any) types.BarcodeLookupMatch {
	return types.BarcodeLookupMatch{
		EntityType:  "variant",
		EntityID:    crud.Stringify(row["id"]),
		Label:       stringutil.FirstNonEmpty(crud.Stringify(row["name"]), crud.Stringify(row["id"])),
		Sublabel:    stringutil.FirstNonEmpty(crud.Stringify(row["sku"]), crud.Stringify(row["barcode"])),
		SourceField: "barcode",
		ProductID:   crud.Stringify(row["product_id"]),
	}
}

func productToBarcodeMatch(row map[string]any) types.BarcodeLookupMatch {
	return types.BarcodeLookupMatch{
		EntityType:  "product",
		EntityID:    crud.Stringify(row["id"]),
		Label:       stringutil.FirstNonEmpty(crud.Stringify(row["name"]), crud.Stringify(row["id"])),
		Sublabel:    stringutil.FirstNonEmpty(crud.Stringify(row["sku"]), crud.Stringify(row["barcode"])),
		SourceField: "barcode",
	}
}

func withPack(match types.BarcodeLookupMatch, pack *catalogrow.Pack) types.BarcodeLookupMatch {
	if pack != nil {
		match.PackName, match.PackUnits = pack.Name, pack.Units
	}
	return match
}

func entityToBarcodeMatch(entityType string, row map[string]any, field string) types.BarcodeLookupMatch {
	return types.BarcodeLookupMatch{
		EntityType: entityType,
		EntityID:   crud.Stringify(row["id"]),
		Label: stringutil.FirstNonEmpty(
			crud.Stringify(row["full_name"]),
			crud.Stringify(row["name"]),
			crud.Stringify(row["sale_number"]),
			crud.Stringify(row["invoice_number"]),
			crud.Stringify(row["code"]),
			crud.Stringify(row["id"]),
		),
		Sublabel:    stringutil.FirstNonEmpty(crud.Stringify(row["customer_name"]), crud.Stringify(row[field])),
		SourceField: field,
	}
}
