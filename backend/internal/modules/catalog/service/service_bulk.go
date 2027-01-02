package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// bulkUpdateServerManagedFields are never taken from a bulk patch: archiving
// goes through the entity archive/restore actions. company_id stays writable:
// the product list moves products here.
var bulkUpdateServerManagedFields = []string{
	"id", "tenant_id", "created_at", "created_by", "created_by_id",
	"updated_by", "updated_by_id", "deleted_at", "version",
	"archived", "archived_at", "archived_by_id", "archive_reason",
}

const maxVariantsPerCompanyMove = 10000

// BulkUpdateProducts applies each row in its own transaction, so a row the
// database refuses is reported in Errors and the other rows still apply (one
// shared transaction was aborted by the first failed statement).
func (s *DefaultService) BulkUpdateProducts(
	ctx context.Context,
	rows []types.BulkProductUpdateRow,
) (*types.BulkUpdateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.BulkUpdateProducts")
	defer span.End()

	// Every target company is checked before anything is written.
	for _, u := range rows {
		if u.ID == "" || u.Data == nil {
			continue
		}
		if companyID := crud.Stringify(u.Data["company_id"]); companyID != "" {
			if err := s.requireCompanyAccess(ctx, companyID); err != nil {
				return nil, err
			}
		}
	}
	var updated int
	var itemErrors []string
	for _, u := range rows {
		if u.ID == "" {
			continue
		}
		if u.Data == nil {
			itemErrors = append(itemErrors, fmt.Sprintf("product %s: data is required", u.ID))
			continue
		}
		u.Data = maps.Clone(u.Data)
		for _, field := range bulkUpdateServerManagedFields {
			delete(u.Data, field)
		}
		if err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
			return s.bulkUpdateProduct(txCtx, u)
		}); err != nil {
			// The reason as the user reads it, without the transaction wrapper.
			reason := err.Error()
			var appErr *apperr.AppError
			if errors.As(err, &appErr) && appErr.Message != "" {
				reason = appErr.Message
			}
			itemErrors = append(itemErrors, fmt.Sprintf("product %s: %s", u.ID, reason))
			logging.InfraEvent(
				ctx, slog.LevelWarn, "catalog.bulk_update.item_failed",
				slog.String("product_id", u.ID),
				logging.ErrorAttr(err),
			)
			continue
		}
		updated++
	}

	return &types.BulkUpdateResponse{
		Success: len(rows) == 0 || updated == len(rows),
		Updated: updated,
		Total:   len(rows),
		Errors:  itemErrors,
	}, nil
}

// moveProductCompany moves an unstocked, unused product to another company of
// its tenant in one statement: the product row with its variants, barcodes,
// price history and attributes, and the rows other modules keep for it
// (participants, as data-modifying CTEs over their own tables). They
// reference each other by company, so the database only accepts them moving
// together. What belongs to the old company (its category, brand, supplier
// and price list) is cleared. The company it leaves hears of the move; was is
// the product as that company last heard of it. It reports false without a
// database transaction (unit tests), where the caller writes the rows one by
// one.
func moveProductCompany(ctx context.Context, was map[string]any, companyID string, participants []string) (bool, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return false, nil
	}
	productID := crud.Stringify(was["id"])
	// Rows other suites keep for the product or its variants by company
	// (stock, batches, serials, purchase lines) used to make the database
	// refuse the move; with those keys decoupled (refguard) they are checked
	// after it, the way the keys were.
	before, err := productKeyRows(ctx, tx, productID)
	if err != nil {
		return false, err
	}
	var moved int
	err = tx.QueryRow(ctx, productCompanyMoveSQL(participants), productID, companyID).Scan(&moved)
	if err == nil && moved > 0 {
		for _, r := range before {
			after := maps.Clone(r.row)
			after["company_id"] = companyID
			if keyErr := refguard.Default().CheckKeyUpdate(ctx, tx, r.table, r.row, after); keyErr != nil {
				var appErr *apperr.AppError
				if errors.As(keyErr, &appErr) && appErr.Code == apperr.CodeConflict {
					return false, apperr.Conflict("this product has records in its company that cannot move with it and cannot be moved to another company; create it there instead")
				}
				return false, keyErr
			}
		}
	}
	if err != nil {
		// A SKU or barcode the other company already uses, in its own words.
		if mapped := apperr.NormalizeDBError(err); mapped != nil {
			// A foreign key refused the move: rows of a module with no
			// participant here still reference the product by its old company,
			// or a row that moves with it points at something only the old
			// company has (a forecast's warehouse). The generic messages speak
			// of deleting or of a missing record; this is a move.
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				mapped.Message = "this product has records in its company that cannot move with it and cannot be moved to another company; create it there instead"
			}
			return false, mapped
		}
		return false, fmt.Errorf("move product to company: %w", err)
	}
	if moved == 0 {
		return false, apperr.NotFound("Product", productID)
	}
	ctx = tenant.WithRowScope(ctx, was)
	for _, r := range before {
		id, from, changed := crud.Stringify(r.row["id"]), r.row, map[string]any{"company_id": companyID}
		if r.table == "products" {
			from, changed = was, rulehooks.WithFields(r.row, movedProduct(companyID))
		}
		if err := crud.PublishUpdated(ctx, movedRecords[r.table], id, from, changed); err != nil {
			return false, err
		}
	}
	return true, nil
}

