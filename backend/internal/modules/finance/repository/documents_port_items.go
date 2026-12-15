package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
)

// invoicesListItemSQL finds a live invoice of the company whose JSON lines
// contain one of the line shapes $3 (a jsonb array of one-key objects).
const invoicesListItemSQL = `SELECT EXISTS (
	SELECT 1 FROM invoices i, jsonb_array_elements($3::jsonb) shape
	WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.deleted_at IS NULL
	  AND jsonb_typeof(i.items) = 'array' AND i.items @> jsonb_build_array(shape)
)`

// InvoicesListItem implements plugincaps.FinanceDocumentsPort. Invoice lines
// name a product by product_id and a variant by variant_id; lines a POS sale
// wrote may carry product_variant_id.
func (p *DocumentsPort) InvoicesListItem(ctx context.Context, tenantID, companyID, itemID string, variant bool) (bool, error) {
	itemID = strings.TrimSpace(itemID)
	if !p.ready() || itemID == "" {
		return false, nil
	}
	keys := []string{"product_id"}
	if variant {
		keys = []string{"variant_id", "product_variant_id"}
	}
	shapes := make([]map[string]string, 0, len(keys))
	for _, k := range keys {
		shapes = append(shapes, map[string]string{k: itemID})
	}
	raw, err := json.Marshal(shapes)
	if err != nil {
		return false, err
	}
	var listed bool
	if err := postgres.Querier(ctx, p.pool).QueryRow(ctx, invoicesListItemSQL, tenantID, companyID, raw).Scan(&listed); err != nil {
		return false, fmt.Errorf("check invoice lines: %w", err)
	}
	return listed, nil
}
