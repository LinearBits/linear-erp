package plugincaps

// ---------------------------------------------------------------------------
// forecasting.product_move
// ---------------------------------------------------------------------------

// CapForecastProductMove lets the forecasting module carry its rows along
// when the catalog moves a product to another company of its tenant.
const CapForecastProductMove = "forecasting.product_move"

// ForecastProductMovePort is provided by the forecasting module (owner of
// forecast_models and forecast_predictions).
type ForecastProductMovePort interface {
	// ProductCompanyMoveSQL returns data-modifying statements over the
	// module's own tables, each "UPDATE ... WHERE product_id = $1 RETURNING
	// 1" setting company_id = $2. The catalog runs them as CTEs of the one
	// statement that moves the product: the rows reference the product by
	// (tenant, company, product) with foreign keys checked at the end of that
	// statement, so they cannot move in a statement of their own.
	ProductCompanyMoveSQL() []string
}
