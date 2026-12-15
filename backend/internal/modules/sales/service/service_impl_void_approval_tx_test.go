package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// nonceTxManager runs each WithTx with a fake pgx.Tx in ctx that records
// approval nonce claims, keeping them only when the callback succeeds.
type nonceTxManager struct {
	committed map[string]bool
	fail      error
	recorded  int
}

type nonceClaimTx struct {
	pgx.Tx
	m       *nonceTxManager
	pending []string
}

func (tx *nonceClaimTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if tx.m.fail != nil {
		return pgconn.CommandTag{}, tx.m.fail
	}
	if !strings.Contains(sql, "approval_token_nonces") {
		// The in-person approval record (approval_workflows).
		tx.m.recorded++
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	}
	nonce := args[0].(string)
	if tx.m.committed[nonce] {
		return pgconn.NewCommandTag("INSERT 0 0"), nil
	}
	tx.pending = append(tx.pending, nonce)
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (tx *nonceClaimTx) Commit(context.Context) error   { return nil }
func (tx *nonceClaimTx) Rollback(context.Context) error { return nil }

func (m *nonceTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	tx := &nonceClaimTx{m: m}
	if err := fn(db.ContextWithTx(ctx, tx), tx); err != nil {
		return err
	}
	for _, n := range tx.pending {
		m.committed[n] = true
	}
	return nil
}

func (m *nonceTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

// cashierAuth: the caller cannot void on their own; any approver can.
type cashierAuth struct{ stubAuthPort }

func (cashierAuth) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}

// A void approval is spent only when the void commits: a void that fails
// after the approval was checked leaves the approval usable for the retry.
func TestVoidSale_ApprovalSpentOnlyWhenVoidCommits(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-1", "status": "pending", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-open",
	})
	repo.Seed("CashierSession", map[string]any{"id": "sess-open", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	txm := &nonceTxManager{committed: map[string]bool{}}
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, cashierAuth{stubAuthPort{allowed: true}})
		return r
	}(), TxMgr: txm}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier"})
	tok := mintVoidApprovalToken(t, "manager-42")
	req := types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: tok}

	// A pending sale cannot be voided, so the claim rolls back.
	for attempt := 1; attempt <= 2; attempt++ {
		_, err := svc.VoidSale(ctx, req)
		if apperr.HTTPStatus(err) != 409 {
			t.Fatalf("attempt %d = %v, want Conflict (approval still usable)", attempt, err)
		}
	}
	if len(txm.committed) != 0 {
		t.Fatalf("a failed void spent the approval: %v", txm.committed)
	}

	// Once a claim commits, the same approval is refused.
	sdk := svc.(*DefaultService)
	if err := txm.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		ok, err := sdk.checkVoidApprover(txCtx, req)
		if !ok || err != nil {
			t.Fatalf("approve in tx: ok=%v err=%v", ok, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.VoidSale(ctx, req)
	if !apperr.IsForbidden(err) || !strings.Contains(err.Error(), "already been used") {
		t.Fatalf("void with a spent approval = %v, want Forbidden already used", err)
	}
}

func TestVoidSale_RetryWithSpentApproval(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-1", "status": "voided", "tenant_id": "t1", "company_id": "c1",
	})
	txm := &nonceTxManager{committed: map[string]bool{}}
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, cashierAuth{stubAuthPort{allowed: true}})
		return r
	}(), TxMgr: txm}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier"})
	req := types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: mintVoidApprovalToken(t, "manager-42")}

	if err := txm.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		_, err := svc.(*DefaultService).checkVoidApprover(txCtx, req)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(txm.committed) != 1 {
		t.Fatalf("expected one committed approval claim, got %d", len(txm.committed))
	}
	if txm.recorded != 1 {
		t.Fatalf("the supervisor's in-person approval was recorded %d times, want once", txm.recorded)
	}

	res, err := svc.VoidSale(ctx, req)
	if err != nil || res == nil || !res.AlreadyVoided {
		t.Fatalf("retry with spent approval = %+v, %v; want already_voided success", res, err)
	}
	if len(txm.committed) != 1 {
		t.Fatalf("retry claimed another approval: %v", txm.committed)
	}
	_, err = svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "sale-1"})
	if !apperr.IsForbidden(err) {
		t.Fatalf("retry without approval = %v, want Forbidden", err)
	}
	otherSale, err := approval.Issue("manager-42", "t1", "c1", approval.Binding{
		Action: approval.ActionVoidSale, ResourceID: "sale-2",
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: otherSale})
	if !apperr.IsForbidden(err) {
		t.Fatalf("retry with approval for another sale = %v, want Forbidden", err)
	}
}

// A database error while claiming the approval ends the transaction; it must
// surface as that error (so the transaction can retry), not as a refusal.
func TestVoidSale_ApprovalClaimErrorIsNotARefusal(t *testing.T) {
	dbErr := errors.New("connection reset")
	txm := &nonceTxManager{committed: map[string]bool{}, fail: dbErr}
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-1", "status": "completed", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-open",
	})
	repo.Seed("CashierSession", map[string]any{"id": "sess-open", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, stubAuthPort{allowed: true})
		return r
	}(), TxMgr: txm}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr-1", Role: "manager"})
	tok := mintVoidApprovalToken(t, "manager-42")

	_, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: tok})
	if !errors.Is(err, approval.ErrNonceClaim) || apperr.IsForbidden(err) || apperr.IsNotFound(err) {
		t.Fatalf("claim failure = %v, want the claim error", err)
	}
}
