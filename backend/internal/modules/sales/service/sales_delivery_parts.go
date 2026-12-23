package service

import (
	"context"
	"errors"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// GetSalesDeliveryPartsRequest names the delivery.
type GetSalesDeliveryPartsRequest struct {
	DeliveryID string `json:"delivery_id"`
}

// SalesDeliveryParts are the parts to pick for the bundles of a delivery.
type SalesDeliveryParts struct {
	DeliveryID string                         `json:"delivery_id"`
	Parts      []plugincaps.SalesDeliveryPart `json:"parts"`
}

// GetSalesDeliveryParts reads what the bundles on a delivery are made of. It
// has none when the company does not keep stock.
func (s *DefaultService) GetSalesDeliveryParts(ctx context.Context, req GetSalesDeliveryPartsRequest) (*SalesDeliveryParts, error) {
	id := strings.TrimSpace(req.DeliveryID)
	if id == "" {
		return nil, apperr.Validation("delivery_id is required")
	}
	delivery, err := s.Repo().Get(ctx, entitySalesDelivery, id)
	if err != nil {
		return nil, err
	}
	if delivery == nil || (s.auth != nil && !s.auth.PassesDataScope(ctx, entitySalesDelivery, delivery)) {
		return nil, apperr.NotFound(entitySalesDelivery, id)
	}
	out := &SalesDeliveryParts{DeliveryID: id, Parts: []plugincaps.SalesDeliveryPart{}}
	port, err := s.salesOrderStock(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	parts, err := port.SalesDeliveryParts(ctx, delivery)
	if err != nil {
		return nil, err
	}
	out.Parts = append(out.Parts, parts...)
	return out, nil
}
