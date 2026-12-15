// Package service holds the b2b plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides b2b domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the b2b service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
