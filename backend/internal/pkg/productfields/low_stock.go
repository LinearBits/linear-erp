package productfields

import "strconv"

// LowStockItemsCTE defines items: the company's sellable stock items ($1
// tenant, $2 company) with their on-hand and reorder threshold; an item is
// low when LowStockItemCondition holds. The low-stock figures count products
// (LowStockProductsCTE); the low stock page's variant view lists the items.
//
// The items are catalog's (catalog.stock_facts StockedItems): parameter
// itemsArg is them as a jsonb array of objects with product_id, variant_id
// ("" for a product without active variants), name, variant_name, sku and
// threshold (exact decimal text, "0" when the item has none of its own). Only
// stock_levels and the company's settings are read here; the catalog tables
// stay with catalog, in whatever schema its suite lives in.
//
// On-hand is summed over warehouses: a variant's own stock rows, or for a
// product item every stock row of the product. An item without a threshold of
// its own falls back to the company's low-stock level (inventory setting
// low_stock_threshold, 0 when unset or unreadable); an item without a
// positive threshold is never low.
//
// A warehouse can have a level of its own for an item
// (product_warehouse_settings; a variant's row before its product's). An item
// is then also low when that warehouse is at or below its level, however much
// the others hold: on_hand and threshold are that warehouse's, named by
// warehouse_id, which is NULL when it is the total that is low. Of several
// low warehouses the shortest one speaks for the item.
//
// An item's object may carry warehouse_levels, an object of level by
// warehouse: what the company's own reorder rule made of the levels stored
// there. A negative level, the item's or a warehouse's, is never low.
//
// A product's own on-hand (product_lvl) is added up once and joined: summing
// it per product in a subquery read every stock row of the company again for
// each product.
//
// branchesArg, when positive, is a text[] parameter of warehouses: only their
// stock counts, only the products they stock or have a level for, and where one
// of them has a level of its own that decides, not the item's level for the
// whole company. NULL is every warehouse.
func LowStockItemsCTE(itemsArg, branchesArg int) string {
	inBranches, stockedThere, ruledBranches := "", "", ""
	itemLevel := `COALESCE(s.threshold, (SELECT threshold FROM company_level))`
	if branchesArg > 0 {
		branches := `$` + strconv.Itoa(branchesArg) + `::text[]`
		inBranches = `
			AND (` + branches + ` IS NULL OR warehouse_id = ANY(` + branches + `))`
		ruledBranches = `
				AND (` + branches + ` IS NULL OR w.warehouse_id = ANY(` + branches + `))`
		itemLevel = `CASE WHEN ` + branches + ` IS NOT NULL AND EXISTS (
				SELECT 1 FROM warehouse_levels r WHERE r.item_key = s.product_id || '|' || COALESCE(s.variant_id, '')
			) THEN 0 ELSE ` + itemLevel + ` END`
		stockedThere = `
		WHERE ` + branches + ` IS NULL OR EXISTS (SELECT 1 FROM lvl WHERE lvl.product_id = t.product_id)
			OR EXISTS (SELECT 1 FROM product_warehouse_settings kept WHERE kept.tenant_id = $1 AND kept.company_id = $2
				AND kept.product_id = t.product_id AND kept.warehouse_id = ANY(` + branches + `) AND kept.reorder_level > 0)`
	}
	return `
	WITH company_level AS (
		SELECT COALESCE((
			SELECT CASE WHEN v ~ '^[0-9]{1,9}(\.[0-9]{1,4})?$' THEN v::numeric END
			FROM (
				SELECT btrim(setting_value #>> '{}', ' "') AS v FROM system_settings
				WHERE tenant_id = $1 AND company_id = $2 AND category = 'inventory'
					AND setting_key = '` + CompanyLowStockSettingKey + `' AND deleted_at IS NULL
				LIMIT 1
			) saved
		), 0) AS threshold
	),
	lvl AS (
		SELECT product_id, product_variant_id, SUM(COALESCE(quantity_on_hand, 0)) AS qty
		FROM stock_levels
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL` + inBranches + `
		GROUP BY product_id, product_variant_id
	),
	product_lvl AS (
		SELECT product_id, SUM(qty) AS qty FROM lvl GROUP BY product_id
	),
	stocked AS (
		SELECT product_id, NULLIF(variant_id, '') AS variant_id, name, variant_name, sku,
			NULLIF(NULLIF(threshold, '')::numeric, 0) AS threshold, warehouse_levels AS ruled_levels
		FROM jsonb_to_recordset($` + strconv.Itoa(itemsArg) + `::jsonb)
			AS t(product_id text, variant_id text, name text, variant_name text, sku text, threshold text, warehouse_levels jsonb)` + stockedThere + `
	),` + warehouseLevelsCTE(ruledBranches) + `,
	totals AS (
		SELECT s.product_id, s.variant_id, s.name,
			CASE WHEN s.variant_id IS NOT NULL THEN s.variant_name END AS variant_name,
			COALESCE(s.sku, '') AS sku,
			COALESCE(CASE WHEN s.variant_id IS NULL THEN pl.qty ELSE l.qty END, 0) AS on_hand,
			` + itemLevel + ` AS threshold
		FROM stocked s
		LEFT JOIN product_lvl pl ON s.variant_id IS NULL AND pl.product_id = s.product_id
		LEFT JOIN lvl l ON l.product_id = s.product_id AND l.product_variant_id = s.variant_id
	),
	shortest AS (
		SELECT DISTINCT ON (item_key) item_key, warehouse_id, on_hand, threshold
		FROM warehouse_levels
		WHERE ` + LowStockItemCondition + `
		ORDER BY item_key, on_hand - threshold ASC, warehouse_id ASC
	),
	items AS (
		SELECT t.product_id, t.variant_id, t.name, t.variant_name, t.sku,
			CASE WHEN b.item_key IS NULL OR total_low.yes THEN t.on_hand ELSE b.on_hand END AS on_hand,
			CASE WHEN b.item_key IS NULL OR total_low.yes THEN t.threshold ELSE b.threshold END AS threshold,
			CASE WHEN NOT total_low.yes THEN b.warehouse_id END AS warehouse_id
		FROM totals t
		CROSS JOIN LATERAL (SELECT (t.threshold > 0 AND t.on_hand <= t.threshold) AS yes) total_low
		LEFT JOIN shortest b ON b.item_key = t.product_id || '|' || COALESCE(t.variant_id, '')
	)`
}

