// Package service holds the reservations plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides reservations domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the reservations service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