// movedProduct is what a move to another company writes on the product.
func movedProduct(companyID string) map[string]any {
	return map[string]any{
		"company_id": companyID, "category_id": nil, "category_ids": []any{}, "brand_id": nil,
		"supplier_id": nil, "default_price_list_id": nil,
	}
}

func (s *DefaultService) validateProductMoveUniqueness(
	ctx context.Context,
	locked map[string]any,
	patch map[string]any,
	newCompanyID string,
) error {
	productID := crud.Stringify(locked["id"])
	merged := maps.Clone(locked)
	if merged == nil {
		merged = map[string]any{}
	}
	maps.Copy(merged, patch)
	merged["company_id"] = newCompanyID
	targetScope := tenant.FromContext(ctx)
	targetScope.CompanyID = newCompanyID
	targetCtx := tenant.WithScope(ctx, targetScope)
	if err := s.rejectDuplicateFields(targetCtx, "Product", productID, merged, productUniqueFields); err != nil {
		return err
	}
	if err := s.requireUniqueSKU(targetCtx, "Product", productID, map[string]any{"company_id": newCompanyID, "sku": merged["sku"]}); err != nil {
		return err
	}
	if err := s.requireUniqueBarcodes(targetCtx, "Product", productID, newCompanyID, merged); err != nil {
		return err
	}
	variants, err := pagination.ScanCapped(maxVariantsPerCompanyMove+1, func(limit, offset int32) ([]map[string]any, error) {
		page, _, listErr := s.repo.List(ctx, "ProductVariant", pagination.SkipTotal(map[string]any{"product_id": productID}), limit, offset)
		return page, listErr
	})
	if err != nil {
		return err
	}
	for _, v := range variants {
		vid := crud.Stringify(v["id"])
		if vid == "" {
			continue
		}
		if err := s.requireUniqueSKU(targetCtx, "ProductVariant", vid, map[string]any{"company_id": newCompanyID, "sku": v["sku"]}); err != nil {
			return err
		}
	}
	return nil
}

// askAboutMove puts a move to the rule on changed products of the company that
// product leaves. The rule can refuse it; what it would fill in belongs to
// that company.
func askAboutMove(ctx context.Context, was, product map[string]any, companyID string) error {
	ctx = tenant.WithRowScope(ctx, was)
	rules, hook := crud.DefaultRegistry().Rules(), rulehooks.Record("Product", rulehooks.Update)
	if live, err := rules.Has(ctx, hook); err != nil || !live {
		return err
	}
	moved := rulehooks.WithFields(product, movedProduct(companyID))
	_, err := rules.Ask(ctx, hook, rulehooks.Subject{
		Record: moved, Before: was, Changed: entitypolicy.ChangedFields(was, moved, slices.Sorted(maps.Keys(moved))),
	})
	return err
}

