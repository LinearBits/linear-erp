package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func testPricingEngine(repo plugincaps.CRUDPort) *PricingEngine {
	return NewPricingEngine(
		repo,
		plugincaps.NewCRUDCustomerLookup(repo),
		plugincaps.NewCRUDCatalogLookup(repo),
	)
}
