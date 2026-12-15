// Package service holds the events plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides events domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the events service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}

// Deps returns module wiring dependencies.
func (s *Service) Deps() pluginkit.ServiceDeps {
	return s.deps
}
