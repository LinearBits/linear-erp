// Package service holds the payroll plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides payroll domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the payroll service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
