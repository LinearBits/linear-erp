package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// scanCodeMatch is the variant and the product row a scanned code names
// (nil when the code names none).
type scanCodeMatch struct {
	Variant map[string]any
	Product map[string]any
}

// scanCodeLookup resolves a scanned code to the variant and the product it
// names, in one query: a registered barcode (barcode, additional barcodes,
// UPC, EAN, package barcodes), a variant SKU or scale number, or a product
// SKU.
type scanCodeLookup interface {
	LookupScanCode(ctx context.Context, tenantID, companyID, code string) (scanCodeMatch, error)
}

// lookupScanCodeSQL finds a code's owner through the barcode registry's
// unique index, then variant SKU, variant scale number and product SKU, each
// through its own index; rank orders the matches by that precedence. Only
// what the till may sell is matched: an active, unarchived product shown in
// the POS (and, for a variant, an active, unarchived variant of one), so a
// retired item's code falls through to the next owner instead of selling it.
const lookupScanCodeSQL = `
WITH hit AS (
    SELECT product_id, product_variant_id FROM product_barcodes
    WHERE tenant_id = $1 AND company_id = $2 AND barcode = $3::text
), pos_products AS NOT MATERIALIZED (
    SELECT p.* FROM products p
    WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.deleted_at IS NULL
        AND p.is_active AND NOT p.archived AND p.available_in_pos
), pos_variants AS NOT MATERIALIZED (
    SELECT v.* FROM product_variants v
    WHERE v.tenant_id = $1 AND v.company_id = $2 AND v.deleted_at IS NULL
        AND v.is_active AND NOT v.archived
        AND EXISTS (SELECT 1 FROM pos_products p WHERE p.id = v.product_id)
)
SELECT 'variant', 0, row_to_json(v)::jsonb FROM hit JOIN pos_variants v ON v.id = hit.product_variant_id
UNION ALL
SELECT 'product', 0, row_to_json(p)::jsonb FROM hit JOIN pos_products p ON p.id = hit.product_id
    WHERE hit.product_variant_id IS NULL
UNION ALL
SELECT 'variant', 1, row_to_json(v)::jsonb FROM pos_variants v WHERE v.sku = $3::text
UNION ALL
SELECT 'variant', 2, row_to_json(v)::jsonb FROM pos_variants v WHERE v.scale_number = $4::numeric
UNION ALL
SELECT 'product', 1, row_to_json(p)::jsonb FROM pos_products p WHERE p.sku = $3::text
ORDER BY 2`

// postgresScanCodes runs lookupScanCodeSQL on the read pool.
type postgresScanCodes struct {
	pool db.Pool
}

func (p postgresScanCodes) LookupScanCode(ctx context.Context, tenantID, companyID, code string) (scanCodeMatch, error) {
	if tenantID == "" || companyID == "" {
		return scanCodeMatch{}, apperr.Validation("tenant and company are required")
	}
	if p.pool == nil {
		return scanCodeMatch{}, apperr.ServiceUnavailable("catalog database is not available")
	}
	ctx, span := observability.StartSpan(pluginkit.ReadCtx(ctx), "db.LookupScanCode")
	span.SetAttributes(attribute.String("db.entity", "Product"), attribute.String("db.operation", "LookupScanCode"))
	defer span.End()
	var scale any
	if n, err := strconv.ParseFloat(code, 64); err == nil && !math.IsInf(n, 0) && !math.IsNaN(n) {
		scale = code
	}
	rows, err := p.pool.Query(ctx, lookupScanCodeSQL, tenantID, companyID, code, scale)
	if err != nil {
		logging.LogErrorEvent(ctx, "db.catalog.lookup_scan_code.failed", err)
		return scanCodeMatch{}, err
	}
	defer rows.Close()
	var match scanCodeMatch
	for rows.Next() {
		var kind string
		var rank int
		var raw []byte
		if err := rows.Scan(&kind, &rank, &raw); err != nil {
			return scanCodeMatch{}, err
		}
		if (kind == "variant" && match.Variant != nil) || (kind == "product" && match.Product != nil) {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal(raw, &row); err != nil {
			return scanCodeMatch{}, fmt.Errorf("decode %s: %w", kind, err)
		}
		if kind == "variant" {
			match.Variant = row
		} else {
			match.Product = row
		}
	}
	return match, rows.Err()
}
