package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// POSTestDeps is depstest.New(repo) with CRUD-backed catalog, HR and customer
// lookups, the real authorizer, a USD base-currency finance lookup and a
// finance post port that records journals: enough for getPosInitData and the
// session flows without booting the provider plugins.
func POSTestDeps(repo plugincaps.CRUDPort) pluginkit.ServiceDeps {
	deps := depstest.New(repo)
	authztest.RegisterCoreLookups(deps.Registry, repo)
	deps.Registry.Register(plugincaps.CapFinanceLookup, TestBaseCurrencyLookup{FinanceLookupPort: plugincaps.NewCRUDFinanceLookup(repo), Code: "USD"})
	deps.Registry.Register(plugincaps.CapFinancePost, &recordingFinancePost{})
	return deps
}

// recordingFinancePost accepts every journal and keeps it.
type recordingFinancePost struct {
	plugincaps.FinancePostPort
	entries []plugincaps.JournalEntryRequest
}

func (p *recordingFinancePost) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	p.entries = append(p.entries, req)
	return plugincaps.JournalPostResult{EntryID: req.DedupeKey, Posted: true}, nil
}

func (p *recordingFinancePost) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

// recordedJournals is the finance post fake registered on svc's registry.
func recordedJournals(t *testing.T, svc *DefaultService) *recordingFinancePost {
	t.Helper()
	port, err := pluginkit.ResolveCapability(context.Background(), svc.deps.Registry, pluginkit.FinancePostCapability)
	if err != nil {
		t.Fatalf("resolve finance post: %v", err)
	}
	return port.(*recordingFinancePost)
}

// newPOSTestService builds a POS service over the entity mock: its CRUD port
// and its POS repository.
func newPOSTestService(repo *testutil.MockEntityRepository) Service {
	return NewService(POSTestDeps(crud.NewCRUDPort(repo)), testPOSRepo(repo))
}

// overridePort replaces the port registered under capability.
func overridePort(reg pluginkit.ServiceRegistry, capability string, port any) {
	reg.Deregister(capability)
	reg.Register(capability, port)
}

// testPOSRepo is the POS repository over the entity mock. It keeps no remote
// approvals.
func testPOSRepo(repo *testutil.MockEntityRepository) types.POSRepository {
	return repomock.New(repo)
}

// TestBaseCurrencyLookup is a finance lookup for tests whose only answer is
// the company base currency.
type TestBaseCurrencyLookup struct {
	plugincaps.FinanceLookupPort
	Code string
}

func (l TestBaseCurrencyLookup) GetBaseCurrency(context.Context, string) (string, error) {
	return l.Code, nil
}
