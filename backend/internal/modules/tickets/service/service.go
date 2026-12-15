// Package service holds the tickets plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides tickets domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the tickets service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
