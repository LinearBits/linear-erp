package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// duplicateVariantDropFields are identity, audit and lifecycle columns a
// duplicated variant must not inherit from its source row, and the codes a
// scan finds it by: package barcodes and the scale number must stay unique.
var duplicateVariantDropFields = map[string]struct{}{
	"barcode": {}, "packaging": {}, "additional_packages": {}, "scale_number": {},
	"created_at": {}, "updated_at": {}, "created_by": {}, "created_by_id": {},
	"updated_by": {}, "updated_by_id": {}, "deleted_at": {}, "version": {},
	"archived": {}, "archived_at": {}, "archived_by_id": {}, "archive_reason": {},
}

func (s *DefaultService) DuplicateVariant(ctx context.Context, variantID string) (*types.DuplicateVariantResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.DuplicateVariant")
	defer span.End()
	if variantID == "" {
		return nil, apperr.Validation("variant_id is required")
	}

	var resp *types.DuplicateVariantResponse
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		original, err := s.variants.Get(txCtx, variantID)
		if err != nil {
			return logging.LogAndReturn(txCtx, "catalog.duplicate_variant.get_failed", err)
		}
		if !s.inDataScope(txCtx, "ProductVariant", original) {
			return apperr.NotFound("ProductVariant", variantID)
		}

		copyRow := make(map[string]any, len(original))
		for k, v := range original {
			if _, skip := duplicateVariantDropFields[k]; !skip {
				copyRow[k] = v
			}
		}
		if s.authz != nil {
			copyRow = s.authz.StripReadRestrictedFields(txCtx, "ProductVariant", copyRow)
			copyRow = s.authz.StripUnpermittedFields(txCtx, "ProductVariant", copyRow, plugincaps.ActionCreate)
		}
		copyRow["id"] = uuid.New().String()
		copyRow["product_id"] = original["product_id"]
		if _, ok := copyRow["name"]; !ok && original["name"] != nil {
			copyRow["name"] = original["name"]
		}
		if _, ok := copyRow["is_active"]; !ok && original["is_active"] != nil {
			copyRow["is_active"] = original["is_active"]
		}
		if cid := companyOf(txCtx, original); cid != "" {
			copyRow["company_id"] = cid
		}
		baseSKU := strings.TrimSpace(crud.Stringify(original["sku"]))
		if baseSKU == "" {
			baseSKU = "VAR"
		}
		sku, err := s.freeVariantSKU(txCtx, companyOf(txCtx, original), baseSKU+"-COPY")
		if err != nil {
			return err
		}
		copyRow["sku"] = sku
		// Barcodes must stay unique, so the duplicate starts without them.
		copyRow["barcodes"] = []string{}

		result, err := s.variants.Create(txCtx, copyRow)
		if err != nil {
			return logging.LogAndReturn(txCtx, "catalog.duplicate_variant.create_failed", err)
		}
		if s.authz != nil {
			result = s.authz.StripReadRestrictedFields(txCtx, "ProductVariant", result)
		}

		variant, err := conv.ToStructResult[types.ProductVariant](result)
		if err != nil {
			return logging.LogAndReturn(txCtx, "catalog.duplicate_variant.mapper_failed", err)
		}

		resp = &types.DuplicateVariantResponse{
			Variant:        &variant,
			DuplicatedFrom: variantID,
		}
		return nil
	})

	return resp, err
}

// maxVariantImportRows bounds one import call; the client sends a large
// sheet in chunks.
const maxVariantImportRows = 1000

