package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type expenseTxKey struct{}

// Only the expense participates in this double. The journal fails before writing.
type expenseApprovalTx struct {
	*testutil.MockEntityRepository
}

func (r *expenseApprovalTx) WithTx(ctx context.Context, fn db.TxFunc) error {
	if ctx.Value(expenseTxKey{}) != nil {
		return fn(ctx, nil)
	}
	original, err := r.MockEntityRepository.Get(ctx, "Expense", "exp")
	if err != nil {
		return err
	}
	staged := testutil.NewMockEntityRepository()
	staged.Seed("Expense", original)
	if err := fn(context.WithValue(ctx, expenseTxKey{}, staged), nil); err != nil {
		return err
	}
	row, err := staged.Get(ctx, "Expense", "exp")
	if err == nil {
		r.MockEntityRepository.Seed("Expense", row)
	}
	return err
}

func (r *expenseApprovalTx) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return r.WithTx(ctx, fn)
}

func (r *expenseApprovalTx) rows(ctx context.Context, entity string) *testutil.MockEntityRepository {
	if staged, ok := ctx.Value(expenseTxKey{}).(*testutil.MockEntityRepository); ok && entity == "Expense" {
		return staged
	}
	return r.MockEntityRepository
}

func (r *expenseApprovalTx) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	return r.rows(ctx, entity).Get(ctx, entity, id)
}

func (r *expenseApprovalTx) Update(ctx context.Context, entity, id string, patch map[string]any) (map[string]any, error) {
	return r.rows(ctx, entity).Update(ctx, entity, id, patch)
}

type failingExpenseJournal struct {
	*stubFinanceRepo
	create func(context.Context, *types.Journal, []types.TransactionLedger) error
}

func (f *failingExpenseJournal) CreateJournalWithEntries(ctx context.Context, j *types.Journal, entries []types.TransactionLedger) error {
	return f.create(ctx, j, entries)
}

func TestExpenseApprovalJournalRollback(t *testing.T) {
	runner.Register(&stubApprovalRouteExecutor{result: &runner.Result{Output: map[string]any{"auto_approve": true}}})
	t.Cleanup(func() { runner.Register(nil) })
	for _, tc := range []struct{ name, status, owner, actor string }{
		{"policy", "Draft", "u1", expensePolicyApprover},
		{"human", "pending", "other", "u1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
			committed := newCompanyMock()
			committed.Seed("Expense", map[string]any{"id": "exp", "tenant_id": "t1", "company_id": "c1", "created_by_id": tc.owner, "status": tc.status, "amount": 50.0})
			repo := &expenseApprovalTx{MockEntityRepository: committed}
			finance := &failingExpenseJournal{stubFinanceRepo: accrualFinance()}
			finance.entityRepo = crud.NewCRUDPort(repo)
			fault := errors.New("journal write failed")
			attempted := 0
			finance.create = func(txCtx context.Context, j *types.Journal, entries []types.TransactionLedger) error {
				attempted++
				if txCtx.Value(expenseTxKey{}) == nil || j.ReferenceID != "exp" || len(entries) != 2 {
					t.Fatal("journal did not join the expense transaction")
				}
				pending, err := repo.Get(txCtx, "Expense", "exp")
				if err != nil || pending["status"] != "approved" || pending["approved_by"] != tc.actor {
					t.Fatalf("pending approval %+v, %v", pending, err)
				}
				if visible := expenseStatus(t, ctx, committed, "exp"); visible["status"] != tc.status {
					t.Fatalf("uncommitted approval visible %+v", visible)
				}
				return fault
			}
			svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
				CRUD: &stubEntityRepo{CRUDPort: finance.entityRepo, finance: finance}, TxMgr: repo,
				Registry: pluginkit.NewServiceRegistry(), EventBus: events.NewBus(),
			}), finance)
			approve := func() (map[string]any, error) {
				if tc.status == "Draft" {
					return svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "exp"})
				}
				return svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "exp"})
			}
			out, err := approve()
			if !errors.Is(err, fault) || out != nil || attempted != 1 {
				t.Fatalf("approval got %+v, %v after %d writes", out, err, attempted)
			}
			row := expenseStatus(t, ctx, committed, "exp")
			if row["status"] != tc.status || row["approved_by"] != nil || len(finance.journals) != 0 {
				t.Fatalf("after failed journal %+v, journals %d", row, len(finance.journals))
			}
			finance.create = finance.stubFinanceRepo.CreateJournalWithEntries
			if _, err := approve(); err != nil {
				t.Fatal(err)
			}
			row = expenseStatus(t, ctx, committed, "exp")
			if row["status"] != "approved" || row["approved_by"] != tc.actor || len(finance.journals) != 1 {
				t.Fatalf("after retry %+v, journals %d", row, len(finance.journals))
			}
		})
	}
}
