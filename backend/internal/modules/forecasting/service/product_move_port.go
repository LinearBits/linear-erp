package service

import "github.com/LinearBits/linear-erp/internal/platform/plugincaps"

// ProductMovePort is forecasting.product_move: a product's forecast models
// and predictions move with it to another company of its tenant.
type ProductMovePort struct{}

var _ plugincaps.ForecastProductMovePort = ProductMovePort{}

// ProductCompanyMoveSQL implements plugincaps.ForecastProductMovePort.
func (ProductMovePort) ProductCompanyMoveSQL() []string {
	return []string{
		`UPDATE forecast_models SET company_id = $2 WHERE product_id = $1 RETURNING 1`,
		`UPDATE forecast_predictions SET company_id = $2 WHERE product_id = $1 RETURNING 1`,
	}
}