// ImportVariants validates every row, resolves each row's product (by id, or
// by exact name within the company) and creates each product's variants in
// one transaction. Rows of a product that fails are reported, not partially
// created.
func (s *DefaultService) ImportVariants(
	ctx context.Context,
	companyID string,
	items []types.VariantImportItem,
) (*types.VariantImportResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ImportVariants")
	defer span.End()
	ctx = rulehooks.WithVia(ctx, rulehooks.ViaImport)
	if len(items) == 0 {
		return nil, apperr.Validation("variants are required")
	}
	if s.authz != nil {
		if err := s.authz.CheckPermission(ctx, "productvariant", plugincaps.ActionCreate); err != nil {
			return nil, apperr.Forbidden("your role may not create variants")
		}
	}
	for _, it := range items {
		probe := map[string]any{"name": it.Name}
		for field, set := range map[string]bool{
			"sku": it.SKU != "", "barcode": it.Barcode != "", "price": it.Price != 0,
			"cost_price": it.CostPrice != 0, "scale_number": it.ScaleNumber != nil, "attributes": len(it.Attributes) > 0,
		} {
			if set {
				probe[field] = true
			}
		}
		if err := s.requireWritable(ctx, "ProductVariant", probe, plugincaps.ActionCreate); err != nil {
			return nil, err
		}
	}
	if len(items) > maxVariantImportRows {
		return nil, apperr.Validation(fmt.Sprintf("at most %d variants can be imported at once", maxVariantImportRows))
	}
	for i := range items {
		if err := normalizeVariantImportItem(i+1, &items[i]); err != nil {
			return nil, err
		}
	}
	resolved, err := tenant.ResolveScope(ctx, "", companyID)
	if err != nil {
		return nil, err
	}
	companyID = resolved.CompanyID
	if companyID != "" {
		if err := s.requireCompanyAccess(ctx, companyID); err != nil {
			return nil, err
		}
		ctx = tenant.WithScope(ctx, resolved.Scope)
	}

	var names []string
	for _, it := range items {
		if it.ProductID == "" {
			names = append(names, it.ProductName)
		}
	}
	productsByName, err := s.listProductsByNames(ctx, names, companyID)
	if err != nil {
		return nil, err
	}

	result := &types.VariantImportResult{Total: len(items)}
	grouped := map[string][]types.VariantImportItem{}
	rowNumbers := map[string][]int{}
	var order []string
	for i, it := range items {
		productID := it.ProductID
		if productID == "" {
			productID = productsByName[it.ProductName]
		}
		if productID == "" {
			result.Skipped++
			result.SkippedRows = append(result.SkippedRows, i+1)
			if !slices.Contains(result.NotFoundProducts, it.ProductName) {
				result.NotFoundProducts = append(result.NotFoundProducts, it.ProductName)
			}
			continue
		}
		if _, seen := grouped[productID]; !seen {
			order = append(order, productID)
		}
		grouped[productID] = append(grouped[productID], it)
		rowNumbers[productID] = append(rowNumbers[productID], i+1)
	}

	for _, productID := range order {
		variants := grouped[productID]
		if failed, err := s.importProductVariants(ctx, productID, variants); err != nil {
			if !catalogDomainOnly(err) && !apperr.IsNotFound(err) {
				return nil, err
			}
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %s", variantImportErrorLabel(variants[0], failed), apperr.ClientMessage(err)))
			result.Skipped += len(variants)
			result.SkippedRows = append(result.SkippedRows, rowNumbers[productID]...)
			continue
		}
		result.Created += len(variants)
	}
	return result, nil
}

func normalizeVariantImportItem(row int, it *types.VariantImportItem) error {
	it.ProductID = strings.TrimSpace(it.ProductID)
	it.ProductName = strings.TrimSpace(it.ProductName)
	it.Name = strings.TrimSpace(it.Name)
	it.SKU = strings.TrimSpace(it.SKU)
	it.Barcode = strings.TrimSpace(it.Barcode)
	switch {
	case it.ProductID == "" && it.ProductName == "":
		return apperr.Validation(fmt.Sprintf("row %d: product_id or product_name is required", row))
	case it.Name == "":
		return apperr.Validation(fmt.Sprintf("row %d: name is required", row))
	case !(it.Price >= 0) || math.IsInf(it.Price, 0):
		return apperr.Validation(fmt.Sprintf("row %d: price must be zero or more", row))
	case !(it.CostPrice >= 0) || math.IsInf(it.CostPrice, 0):
		return apperr.Validation(fmt.Sprintf("row %d: cost_price must be zero or more", row))
	case it.ScaleNumber != nil && (*it.ScaleNumber <= 0 || math.IsInf(*it.ScaleNumber, 0) || math.IsNaN(*it.ScaleNumber) || *it.ScaleNumber != math.Trunc(*it.ScaleNumber)):
		return apperr.Validation(fmt.Sprintf("row %d: scale_number must be a positive whole number", row))
	}
	return nil
}

// variantImportErrorLabel names a failed group: its product name when the rows
// carry one, else the variant row that failed (a bare product id means nothing
// to the person reading the import result).
func variantImportErrorLabel(it types.VariantImportItem, failedVariant string) string {
	if it.ProductName != "" {
		return it.ProductName
	}
	if failedVariant != "" {
		return failedVariant
	}
	return it.ProductID
}

