package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxProductComponents = 100
	maxComponentQuantity = 1e6
)

// componentStockSQL is whether the part keeps stock (catalogrow.ProductTracksStock).
const componentStockSQL = `cp.track_inventory
	AND LOWER(COALESCE(cp.product_type, '')) NOT IN ('service', 'non_inventory', 'non-inventory', 'digital', 'bundle')`

func isBundle(row map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(conv.AsString(row["product_type"])), plugincaps.ProductTypeBundle)
}

// keepBundleUnstocked enforces that bundles and other stockless product types
// (service, digital, non_inventory) cannot be configured to keep own stock.
func keepBundleUnstocked(stored, data map[string]any) error {
	next := maps.Clone(stored)
	if next == nil {
		next = map[string]any{}
	}
	maps.Copy(next, data)
	productType := strings.ToLower(strings.TrimSpace(conv.AsString(next["product_type"])))
	if !stocklessProductTypes[productType] {
		return nil
	}
	if v, set := data["track_inventory"]; set && conv.ToBool(v) {
		storedType := strings.ToLower(strings.TrimSpace(conv.AsString(stored["product_type"])))
		if productType == plugincaps.ProductTypeBundle {
			if stored == nil || storedType == plugincaps.ProductTypeBundle {
				return apperr.Validation("a bundle keeps no stock of its own; its parts do")
			}
		} else {
			return apperr.Validation("only goods kept in stock can track inventory")
		}
	}
	if conv.ToBool(next["track_inventory"]) || stored == nil {
		data["track_inventory"] = false
	}
	return nil
}

// SetProductComponents replaces what a product, or one of its variants, is
// made of. The parts are goods of the same company that keep stock.
func (s *DefaultService) SetProductComponents(ctx context.Context, req types.SetProductComponentsRequest) (*types.ProductComponentsResponse, error) {
	req.ProductID, req.VariantID = strings.TrimSpace(req.ProductID), strings.TrimSpace(req.VariantID)
	if req.ProductID == "" {
		return nil, apperr.Validation("product_id is required")
	}
	parts, err := cleanComponents(req)
	if err != nil {
		return nil, err
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		tx := db.TxFromContext(txCtx)
		if tx == nil {
			return apperr.Internal("saving a product's parts needs a database transaction", nil)
		}
		locked, _, err := s.repo.ListForUpdate(txCtx, "Product", pagination.SkipTotal(map[string]any{"id": req.ProductID}), 1, 0)
		if err != nil {
			return err
		}
		if len(locked) == 0 || !s.inDataScope(plugincaps.WithRecordAction(txCtx, plugincaps.ActionEdit), "Product", locked[0]) {
			return apperr.NotFound("Product", req.ProductID)
		}
		product := locked[0]
		if len(parts) > 0 && !isBundle(product) && !catalogrow.ProductTracksStock(product) {
			return apperr.Validation("only a bundle, or goods kept in stock, can be made of other products")
		}
		if err := checkOwnVariant(txCtx, tx, product, req.VariantID); err != nil {
			return err
		}
		if err := checkComponents(txCtx, tx, product, parts); err != nil {
			return err
		}
		if err := saveComponents(txCtx, tx, product, req.VariantID, parts); err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "catalog.components.save_failed", "catalog.service", "save", err)
		}
		s.WriteAudit(txCtx, "set_components", req.ProductID, map[string]any{"variant_id": req.VariantID, "components": parts})
		return crud.PublishUpdated(txCtx, "Product", req.ProductID, product, map[string]any{"components": parts})
	})
	if err != nil {
		return nil, err
	}
	return s.GetProductComponents(ctx, types.GetProductComponentsRequest{ProductID: req.ProductID})
}

func cleanComponents(req types.SetProductComponentsRequest) ([]types.ProductComponentInput, error) {
	if len(req.Components) > maxProductComponents {
		return nil, apperr.Validation(fmt.Sprintf("a product can have up to %d parts", maxProductComponents))
	}
	seen := map[plugincaps.TrackingKey]bool{}
	out := make([]types.ProductComponentInput, 0, len(req.Components))
	for i, part := range req.Components {
		part.ProductID, part.VariantID = strings.TrimSpace(part.ProductID), strings.TrimSpace(part.VariantID)
		if part.ProductID == "" {
			return nil, apperr.Validation(fmt.Sprintf("part %d: choose a product", i+1))
		}
		part.Quantity = money.Round(part.Quantity, money.MaxDecimals)
		if !(part.Quantity > 0) || part.Quantity > maxComponentQuantity || math.IsInf(part.Quantity, 0) {
			return nil, apperr.Validation(fmt.Sprintf("part %d: enter how much of it one unit takes", i+1))
		}
		if part.ProductID == req.ProductID {
			return nil, apperr.Validation("a product cannot be a part of itself")
		}
		key := plugincaps.TrackingKey{ProductID: part.ProductID, VariantID: part.VariantID}
		if seen[key] {
			return nil, apperr.Validation("the same part is listed twice; put its whole quantity on one line")
		}
		seen[key] = true
		out = append(out, part)
	}
	return out, nil
}

