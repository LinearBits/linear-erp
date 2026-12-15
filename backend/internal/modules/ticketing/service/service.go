// Package service holds the ticketing plugin service layer.
package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// InvoiceCreator saves a finance Invoice through its entity service, so an
// issued invoice is journaled and bills its ticket lines in the same
// transaction.
type InvoiceCreator interface {
	Create(ctx context.Context, data map[string]any) (map[string]any, error)
}

// Service provides ticketing domain validation and orchestration helpers.
type Service struct {
	deps pluginkit.ServiceDeps
	// invoices overrides the registered Invoice service (tests).
	invoices InvoiceCreator
}

// New constructs the ticketing service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}
