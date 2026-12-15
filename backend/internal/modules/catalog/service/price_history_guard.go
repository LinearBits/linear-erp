package service

import (
	"context"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// priceHistory is the record of a product price change. The product save
// inserts it. A generic write cannot.
type priceHistory struct {
	ID        string  `json:"id"`
	ProductID string  `json:"product_id"`
	Price     float64 `json:"price"`
}

func rejectPriceHistoryCreate(context.Context, map[string]any) error {
	return priceHistoryWriteForbidden()
}

func rejectPriceHistoryUpdate(context.Context, string, map[string]any) error {
	return priceHistoryWriteForbidden()
}

func rejectPriceHistoryDelete(context.Context, string) error {
	return priceHistoryWriteForbidden()
}

func priceHistoryWriteForbidden() error {
	return apperr.Forbidden("a price change is recorded by the product save and cannot be edited")
}
