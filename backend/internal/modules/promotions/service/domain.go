package service

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// Service provides the promotion lifecycle actions.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the promotions lifecycle service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
