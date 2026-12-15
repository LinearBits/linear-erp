package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// landedCostRecord is one allocation. allocateLandedCosts writes it through
// the repository. A generic save cannot.
type landedCostRecord struct {
	ID             string  `json:"id"`
	GoodsReceiptID string  `json:"goods_receipt_id"`
	TotalCost      float64 `json:"total_cost"`
}

func newLandedCostService(deps pluginkit.ServiceDeps) *crud.BaseService[landedCostRecord] {
	cfg := crud.EntityConfigFor("LandedCost", "inventory")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = rejectLandedCostWrite
	cfg.NormalizeUpdate = func(context.Context, string, map[string]any) error {
		return landedCostWriteForbidden()
	}
	cfg.BeforeDelete = func(context.Context, string) error {
		return landedCostWriteForbidden()
	}
	return crud.NewBaseServiceFromDeps[landedCostRecord](cfg, deps)
}

func rejectLandedCostWrite(context.Context, map[string]any) error {
	return landedCostWriteForbidden()
}

func landedCostWriteForbidden() error {
	return apperr.Forbidden("a landed cost is allocated by allocateLandedCosts and cannot be edited")
}
