// Package service holds the bookings plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides bookings domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the bookings service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
