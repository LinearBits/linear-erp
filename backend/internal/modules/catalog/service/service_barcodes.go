package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) ValidateBarcodes(
	ctx context.Context,
	req types.BarcodeValidationRequest,
) (*types.BarcodeValidationResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ValidateBarcodes")
	defer span.End()
	codes := s.collectUniqueBarcodes(req)
	if len(codes) == 0 {
		return &types.BarcodeValidationResponse{Valid: true, Duplicates: []types.BarcodeDuplicate{}}, nil
	}

	resolved, err := tenant.ResolveScope(ctx, "", req.CompanyID)
	if err != nil {
		if catalogDomainOnly(err) {
			return nil, err
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "catalog.validate_barcodes.scope_failed", "catalog.service.ValidateBarcodes", "resolve_scope", err)
	}
	companyID := resolved.CompanyID

	dupObjects := make([]types.BarcodeDuplicate, 0, len(codes))
	for _, code := range codes {
		if s.deps.DB != nil {
			duplicate, err := s.registeredBarcodeDuplicate(ctx, resolved.TenantID, companyID, code, req)
			if err != nil {
				return nil, err
			}
			if duplicate != nil {
				dupObjects = append(dupObjects, *duplicate)
			}
			continue
		}
		if row, err := s.firstConflictingProductRow(ctx, code, companyID, req.ExcludeProductID); err != nil {
			return nil, err
		} else if row != nil {
			dupObjects = append(dupObjects, s.barcodeDuplicateFromProduct(code, row))
			continue
		}
		if row, err := s.firstConflictingVariantRow(ctx, code, companyID, req.ExcludeVariantID); err != nil {
			return nil, err
		} else if row != nil {
			dupObjects = append(dupObjects, s.barcodeDuplicateFromVariant(ctx, code, row))
		}
	}

	return &types.BarcodeValidationResponse{
		Valid:      len(dupObjects) == 0,
		Duplicates: dupObjects,
	}, nil
}

func (s *DefaultService) registeredBarcodeDuplicate(ctx context.Context, tenantID, companyID, code string, req types.BarcodeValidationRequest) (*types.BarcodeDuplicate, error) {
	duplicate := types.BarcodeDuplicate{Code: code, EntityType: "Product"}
	var parentName, variantName string
	err := postgres.Querier(ctx, s.deps.DB).QueryRow(ctx, `
		SELECT b.product_id, COALESCE(b.product_variant_id, ''), COALESCE(p.name, ''),
			COALESCE(v.name, ''), COALESCE(v.sku, p.sku, '')
		FROM product_barcodes b
		JOIN products p ON p.id = b.product_id AND p.tenant_id = b.tenant_id AND p.company_id = b.company_id
		LEFT JOIN product_variants v ON v.id = b.product_variant_id AND v.tenant_id = b.tenant_id AND v.company_id = b.company_id
		WHERE b.tenant_id = $1 AND b.company_id = $2 AND b.barcode = $3`,
		tenantID, companyID, code).Scan(&duplicate.ProductID, &duplicate.VariantID, &parentName, &variantName, &duplicate.SKU)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "catalog.validate_barcodes.registry_failed", "catalog.service.ValidateBarcodes", "lookup", err)
	}
	if duplicate.VariantID == "" {
		if duplicate.ProductID == req.ExcludeProductID {
			return nil, nil
		}
		duplicate.ProductName = parentName
		return &duplicate, nil
	}
	if duplicate.VariantID == req.ExcludeVariantID {
		return nil, nil
	}
	duplicate.EntityType, duplicate.ProductName = "ProductVariant", variantName
	if parentName != "" {
		duplicate.ProductName += " (" + parentName + ")"
	}
	return &duplicate, nil
}