// importProductVariants creates one product's variants in one transaction and,
// on failure, returns the name of the variant row that failed.
func (s *DefaultService) importProductVariants(ctx context.Context, productID string, variants []types.VariantImportItem) (string, error) {
	// The parent must be visible in the caller's scope: variant creates stamp
	// the caller's tenant/company, so an unchecked id would attach variants to
	// another company's product.
	if _, err := s.products.Get(ctx, productID); err != nil {
		return "", err
	}
	parent, err := s.repo.Get(ctx, "Product", productID)
	if err != nil {
		return "", err
	}
	if parent == nil || (s.authz != nil && !s.authz.PassesDataScope(ctx, "Product", parent)) {
		return "", apperr.NotFound("product", productID)
	}
	if conv.ToBool(parent["archived"]) {
		return "", apperr.Conflict("product is archived; restore it before importing variants")
	}
	failed := ""
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		for _, v := range variants {
			data := map[string]any{
				"id":         uuid.New().String(),
				"product_id": productID,
				"name":       v.Name,
				"price":      v.Price,
				"is_active":  true,
			}
			// A price in the sheet is the variant's own; without one it sells
			// as its product does. Without a cost it takes the product's: a
			// zero cost would value its stock and cost of goods at nothing,
			// and cost_price is fixed once stock moves.
			if v.Price > 0 {
				data["pricing_mode"] = "fixed"
			}
			if v.CostPrice > 0 {
				data["cost_price"] = v.CostPrice
				data["cost_pricing_mode"] = "fixed"
			}
			// A sheet without a SKU gets one from the product and the option
			// values (TSHIRT-S-BLACK), as a variant made in the app does.
			if v.SKU != "" {
				data["sku"] = v.SKU
			}
			if v.Barcode != "" {
				data["barcode"] = v.Barcode
			}
			if v.ScaleNumber != nil {
				data["scale_number"] = *v.ScaleNumber
			}
			if len(v.Attributes) > 0 {
				data["attributes"] = v.Attributes
			}
			if _, err := s.variants.Create(txCtx, data); err != nil {
				failed = v.Name
				return err
			}
		}
		// A standard product with variants is one that has variants, as the
		// variant generator marks it: labels and the till list its variants.
		if strings.TrimSpace(conv.AsString(parent["product_type"])) == "standard" {
			if _, err := s.Update(crud.WithModuleWrite(txCtx), productID, map[string]any{"product_type": "variant"}); err != nil {
				return err
			}
		}
		return nil
	})
	return failed, err
}

func (s *DefaultService) listProductsByNames(
	ctx context.Context,
	names []string,
	companyID string,
) (map[string]string, error) {
	out := make(map[string]string, len(names))
	if len(names) == 0 {
		return out, nil
	}
	unique := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, n := range names {
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		unique = append(unique, n)
	}
	const maxInChunk = 500
	batch := int32(pagination.InternalScanBatch)
	for start := 0; start < len(unique); start += maxInChunk {
		end := min(start+maxInChunk, len(unique))
		filters := map[string]any{
			"name":         map[string]any{"$in": unique[start:end]},
			"__skip_total": true,
		}
		if companyID != "" {
			filters["company_id"] = companyID
		}
		var offset int32
		for {
			page, _, err := s.repo.List(ctx, "Product", filters, batch, offset)
			if err != nil {
				return nil, err
			}
			for _, row := range page {
				name := strings.TrimSpace(crud.Stringify(row["name"]))
				id, _ := row["id"].(string)
				if name == "" || id == "" {
					continue
				}
				if existing, exists := out[name]; exists && existing != id {
					return nil, apperr.Validation(fmt.Sprintf("product name %q is ambiguous; use product_id", name))
				}
				out[name] = id
			}
			if len(page) < int(batch) {
				break
			}
			offset += batch
		}
	}
	return out, nil
}

// freeVariantSKU is base when no variant of the company has it, else
// base-2, base-3, ...
func (s *DefaultService) freeVariantSKU(ctx context.Context, companyID, base string) (string, error) {
	candidate := base
	for n := 2; n < 50; n++ {
		taken, err := s.skuTaken(ctx, "ProductVariant", companyID, candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
		candidate = base + "-" + strconv.Itoa(n)
	}
	return "", apperr.Conflict("could not pick a free variant SKU; enter one")
}
