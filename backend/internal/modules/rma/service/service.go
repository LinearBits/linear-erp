// Package service holds the rma plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides RMA domain validation and lifecycle helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the rma service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