// movedRecords are the records that move with a product, by table.
var movedRecords = map[string]string{
	"products": "Product", "product_variants": "ProductVariant", "product_attributes": "ProductAttribute",
}

type productKeyRow struct {
	table string
	row   map[string]any
}

// productKeyRows reads the product, its variants and its attributes as they
// are before a company move.
func productKeyRows(ctx context.Context, tx pgx.Tx, productID string) ([]productKeyRow, error) {
	rows, err := tx.Query(ctx, `
		SELECT 'products', row_to_json(p.*) FROM products p WHERE p.id = $1
		UNION ALL
		SELECT 'product_variants', row_to_json(v.*) FROM product_variants v WHERE v.product_id = $1
		UNION ALL
		SELECT 'product_attributes', row_to_json(a.*) FROM product_attributes a WHERE a.product_id = $1`, productID)
	if err != nil {
		return nil, fmt.Errorf("read product %s before the move: %w", productID, err)
	}
	defer rows.Close()
	var out []productKeyRow
	for rows.Next() {
		var table string
		var raw []byte
		if err := rows.Scan(&table, &raw); err != nil {
			return nil, err
		}
		var row map[string]any
		if err := json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		out = append(out, productKeyRow{table: table, row: row})
	}
	return out, rows.Err()
}

// productCompanyMoveSQL is the one statement that moves product $1 to company
// $2 with its catalog rows and each participant's.
func productCompanyMoveSQL(participants []string) string {
	var b strings.Builder
	b.WriteString(`
		WITH p AS (
			UPDATE products SET company_id = $2, category_id = NULL, category_ids = '[]'::jsonb, brand_id = NULL,
				supplier_id = NULL, default_price_list_id = NULL, updated_at = now()
			WHERE id = $1 RETURNING tenant_id
		), v AS (
			UPDATE product_variants SET company_id = $2, updated_at = now() WHERE product_id = $1 RETURNING 1
		), b AS (
			UPDATE product_barcodes SET company_id = $2 WHERE product_id = $1 RETURNING 1
		), h AS (
			UPDATE price_histories SET company_id = $2 WHERE product_id = $1 RETURNING 1
		), a AS (
			UPDATE product_attributes SET company_id = $2 WHERE product_id = $1 RETURNING 1
		)`)
	n := 0
	for _, stmt := range participants {
		if stmt = strings.TrimSpace(stmt); stmt == "" {
			continue
		}
		n++
		fmt.Fprintf(&b, `, m%d AS (
			%s
		)`, n, stmt)
	}
	b.WriteString(`
		SELECT (SELECT count(*) FROM p)`)
	return b.String()
}

// productMoveParticipants are the statements the forecasting module runs to
// carry its rows along with a product; none when forecasting is not built
// into this process. They are read from the registry, not resolved: Resolve
// applies the per-tenant enablement gate, and a tenant that turned
// forecasting off keeps its forecast rows. Left out, they would make the
// database refuse the move (coupled layout) or stay behind in the old
// company (suite schemas, where the cross-suite keys are dropped).
func (s *DefaultService) productMoveParticipants(ctx context.Context) ([]string, error) {
	if s.deps.Registry == nil {
		return nil, nil
	}
	capability := string(pluginkit.ForecastProductMoveCapability)
	svc, err := s.deps.Registry.Get(ctx, capability)
	if errors.Is(err, pluginkit.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("capability %q: %w", capability, err)
	}
	forecasts, ok := svc.(plugincaps.ForecastProductMovePort)
	if !ok {
		return nil, apperr.Internal(fmt.Sprintf("capability %q is %T, not a product move port", capability, svc), nil)
	}
	return forecasts.ProductCompanyMoveSQL(), nil
}

