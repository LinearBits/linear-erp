// Package service holds the vendors plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides vendor domain validation and lifecycle helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the vendors service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
