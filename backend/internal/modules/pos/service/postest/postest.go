// Package postest builds POS services for tests outside the service package.
// Only test files import it.
package postest

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/pos/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Deps returns depstest.New(repo) with CRUD-backed core lookups, a USD
// base-currency finance lookup and a promotions port with nothing configured
// registered.
func Deps(repo plugincaps.CRUDPort) pluginkit.ServiceDeps {
	deps := depstest.New(repo)
	authztest.RegisterCoreLookups(deps.Registry, repo)
	deps.Registry.Register(plugincaps.CapFinanceLookup, BaseCurrencyLookup{FinanceLookupPort: plugincaps.NewCRUDFinanceLookup(repo), Code: "USD"})
	deps.Registry.Register(plugincaps.CapSalesPromotions, NoPromotions{})
	deps.Registry.Register(plugincaps.CapFinancePost, &FinancePost{})
	return deps
}

// NewService builds a POS service over the entity mock with CRUD-backed lookups.
func NewService(repo *testutil.MockEntityRepository) service.Service {
	return NewServiceFromDeps(Deps(crud.NewCRUDPort(repo)), NewRepository(repo))
}

// NewServiceFromDeps builds a POS service from pre-wired deps.
func NewServiceFromDeps(deps pluginkit.ServiceDeps, repo types.POSRepository) service.Service {
	return service.NewService(deps, repo)
}

// NewRepository returns the POS repository over the entity mock. It keeps no
// remote approvals.
func NewRepository(repo *testutil.MockEntityRepository) *repomock.Repository {
	return repomock.New(repo)
}

// BaseCurrencyLookup is a finance lookup whose company base currency is Code.
type BaseCurrencyLookup struct {
	plugincaps.FinanceLookupPort
	Code string
}

func (l BaseCurrencyLookup) GetBaseCurrency(context.Context, string) (string, error) {
	return l.Code, nil
}

// NoPromotions is a promotions port with no price lists, promotions or
// coupons configured.
type NoPromotions struct{}

func (NoPromotions) MatchCartPromotions(context.Context, map[string]any) (map[string]any, error) {
	return map[string]any{}, nil
}

func (NoPromotions) ApplyPromotions(context.Context, plugincaps.ApplyPromotionsRequest) (*plugincaps.ApplyPromotionsResponse, error) {
	return &plugincaps.ApplyPromotionsResponse{}, nil
}

func (NoPromotions) ListPriceLists(context.Context, int) ([]map[string]any, error) { return nil, nil }

func (NoPromotions) ListPromotions(context.Context, int) ([]map[string]any, error) { return nil, nil }

func (NoPromotions) ListCoupons(context.Context, int) ([]map[string]any, error) { return nil, nil }

// FinancePost accepts every journal (session floats, drops, variances) and
// keeps it.
type FinancePost struct {
	plugincaps.FinancePostPort
	Entries []plugincaps.JournalEntryRequest
}

// PostJournalEntry records req as posted.
func (p *FinancePost) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	p.Entries = append(p.Entries, req)
	return plugincaps.JournalPostResult{EntryID: req.DedupeKey, Posted: true}, nil
}

// GetAccount reports no mapped account.
func (p *FinancePost) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}
