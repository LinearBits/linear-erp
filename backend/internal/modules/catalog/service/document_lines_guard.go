package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// documentLinesUsingSQL finds a live quotation, sales order or not yet
// completed sale of the company whose JSON lines contain any of the line
// shapes $3 (a jsonb array of one-key objects): those documents keep their
// lines in items, not in a line table the entity checks can list.
const documentLinesUsingSQL = `WITH shapes AS (
	SELECT jsonb_build_array(shape) AS line FROM jsonb_array_elements($3::jsonb) shape
)
SELECT EXISTS (
	SELECT 1 FROM quotations q, shapes
	WHERE q.tenant_id = $1::uuid AND q.company_id = $2 AND q.deleted_at IS NULL AND q.items @> shapes.line
) OR EXISTS (
	SELECT 1 FROM sales_orders o, shapes
	WHERE o.tenant_id = $1::uuid AND o.company_id = $2 AND o.deleted_at IS NULL AND o.items @> shapes.line
) OR EXISTS (
	SELECT 1 FROM sales s, shapes
	WHERE s.tenant_id = $1::uuid AND s.company_id = $2 AND s.deleted_at IS NULL
		AND s.status IN ('draft', 'pending', 'on_hold') AND s.items @> shapes.line
)`

// documentLineShapes are the line objects that name the product (field
// product_id) or variant id: variant lines carry variant_id or
// product_variant_id.
func documentLineShapes(field, id string) ([]byte, error) {
	keys := []string{"product_id"}
	if field != "product_id" {
		keys = []string{"variant_id", "product_variant_id"}
	}
	shapes := make([]map[string]string, 0, len(keys))
	for _, k := range keys {
		shapes = append(shapes, map[string]string{k: id})
	}
	return json.Marshal(shapes)
}

// refuseWhileOnDocuments refuses deleting the product or variant id while a
// quotation, sales order or held sale lists it: converting or completing the
// document would then sell an item that no longer exists.
func (s *DefaultService) refuseWhileOnDocuments(ctx context.Context, field, id, what string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	ownerSQL := `SELECT tenant_id::text, company_id FROM products WHERE id = $1`
	if field != "product_id" {
		ownerSQL = `SELECT tenant_id::text, company_id FROM product_variants WHERE id = $1`
	}
	var tenantID, companyID string
	err := tx.QueryRow(ctx, ownerSQL, id).Scan(&tenantID, &companyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the %s's company: %w", what, err)
	}
	shapes, err := documentLineShapes(field, id)
	if err != nil {
		return err
	}
	var used bool
	if err := tx.QueryRow(ctx, documentLinesUsingSQL, tenantID, companyID, shapes).Scan(&used); err != nil {
		return fmt.Errorf("check the %s's documents: %w", what, err)
	}
	if used {
		return apperr.Conflict("this " + what + " is on quotations, sales orders or held sales; archive it instead of deleting it")
	}
	return nil
}
