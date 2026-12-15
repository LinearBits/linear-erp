// Package service holds the support plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides support domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the support service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
