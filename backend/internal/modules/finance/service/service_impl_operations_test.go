package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil/depstest"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCreateJournalEntry_Success(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	finance := &stubFinanceRepo{}
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Account", map[string]any{"id": "a1", "tenant_id": "t1", "company_id": "c1", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "a2", "tenant_id": "t1", "company_id": "c1", "is_active": true})
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}, Redis: nil}), finance)

	got, err := svc.CreateJournalEntry(ctx, types.CreateJournalEntryRequest{
		Description: "Adjustment",
		JournalType: "general",
		Entries:     `[{"account_id":"a1","debit":100,"credit":0},{"account_id":"a2","debit":0,"credit":100}]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.JournalID == "" {
		t.Fatalf("expected a server-generated journal_id, got %q", got.JournalID)
	}
	if finance.createdJournal == nil || len(finance.createdEntries) != 2 {
		t.Fatalf("journal not persisted with its lines: %+v", finance.createdJournal)
	}

	for name, req := range map[string]types.CreateJournalEntryRequest{
		"unknown account": {Entries: `[{"account_id":"nope","debit":10},{"account_id":"a2","credit":10}]`},
		"unbalanced":      {Entries: `[{"account_id":"a1","debit":10},{"account_id":"a2","credit":9}]`},
		"hidden sub-cent": {Entries: `[{"account_id":"a1","debit":1.0000000000000001},{"account_id":"a2","credit":1.0000000000000001}]`},
		"no lines":        {Entries: `[]`},
	} {
		if _, err := svc.CreateJournalEntry(ctx, req); err == nil {
			t.Fatalf("%s: expected rejection", name)
		}
	}
}
