package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const EntityPromotion = "Promotion"

// Promotion types the sales promotion engine computes.
const (
	TypePercentage     = "percentage"
	TypeFixedAmount    = "fixed_amount"
	TypeBuyXGetY       = "buy_x_get_y"
	TypeTieredDiscount = "tiered_discount"
)

// PromotionTypes lists every valid promotions.promotion_type. Buy one get one
// is buy_x_get_y with buy_quantity 1 and get_quantity 1.
var PromotionTypes = []string{TypePercentage, TypeFixedAmount, TypeBuyXGetY, TypeTieredDiscount}

// Lifecycle statuses. Only launch/pause/resume/expire/cancel move a promotion
// out of draft; only an active promotion applies to a sale.
const (
	StatusDraft     = "draft"
	StatusActive    = "active"
	StatusPaused    = "paused"
	StatusExpired   = "expired"
	StatusCancelled = "cancelled"
)

var PromotionStatuses = []string{StatusDraft, StatusActive, StatusPaused, StatusExpired, StatusCancelled}

// Targeting: which cart lines a promotion discounts.
const (
	AppliesToAll        = "all"
	AppliesToProducts   = "products"
	AppliesToCategories = "categories"
)

var AppliesToValues = []string{AppliesToAll, AppliesToProducts, AppliesToCategories}

// PluginSpec returns the promotions entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "promotions",
		Title:            "Promotions Engine",
		Description:      "Promotions that discount sales at the till",
		CatalogStatus:    "production",
		MountAtRoot:      true,
		EnabledByDefault: true,
		Provides:         []pluginkit.Capability{pluginkit.Capability(plugincaps.CapPromotionsLookup)},
		Entities: []entityplugin.EntitySpec{
			{
				Name:                EntityPromotion,
				Table:               "promotions",
				RequiredFields:      []string{"name", "promotion_type"},
				PolicyFlags:         pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable,
				AllowedFilterFields: []string{"status", "promotion_type", "applies_to", "starts_at", "ends_at"},
				AllowedSortFields:   []string{"priority", "starts_at", "ends_at"},
				AllowedStatuses:     PromotionStatuses,
				DefaultStatus:       StatusDraft,
				Transitions: []pluginkit.StatusTransition{
					{From: StatusDraft, To: StatusActive},
					{From: StatusActive, To: StatusPaused},
					{From: StatusPaused, To: StatusActive},
					{From: StatusActive, To: StatusExpired},
					{From: StatusPaused, To: StatusExpired},
					{From: StatusDraft, To: StatusCancelled},
					{From: StatusActive, To: StatusCancelled},
					{From: StatusPaused, To: StatusCancelled},
				},
			},
		},
		Functions: []string{
			"launchPromotion",
			"pausePromotion",
			"resumePromotion",
			"expirePromotion",
			"cancelPromotion",
		},
	}
}
