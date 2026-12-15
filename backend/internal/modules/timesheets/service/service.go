// Package service holds the timesheets plugin service layer.
package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides timesheets domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the timesheets service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