func (s *DefaultService) collectUniqueBarcodes(req types.BarcodeValidationRequest) []string {
	seen := make(map[string]struct{})
	var out []string
	addSlice := func(slice []string) {
		for _, code := range slice {
			t := strings.TrimSpace(code)
			if t == "" {
				continue
			}
			if _, ok := seen[t]; ok {
				continue
			}
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	addSlice(req.Codes)
	addSlice(req.Barcodes)
	return out
}

func (s *DefaultService) firstConflictingProductRow(
	ctx context.Context,
	barcode, companyID, excludeProductID string,
) (map[string]any, error) {
	filters := map[string]any{"barcode": barcode}
	if strings.TrimSpace(companyID) != "" {
		filters["company_id"] = companyID
	}
	items, _, err := s.repo.List(ctx, "Product", filters, 2, 0)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "catalog.validate_barcodes.list_products_failed", "catalog.service.firstConflictingProductRow", "list", err)
	}
	for _, it := range items {
		id := crud.Stringify(it["id"])
		if excludeProductID != "" && id == excludeProductID {
			continue
		}
		if catalogRowMatchesBarcode(it, barcode) {
			return it, nil
		}
	}
	return nil, nil
}

func (s *DefaultService) firstConflictingVariantRow(
	ctx context.Context,
	barcode, companyID, excludeVariantID string,
) (map[string]any, error) {
	filters := map[string]any{"barcode": barcode}
	if strings.TrimSpace(companyID) != "" {
		filters["company_id"] = companyID
	}
	items, _, err := s.repo.List(ctx, "ProductVariant", filters, 2, 0)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "catalog.validate_barcodes.list_variants_failed", "catalog.service.firstConflictingVariantRow", "list", err)
	}
	for _, it := range items {
		id := crud.Stringify(it["id"])
		if excludeVariantID != "" && id == excludeVariantID {
			continue
		}
		if catalogRowMatchesBarcode(it, barcode) {
			return it, nil
		}
	}
	return nil, nil
}

func catalogRowMatchesBarcode(row map[string]any, barcode string) bool {
	target := strings.TrimSpace(barcode)
	if target == "" {
		return false
	}
	if strings.TrimSpace(crud.Stringify(row["barcode"])) == target {
		return true
	}
	return catalogBarcodesContains(row["barcodes"], target)
}

func catalogBarcodesContains(raw any, target string) bool {
	target = strings.TrimSpace(target)
	switch arr := raw.(type) {
	case []string:
		for _, code := range arr {
			if strings.TrimSpace(code) == target {
				return true
			}
		}
	case []any:
		for _, code := range arr {
			if strings.TrimSpace(crud.Stringify(code)) == target {
				return true
			}
		}
	}
	return false
}

func (s *DefaultService) barcodeDuplicateFromProduct(code string, row map[string]any) types.BarcodeDuplicate {
	return types.BarcodeDuplicate{
		Code:        code,
		EntityType:  "Product",
		ProductID:   crud.Stringify(row["id"]),
		ProductName: crud.Stringify(row["name"]),
		SKU:         crud.Stringify(row["sku"]),
	}
}

func (s *DefaultService) barcodeDuplicateFromVariant(
	ctx context.Context,
	code string,
	row map[string]any,
) types.BarcodeDuplicate {
	variantName := crud.Stringify(row["name"])
	parentID := crud.Stringify(row["product_id"])
	display := variantName
	if parentID != "" {
		if p, err := s.repo.Get(ctx, "Product", parentID); err == nil && len(p) > 0 {
			pn := crud.Stringify(p["name"])
			if pn != "" {
				display = variantName + " (" + pn + ")"
			}
		}
	}
	return types.BarcodeDuplicate{
		Code:        code,
		EntityType:  "ProductVariant",
		ProductID:   parentID,
		VariantID:   crud.Stringify(row["id"]),
		ProductName: display,
		SKU:         crud.Stringify(row["sku"]),
	}
}

