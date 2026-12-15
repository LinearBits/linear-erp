// Package service holds the memberships plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides memberships domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the memberships service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
