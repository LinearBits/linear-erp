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
// A product's own on-hand (product_lvl) is added up once and joined: summing
// it per product in a subquery read every stock row of the company again for
// each product.
//
// branchesArg, when positive, is a text[] parameter of warehouses: only their
// stock counts, and only the products they stock. NULL there is every
// warehouse.
func LowStockItemsCTE(itemsArg, branchesArg int) string {
	inBranches, stockedThere := "", ""
	if branchesArg > 0 {
		branches := `$` + strconv.Itoa(branchesArg) + `::text[]`
		inBranches = `
			AND (` + branches + ` IS NULL OR warehouse_id = ANY(` + branches + `))`
		stockedThere = `
		WHERE ` + branches + ` IS NULL OR EXISTS (SELECT 1 FROM lvl WHERE lvl.product_id = t.product_id)`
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
			NULLIF(NULLIF(threshold, '')::numeric, 0) AS threshold
		FROM jsonb_to_recordset($` + strconv.Itoa(itemsArg) + `::jsonb)
			AS t(product_id text, variant_id text, name text, variant_name text, sku text, threshold text)` + stockedThere + `
	),
	items AS (
		SELECT s.product_id, s.variant_id, s.name,
			CASE WHEN s.variant_id IS NOT NULL THEN s.variant_name END AS variant_name,
			COALESCE(s.sku, '') AS sku,
			COALESCE(CASE WHEN s.variant_id IS NULL THEN pl.qty ELSE l.qty END, 0) AS on_hand,
			COALESCE(s.threshold, (SELECT threshold FROM company_level)) AS threshold
		FROM stocked s
		LEFT JOIN product_lvl pl ON s.variant_id IS NULL AND pl.product_id = s.product_id
		LEFT JOIN lvl l ON l.product_id = s.product_id AND l.product_variant_id = s.variant_id
	)`
}

// LowStockProductsCTE adds low_products to LowStockItemsCTE: one row per
// product with at least one item at or below its threshold, carrying its
// lowest item (variant_id, variant_name, sku, on_hand, threshold) and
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
		SELECT DISTINCT ON (product_id) product_id, variant_id, name, variant_name, sku, on_hand, threshold,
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
