package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// purchaseOrderStatuses matches chk_purchase_orders_status. A new order is
// always a draft. approvePurchaseOrder and receiving move the rest.
var purchaseOrderStatuses = []string{
	"draft",
	"submitted",
	"approved",
	"rejected",
	"sent",
	"partially_received",
	"received",
	"cancelled",
	"closed",
}

var purchaseOrderRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "order_number", Message: "purchase order number is required"},
}

// NormalizePurchaseOrderCreate validates a new purchase order header.
func NormalizePurchaseOrderCreate(_ context.Context, data map[string]any) error {
	return normalizePurchaseOrder(data, false)
}

// NormalizePurchaseOrderUpdate validates a purchase order patch (and the
// stored row a lifecycle action transitions).
func NormalizePurchaseOrderUpdate(_ context.Context, data map[string]any) error {
	return normalizePurchaseOrder(data, true)
}

func normalizePurchaseOrder(data map[string]any, isUpdate bool) error {
	if err := entityplugin.RequireTrimmedStrings(data, purchaseOrderRequiredStrings, isUpdate); err != nil {
		return err
	}
	for _, field := range []string{"discount_total", "tax_total"} {
		if err := entityplugin.NormalizeNonNegativeFloat(data, field); err != nil {
			return err
		}
	}
	if raw, ok := data["discount_total"]; ok && raw != nil {
		discount, valid := conv.AsFloat64(raw)
		if !valid || !validate.NumericFitsScale(discount, 10, 4) {
			return apperr.Validation("discount_total supports at most four decimal places and must fit the supported range")
		}
	}
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: purchaseOrderStatuses, Default: "draft", Message: "invalid purchase order status"}, isUpdate); err != nil {
		return err
	}
	if !isUpdate && strings.ToLower(strings.TrimSpace(conv.AsString(data["status"]))) != "draft" {
		return apperr.Validation("a purchase order must be created as a draft")
	}
	return nil
}
