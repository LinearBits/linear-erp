// Package service holds the ticketing plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides ticketing domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the ticketing service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
