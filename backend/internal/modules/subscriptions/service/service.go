// Package service holds the subscriptions plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides subscriptions domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the subscriptions service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