// bulkUpdateProduct writes one row; a move to another company clears what
// belongs to the old one and moves its variants, barcodes and price history
// with it.
func (s *DefaultService) bulkUpdateProduct(
	ctx context.Context,
	u types.BulkProductUpdateRow,
) error {
	if err := s.requireWritable(ctx, "Product", u.Data, plugincaps.ActionEdit); err != nil {
		return err
	}
	locked, _, err := s.repo.ListForUpdate(ctx, "Product", pagination.SkipTotal(map[string]any{"id": u.ID, "include_archived": true}), 1, 0)
	if err != nil {
		return err
	}
	if len(locked) == 0 || !s.inDataScope(ctx, "Product", locked[0]) {
		return apperr.NotFound("Product", u.ID)
	}
	newCompanyID := crud.Stringify(u.Data["company_id"])
	moving := false
	if newCompanyID != "" {
		if cur := crud.Stringify(locked[0]["company_id"]); cur != "" && cur != newCompanyID {
			// Its stock levels, moves, sales and purchases stay in the old
			// company: a stocked or used product is not moved.
			// The guards speak of removing and deleting; this is a move.
			if err := s.refuseWhileStocked(ctx, "product_id", u.ID, "product"); err != nil {
				if apperr.IsConflict(err) {
					return apperr.Conflict("this product still has stock on hand in its company; adjust or transfer it to zero before moving it to another company")
				}
				return err
			}
			if err := s.refuseWhileUsed(ctx, "product_id", u.ID, "product"); err != nil {
				if apperr.IsConflict(err) {
					return apperr.Conflict("this product is on sales, purchases or stock records of its company and cannot be moved to another company; create it there instead")
				}
				return err
			}
			if err := s.refuseMoveOfMadeProduct(ctx, u.ID); err != nil {
				return err
			}
			u.Data["category_id"] = nil
			u.Data["category_ids"] = []byte("[]")
			moving = true
		}
	}
	if moving {
		if err := s.validateProductMoveUniqueness(ctx, locked[0], u.Data, newCompanyID); err != nil {
			return err
		}
		participants, err := s.productMoveParticipants(ctx)
		if err != nil {
			return err
		}
		// The rest of the patch is an ordinary update, made while the product
		// is still in the caller's company (after the move, the caller's
		// scope no longer finds it). Rules are asked, and workflows told, about
		// the whole change once.
		if db.TxFromContext(ctx) != nil {
			rest := maps.Clone(u.Data)
			for field := range movedProduct(newCompanyID) {
				delete(rest, field)
			}
			product := locked[0]
			if len(rest) > 0 {
				rest["updated_at"] = time.Now()
				if product, err = s.Update(crud.WithOwnRecordEvent(ctx), u.ID, rest); err != nil {
					return err
				}
			}
			if err := askAboutMove(ctx, locked[0], product, newCompanyID); err != nil {
				return err
			}
		}
		moved, err := moveProductCompany(ctx, locked[0], newCompanyID, participants)
		if err != nil {
			return err
		}
		if moved {
			// The product, its variants, barcodes and price history are in
			// the new company.
			return nil
		}
	}
	var variants []map[string]any
	if moving {
		filters := pagination.SkipTotal(map[string]any{"product_id": u.ID})
		var err error
		variants, err = pagination.ScanCapped(maxVariantsPerCompanyMove+1, func(limit, offset int32) ([]map[string]any, error) {
			page, _, err := s.repo.List(ctx, "ProductVariant", filters, limit, offset)
			return page, err
		})
		if err != nil {
			return err
		}
		if len(variants) > maxVariantsPerCompanyMove {
			return apperr.Validation("product has too many variants to move in one update")
		}
	}
	now := time.Now()
	u.Data["updated_at"] = now
	saved, err := s.Update(ctx, u.ID, u.Data)
	if err != nil {
		return err
	}
	if !s.inDataScope(ctx, "Product", saved) {
		return apperr.Forbidden("the product would fall outside your data scope")
	}
	for _, v := range variants {
		if vid := crud.Stringify(v["id"]); vid != "" {
			if _, err := s.variants.Update(ctx, vid, map[string]any{"company_id": newCompanyID, "updated_at": now}); err != nil {
				return err
			}
		}
	}
	return nil
}