// requireUniqueBarcodes refuses a product or variant save whose barcode (or
// additional barcode) is already another product's or variant's in the
// company: a scan must resolve to one item.
func (s *DefaultService) requireUniqueBarcodes(ctx context.Context, entity, id, companyID string, data map[string]any) error {
	var codes []string
	codes = append(codes, conv.AsString(data["barcode"]))
	if entity == "Product" {
		codes = append(codes, conv.AsString(data["upc"]), conv.AsString(data["ean"]))
	}
	switch arr := data["barcodes"].(type) {
	case []string:
		codes = append(codes, arr...)
	case []any:
		for _, c := range arr {
			codes = append(codes, crud.Stringify(c))
		}
	}
	packaging, additional := data["packaging"], data["additional_packages"]
	if entity == "Product" {
		additional = nil
	}
	if s.deps.DB != nil && (packaging != nil || additional != nil) {
		rows, err := postgres.Querier(ctx, s.deps.DB).Query(ctx,
			`SELECT * FROM catalog_scan_codes(NULL, NULL, NULL, NULL, $1::jsonb, $2::jsonb)`, packaging, additional)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var code string
			if err := rows.Scan(&code); err != nil {
				return err
			}
			codes = append(codes, code)
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if strings.TrimSpace(companyID) == "" && id != "" && s.repo != nil {
		if existing, err := s.repo.Get(ctx, entity, id); err == nil && existing != nil {
			companyID = conv.AsString(existing["company_id"])
		}
	}
	req := types.BarcodeValidationRequest{Codes: codes, CompanyID: companyID}
	if len(s.collectUniqueBarcodes(req)) == 0 {
		return nil
	}
	if entity == "ProductVariant" {
		req.ExcludeVariantID = id
	} else {
		req.ExcludeProductID = id
	}
	res, err := s.ValidateBarcodes(ctx, req)
	if err != nil {
		return err
	}
	if len(res.Duplicates) > 0 {
		d := res.Duplicates[0]
		return apperr.Conflict(fmt.Sprintf("barcode %s is already used by %s", d.Code, d.ProductName))
	}
	return nil
}

// requireUniqueSKU refuses a SKU another product or variant already has,
// ignoring case and surrounding spaces ("mug-1" is "MUG-1"): the unique index
// compares exact text, so a case variant passed it. Archived items keep their
// SKU (the index covers them), and a new or changed SKU may not be another
// kind's either: a scan would match both and the till sells the variant.
func (s *DefaultService) requireUniqueSKU(ctx context.Context, entity, id string, data map[string]any) error {
	raw, present := data["sku"]
	if !present {
		return nil
	}
	sku := strings.TrimSpace(crud.Stringify(raw))
	if sku == "" {
		return nil
	}
	data["sku"] = sku
	companyID := strings.TrimSpace(conv.AsString(data["company_id"]))
	unchanged := false
	if id != "" {
		existing, err := s.repo.Get(ctx, entity, id)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		if companyID == "" {
			companyID = strings.TrimSpace(conv.AsString(existing["company_id"]))
		}
		unchanged = existing != nil && strings.EqualFold(strings.TrimSpace(crud.Stringify(existing["sku"])), sku)
	}
	if companyID == "" {
		companyID = tenant.FromContext(ctx).CompanyID
	}
	kinds := []string{entity}
	if !unchanged {
		// An item saved with the SKU it already had is not refused for a
		// clash between kinds that predates this check.
		kinds = []string{"Product", "ProductVariant"}
	}
	for _, kind := range kinds {
		exclude := ""
		if kind == entity {
			exclude = id
		}
		taken, err := s.skuHolder(ctx, kind, companyID, sku, exclude)
		if err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "catalog.require_unique_sku.list_failed", "catalog.service.requireUniqueSKU", "list", err)
		}
		if taken {
			if kind == "ProductVariant" {
				return apperr.Conflict("a variant with this SKU already exists")
			}
			return apperr.Conflict("a product with this SKU already exists")
		}
	}
	return nil
}

// skuHolder reports whether a product or variant (kind) of the company other
// than exclude has the SKU, in any case, archived or not.
func (s *DefaultService) skuHolder(ctx context.Context, kind, companyID, sku, exclude string) (bool, error) {
	filters := map[string]any{"sku": map[string]any{"$ieq": sku}, "include_archived": true, "__skip_total": true}
	if kind == "ProductVariant" {
		filters["include_archived_products"] = true
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	rows, err := s.repo.ListData(ctx, kind, filters, 2, 0)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if exclude != "" && crud.Stringify(row["id"]) == exclude {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(crud.Stringify(row["sku"])), sku) {
			return true, nil
		}
	}
	return false, nil
}
