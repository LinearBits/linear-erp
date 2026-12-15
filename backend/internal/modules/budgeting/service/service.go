// Package service holds the budgeting plugin service layer.
package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Service provides budgeting domain validation and lifecycle helpers.
type Service struct {
	deps  pluginkit.ServiceDeps
	store budgetStore
}

var _ plugincaps.BudgetingPort = (*Service)(nil)

// New constructs the budgeting service over the database.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps, store: newPostgresBudgetStore(deps)}
}

// Deps returns module wiring dependencies.
func (s *Service) Deps() pluginkit.ServiceDeps {
	return s.deps
}

// newPostgresBudgetStore reads budgets and the ledger from the database and
// open purchase orders through purchasing and the catalog.
func newPostgresBudgetStore(deps pluginkit.ServiceDeps) *postgresBudgetStore {
	store := &postgresBudgetStore{db: deps.DB}
	if deps.Registry != nil {
		store.commitments = pluginkit.NewPort(deps.Registry, pluginkit.PurchasingCommitmentsCapability).Resolve
		store.products = pluginkit.NewPort(deps.Registry, pluginkit.CatalogProductReadsCapability).Resolve
	}
	return store
}
