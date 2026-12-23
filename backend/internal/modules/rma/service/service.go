// Package service holds the rma plugin service layer.
package service

import (
	"context"
	"errors"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Service provides RMA domain validation and lifecycle helpers.
type Service struct {
	deps       pluginkit.ServiceDeps
	authz      plugincaps.AuthorizationPort
	settlement pluginkit.Port[plugincaps.ReturnSettlementPort]
	stock      pluginkit.Port[plugincaps.InventoryPort]
	returned   plugincaps.ReturnedGoodsPort
}

// New constructs the rma service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{
		deps:       deps,
		authz:      pluginkit.AuthorizationFromRegistry(deps.Registry),
		settlement: pluginkit.NewPort(deps.Registry, pluginkit.ReturnSettlementCapability),
		stock:      pluginkit.NewPort(deps.Registry, pluginkit.InventoryStockCapability),
		returned:   pluginkit.ReturnedGoodsFromRegistry(deps.Registry),
	}
}

// salesPort is the sales app, which knows what was bought and gives money back.
func (s *Service) salesPort(ctx context.Context) (plugincaps.ReturnSettlementPort, error) {
	port, err := s.settlement.Resolve(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, apperr.Validation("turn on the Sales app to link and settle return requests")
	}
	return port, err
}

// keepsStock reports whether the inventory app is on for the company.
func (s *Service) keepsStock(ctx context.Context) (bool, error) {
	_, err := s.stock.Resolve(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return false, nil
	}
	return err == nil, err
}