// warehouseLevelsCTE defines warehouse_levels: every stocked item with a level
// of its own in a working warehouse, and what that warehouse holds of it.
func warehouseLevelsCTE(ruledBranches string) string {
	return `
	warehouse_levels AS (
		SELECT r.item_key, r.product_id, r.variant_id, r.warehouse_id, r.threshold, r.max_stock,
			COALESCE((
				SELECT SUM(COALESCE(sl.quantity_on_hand, 0)) FROM stock_levels sl
				WHERE sl.tenant_id = $1 AND sl.company_id = $2 AND sl.product_id = r.product_id AND sl.deleted_at IS NULL
					AND sl.warehouse_id = r.warehouse_id AND (r.variant_id IS NULL OR sl.product_variant_id = r.variant_id)
			), 0) AS on_hand
		FROM (
			SELECT DISTINCT ON (s.product_id, s.variant_id, w.warehouse_id)
				s.product_id || '|' || COALESCE(s.variant_id, '') AS item_key, s.product_id, s.variant_id, w.warehouse_id,
				COALESCE((s.ruled_levels ->> w.warehouse_id)::numeric, w.reorder_level) AS threshold, w.max_stock_level AS max_stock
			FROM product_warehouse_settings w
			JOIN warehouses wh ON wh.id = w.warehouse_id AND wh.tenant_id = w.tenant_id AND wh.deleted_at IS NULL
				AND COALESCE(wh.is_active, true) AND NOT COALESCE(wh.archived, false)
			JOIN stocked s ON s.product_id = w.product_id AND (w.product_variant_id IS NULL OR w.product_variant_id = s.variant_id)
			WHERE w.tenant_id = $1 AND w.company_id = $2 AND w.reorder_level IS NOT NULL` + ruledBranches + `
			ORDER BY s.product_id, s.variant_id, w.warehouse_id, w.product_variant_id NULLS LAST
		) r
	)`
}

// LowStockProductsCTE adds low_products to LowStockItemsCTE: one row per
// product with at least one item at or below its threshold, carrying its
// lowest item (variant_id, variant_name, sku, on_hand, threshold, warehouse_id) and
// low_items, how many of its items are low. Its row count is the low-stock
// figure every screen shows (dashboard, reports, inventory hub, the low stock
// page), so a click on the figure lands on a list of the same length.
func LowStockProductsCTE(itemsArg int) string {
	return LowStockProductsInCTE(itemsArg, 0)
}

// LowStockProductsInCTE is LowStockProductsCTE over the warehouses in
// parameter branchesArg (see LowStockItemsCTE).
func LowStockProductsInCTE(itemsArg, branchesArg int) string {
	return LowStockItemsCTE(itemsArg, branchesArg) + `,
	low_products AS (
		SELECT DISTINCT ON (product_id) product_id, variant_id, name, variant_name, sku, on_hand, threshold, warehouse_id,
			COUNT(*) OVER (PARTITION BY product_id) AS low_items
		FROM items
		WHERE ` + LowStockItemCondition + `
		ORDER BY product_id, on_hand ASC, variant_name ASC NULLS FIRST, variant_id ASC NULLS FIRST
	)`
}

// CompanyLowStockSettingKey is the inventory setting with the company's
// low-stock level (inventorysettings.KeyDefaultReorderLevel).
const CompanyLowStockSettingKey = "low_stock_threshold"

// LowStockItemCondition is true for an item of LowStockItemsCTE at or below a
// positive threshold.
const LowStockItemCondition = `threshold > 0 AND on_hand <= threshold`
