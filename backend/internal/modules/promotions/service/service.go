package service

import (
	"context"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/promotions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// NewCRUDService returns the generic CRUD service for promotions. Creates are
// validated as complete records; an update is validated against the stored
// row it patches.
func NewCRUDService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor(types.EntityPromotion, "promotions")
	cfg.StatusEvents = map[string]events.Type{
		"active":    events.PromotionLaunched,
		"paused":    events.PromotionPaused,
		"expired":   events.PromotionExpired,
		"cancelled": events.PromotionCancelled,
	}
	cfg.NormalizeCreate = NormalizePromotionCreate
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := NormalizePromotionUpdate(ctx, data); err != nil {
			return err
		}
		if statusOnly(data) {
			// A lifecycle transition; entering active re-validates in the action.
			return nil
		}
		stored, err := deps.CRUD.Get(ctx, types.EntityPromotion, id)
		if err != nil {
			return err
		}
		if stored == nil {
			return apperr.NotFound(types.EntityPromotion, id)
		}
		if st := strings.ToLower(strings.TrimSpace(conv.AsString(stored["status"]))); st == types.StatusExpired || st == types.StatusCancelled {
			return apperr.Validation("an " + st + " promotion cannot be edited")
		}
		merged := maps.Clone(stored)
		maps.Copy(merged, data)
		if err := normalizePromotionFields(merged); err != nil {
			return err
		}
		return validatePromotion(merged)
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

// statusOnly reports whether an update patch changes nothing but the status
// (and server-stamped audit fields).
func statusOnly(data map[string]any) bool {
	for key := range data {
		switch key {
		case "status", "updated_at", "updated_by_id", "version":
		default:
			return false
		}
	}
	return true
}
