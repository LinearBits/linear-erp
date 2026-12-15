// Package service holds the forecasting plugin service layer.
package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Service validates forecast models and trains and publishes their demand
// forecasts.
type Service struct {
	deps pluginkit.ServiceDeps
	crud plugincaps.CRUDPort
}

// New constructs the forecasting service.
func New(deps pluginkit.ServiceDeps) *Service {
	s := &Service{deps: deps}
	if deps.Registry != nil {
		s.crud = deps.CRUD
	}
	return s
}