func checkOwnVariant(ctx context.Context, tx pgx.Tx, product map[string]any, variantID string) error {
	if variantID == "" {
		return nil
	}
	var found bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product_variants
		WHERE id = $1 AND product_id = $2 AND deleted_at IS NULL)`, variantID, conv.AsString(product["id"])).Scan(&found); err != nil {
		return fmt.Errorf("look up variant: %w", err)
	}
	if !found {
		return apperr.NotFound("ProductVariant", variantID)
	}
	return nil
}

// checkComponents refuses a part that could not leave stock with the product.
// The parts' rows are share-locked, so none stops being usable before the list
// is saved.
func checkComponents(ctx context.Context, tx pgx.Tx, product map[string]any, parts []types.ProductComponentInput) error {
	if len(parts) == 0 {
		return nil
	}
	ids := make([]string, len(parts))
	for i, part := range parts {
		ids[i] = part.ProductID
	}
	slices.Sort(ids)
	type row struct {
		name             string
		stocked, serial  bool
		archived, styled bool
	}
	rows, err := tx.Query(ctx, `SELECT cp.id, cp.name, `+componentStockSQL+`, cp.track_serial_numbers, cp.archived,
			EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id = cp.id AND v.deleted_at IS NULL AND v.is_active AND NOT v.archived)
		FROM products cp
		WHERE cp.tenant_id = $1::uuid AND cp.company_id = $2 AND cp.id = ANY($3) AND cp.deleted_at IS NULL
		ORDER BY cp.id FOR SHARE OF cp`, conv.AsString(product["tenant_id"]), conv.AsString(product["company_id"]), ids)
	if err != nil {
		return fmt.Errorf("load parts: %w", err)
	}
	found := map[string]row{}
	var id string
	var r row
	if _, err := pgx.ForEachRow(rows, []any{&id, &r.name, &r.stocked, &r.serial, &r.archived, &r.styled}, func() error {
		found[id] = r
		return nil
	}); err != nil {
		return fmt.Errorf("load parts: %w", err)
	}
	for i, part := range parts {
		r, ok := found[part.ProductID]
		switch {
		case !ok:
			return apperr.Validation(fmt.Sprintf("part %d was not found in this company", i+1))
		case r.archived:
			return apperr.Validation(r.name + " is archived; restore it before making it a part")
		case !r.stocked:
			return apperr.Validation(r.name + " is not kept in stock, so it cannot be a part")
		case part.VariantID == "" && r.styled:
			return apperr.Validation(r.name + " comes in sizes or colors: choose which one is the part")
		}
		serial := r.serial
		if part.VariantID != "" {
			var own bool
			err := tx.QueryRow(ctx, `SELECT track_serial_numbers FROM product_variants
				WHERE id = $1 AND product_id = $2 AND deleted_at IS NULL AND NOT archived FOR SHARE`, part.VariantID, part.ProductID).Scan(&own)
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.Validation(fmt.Sprintf("the size or color of %s was not found", r.name))
			}
			if err != nil {
				return fmt.Errorf("load part variant: %w", err)
			}
			serial = serial || own
		}
		if serial && isBundle(product) {
			return apperr.Validation(r.name + " is tracked by serial number, and a bundle cannot say which one it takes; sell it on its own line")
		}
	}
	var createsCycle bool
	if err := tx.QueryRow(ctx, `
		WITH RECURSIVE bom(id, path) AS (
			SELECT UNNEST($3::text[]), UNNEST($3::text[])
			UNION ALL
			SELECT pc.component_product_id, b.path || ',' || pc.component_product_id
			FROM product_components pc
			JOIN bom b ON pc.product_id = b.id
			WHERE pc.tenant_id = $1::uuid
			  AND POSITION(pc.component_product_id IN b.path) = 0
		)
		SELECT EXISTS (SELECT 1 FROM bom WHERE id = $2)`,
		conv.AsString(product["tenant_id"]), conv.AsString(product["id"]), ids).Scan(&createsCycle); err != nil {
		return fmt.Errorf("check bill of materials cycle: %w", err)
	}
	if createsCycle {
		return apperr.Validation("a product cannot be a part of itself directly or through another part")
	}
	return nil
}

func saveComponents(ctx context.Context, tx pgx.Tx, product map[string]any, variantID string, parts []types.ProductComponentInput) error {
	productID := conv.AsString(product["id"])
	if _, err := tx.Exec(ctx, `DELETE FROM product_components
		WHERE tenant_id = $1::uuid AND product_id = $2 AND product_variant_id IS NOT DISTINCT FROM NULLIF($3, '')`,
		conv.AsString(product["tenant_id"]), productID, variantID); err != nil {
		return err
	}
	if len(parts) == 0 {
		return nil
	}
	compProducts := make([]string, len(parts))
	compVariants := make([]string, len(parts))
	quantities := make([]float64, len(parts))
	sortOrders := make([]int, len(parts))
	for i, part := range parts {
		compProducts[i] = part.ProductID
		compVariants[i] = part.VariantID
		quantities[i] = part.Quantity
		sortOrders[i] = i
	}
	_, err := tx.Exec(ctx, `INSERT INTO product_components
			(tenant_id, company_id, product_id, product_variant_id, component_product_id, component_variant_id, quantity, sort_order)
		SELECT $1::uuid, $2, $3, NULLIF($4, ''), v.comp_product_id, NULLIF(v.comp_variant_id, ''), v.qty, v.sort_order
		FROM unnest($5::text[], $6::text[], $7::numeric[], $8::int[])
			AS v(comp_product_id, comp_variant_id, qty, sort_order)`,
		conv.AsString(product["tenant_id"]), conv.AsString(product["company_id"]), productID, variantID,
		compProducts, compVariants, quantities, sortOrders)
	return err
}

const productComponentsSQL = `
	SELECT COALESCE(c.product_variant_id, ''), c.component_product_id, COALESCE(c.component_variant_id, ''),
		COALESCE(NULLIF(cv.name, ''), cp.name, ''), COALESCE(NULLIF(cv.sku, ''), cp.sku, ''), COALESCE(cp.unit_of_measure, ''),
		c.quantity::float8, COALESCE(NULLIF(cv.cost_price, 0), cp.cost_price, 0)::float8,
		cp.track_batches OR COALESCE(cv.track_batches, false),
		cp.track_serial_numbers OR COALESCE(cv.track_serial_numbers, false),
		CASE WHEN cp.deleted_at IS NOT NULL OR cv.deleted_at IS NOT NULL THEN 'was deleted'
			WHEN cp.archived OR COALESCE(cv.archived, false) THEN 'is archived'
			WHEN NOT (` + componentStockSQL + `) THEN 'is not kept in stock'
			WHEN c.component_variant_id IS NULL AND EXISTS (SELECT 1 FROM product_variants v
				WHERE v.product_id = cp.id AND v.deleted_at IS NULL AND v.is_active AND NOT v.archived) THEN 'comes in sizes or colours now: choose which one'
			ELSE '' END
	FROM product_components c
	JOIN products cp ON cp.id = c.component_product_id AND cp.tenant_id = c.tenant_id
	LEFT JOIN product_variants cv ON cv.id = c.component_variant_id
	WHERE c.tenant_id = $1::uuid AND c.company_id = $2 AND c.product_id = $3
	ORDER BY c.product_variant_id NULLS FIRST, c.sort_order, c.id`

// GetProductComponents reads what a product is made of, each variant with a
// list of its own apart, and the products it is a part of.
func (s *DefaultService) GetProductComponents(ctx context.Context, req types.GetProductComponentsRequest) (*types.ProductComponentsResponse, error) {
	product, err := s.repo.Get(ctx, "Product", strings.TrimSpace(req.ProductID))
	if err != nil {
		return nil, err
	}
	if !s.inDataScope(ctx, "Product", product) {
		return nil, apperr.NotFound("Product", req.ProductID)
	}
	out := &types.ProductComponentsResponse{
		ProductID: conv.AsString(product["id"]), Bundle: isBundle(product),
		Lists: []types.ProductComponentList{}, PartOf: []types.ProductUse{},
	}
	if s.deps.DB == nil && db.TxFromContext(ctx) == nil {
		return out, nil
	}
	showCost := s.authz == nil || plugincaps.SeesProductCost(ctx, s.authz)
	rows, err := postgres.Querier(ctx, s.deps.DB).Query(ctx, productComponentsSQL,
		crud.Stringify(product["tenant_id"]), conv.AsString(product["company_id"]), out.ProductID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "catalog.components.read_failed", "catalog.service", "query", err)
	}
	var variantID string
	var part types.ProductComponent
	var cost float64
	_, err = pgx.ForEachRow(rows, []any{
		&variantID, &part.ProductID, &part.VariantID, &part.Name, &part.SKU, &part.UnitOfMeasure,
		&part.Quantity, &cost, &part.TracksBatches, &part.TracksSerials, &part.Problem,
	}, func() error {
		if n := len(out.Lists); n == 0 || out.Lists[n-1].VariantID != variantID {
			out.Lists = append(out.Lists, types.ProductComponentList{VariantID: variantID})
		}
		list := &out.Lists[len(out.Lists)-1]
		row := part
		if showCost {
			unit, total := cost, part.Quantity*cost
			if list.UnitCost != nil {
				total += *list.UnitCost
			}
			total = money.Round(total, money.MaxDecimals)
			row.UnitCost, list.UnitCost = &unit, &total
		}
		list.Components = append(list.Components, row)
		return nil
	})
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "catalog.components.read_failed", "catalog.service", "scan", err)
	}
	if out.PartOf, err = s.partOf(ctx, "component_product_id", out.ProductID, false); err != nil {
		return nil, err
	}
	return out, nil
}

// partOf lists the live products that the product (column
// component_product_id) or variant (component_variant_id) is a part of.
func (s *DefaultService) partOf(ctx context.Context, column, id string, bundlesOnly bool) ([]types.ProductUse, error) {
	uses := []types.ProductUse{}
	if s.deps.DB == nil && db.TxFromContext(ctx) == nil {
		return uses, nil
	}
	rows, err := postgres.Querier(ctx, s.deps.DB).Query(ctx, `SELECT DISTINCT p.id, p.name, LOWER(COALESCE(p.product_type, '')) = 'bundle'
		FROM product_components c JOIN products p ON p.id = c.product_id
		WHERE c.`+column+` = $1 AND ($3 = '' OR c.tenant_id::text = $3) AND p.deleted_at IS NULL AND NOT p.archived
			AND (NOT $2 OR LOWER(COALESCE(p.product_type, '')) = 'bundle')
		ORDER BY p.name, p.id LIMIT 50`, id, bundlesOnly, tenant.FromContext(ctx).TenantID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "catalog.components.uses_failed", "catalog.service", "query", err)
	}
	var use types.ProductUse
	if _, err := pgx.ForEachRow(rows, []any{&use.ProductID, &use.Name, &use.Bundle}, func() error {
		uses = append(uses, use)
		return nil
	}); err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "catalog.components.uses_failed", "catalog.service", "scan", err)
	}
	return uses, nil
}

// refuseWhilePart refuses removing the product or variant id while another
// product is made of it.
func (s *DefaultService) refuseWhilePart(ctx context.Context, column, id, what string) error {
	uses, err := s.partOf(ctx, column, id, false)
	if err != nil || len(uses) == 0 {
		return err
	}
	logging.DomainEvent(ctx, "catalog.components.part_in_use", slog.String("part_id", id), slog.Int("uses", len(uses)))
	return apperr.Conflict(fmt.Sprintf("%s is made of this %s; take it out of there first", uses[0].Name, what))
}

// guardPartUse refuses a save that stops a part from leaving stock with the
// products it is in: no stock counted any more, or serial numbers a bundle
// could not name.
func (s *DefaultService) guardPartUse(ctx context.Context, id string, stored, data map[string]any) error {
	next := maps.Clone(stored)
	maps.Copy(next, data)
	if catalogrow.ProductTracksStock(stored) && !catalogrow.ProductTracksStock(next) {
		uses, err := s.partOf(ctx, "component_product_id", id, false)
		if err != nil {
			return err
		}
		if len(uses) > 0 {
			return apperr.Conflict(uses[0].Name + " is made of this product, so its stock must be counted; take it out of there first")
		}
	}
	if turnedOn(stored, next, "track_serial_numbers") {
		return s.refuseSerialPart(ctx, "component_product_id", id)
	}
	return nil
}

func (s *DefaultService) refuseSerialPart(ctx context.Context, column, id string) error {
	uses, err := s.partOf(ctx, column, id, true)
	if err != nil || len(uses) == 0 {
		return err
	}
	return apperr.Conflict(uses[0].Name + " is made of this product, and a bundle cannot name serial numbers; take it out of there first")
}

func turnedOn(stored, next map[string]any, field string) bool {
	return conv.ToBool(next[field]) && !conv.ToBool(stored[field])
}

// refuseMoveOfMadeProduct refuses moving a product to another company while it
// is made of, or a part of, products of this one.
func (s *DefaultService) refuseMoveOfMadeProduct(ctx context.Context, id string) error {
	if s.deps.DB == nil && db.TxFromContext(ctx) == nil {
		return nil
	}
	var linked bool
	if err := postgres.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM product_components WHERE product_id = $1 OR component_product_id = $1)`, id).Scan(&linked); err != nil {
		return fmt.Errorf("look up the product's parts: %w", err)
	}
	if linked {
		return apperr.Conflict("this product is made of, or is a part of, other products of its company and cannot be moved to another company; create it there instead")
	}
	return nil
}
