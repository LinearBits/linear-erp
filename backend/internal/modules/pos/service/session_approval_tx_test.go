package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// nonceTxManager runs each WithTx with a fake pgx.Tx in ctx that records
// approval nonce claims, keeping them only when the callback succeeds.
type nonceTxManager struct {
	committed map[string]bool
	fail      error
}

type nonceClaimTx struct {
	pgx.Tx
	m       *nonceTxManager
	pending []string
}

func (tx *nonceClaimTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	if tx.m.fail != nil {
		return pgconn.CommandTag{}, tx.m.fail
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

// An open-session approval is spent only when the open commits: an open that
// fails in its transaction (the register already has an open session) leaves
// the manager's approval usable for the retry.
func TestOpenSession_ApprovalSpentOnlyWhenOpenCommits(t *testing.T) {
	approval.SetSigningSecret("pos-session-open-approval-tx-test")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-a", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	repo.Seed("CashierSession", map[string]any{"id": "sess-old", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-a", "status": "open"})
	seedCashierEmployee(repo, "emp-u1", "u1")
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: "mgr-1"})
	reg.Register(plugincaps.CapFinancePost, &recordingFinancePost{})
	txm := &nonceTxManager{committed: map[string]bool{}}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg, TxMgr: txm}), testPOSRepo(repo)).(*DefaultService)
	overridePort(reg, plugincaps.CapHRLookup, plugincaps.NewCRUDHRLookup(crud.NewCRUDPort(repo)))

	ctx := ctxWithSessionLogic(t, map[string]any{"allowed": true, "require_manager": true})
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	tok, err := approval.Issue("mgr-1", "t1", "c1", openSessionBinding("reg-a", 6000), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	open := func() error {
		_, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-a", OpeningBalance: 6000, ApprovalToken: tok})
		return err
	}
	closeOpenSessions := func() {
		rows, _, err := repo.List(ctx, "CashierSession", map[string]any{"register_id": "reg-a", "status": "open"}, 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if _, err := repo.Update(ctx, "CashierSession", r["id"].(string), map[string]any{"status": "closed"}); err != nil {
				t.Fatal(err)
			}
		}
	}

	if err := open(); err == nil || !strings.Contains(err.Error(), "already has an open cashier session") {
		t.Fatalf("open on a busy register = %v", err)
	}
	if len(txm.committed) != 0 {
		t.Fatalf("a failed open spent the approval: %v", txm.committed)
	}
	closeOpenSessions()
	if err := open(); err != nil {
		t.Fatalf("retry with the same approval: %v", err)
	}
	closeOpenSessions()
	if err := open(); !apperr.IsForbidden(err) || !strings.Contains(err.Error(), "already been used") {
		t.Fatalf("third open with a spent approval = %v, want Forbidden already used", err)
	}
}

// A database error while claiming the approval is returned as that error so
// the transaction can retry or roll back; it is not reported as a refusal.
func TestVerifySessionApproval_ClaimErrorIsNotARefusal(t *testing.T) {
	approval.SetSigningSecret("pos-session-approval-tx-test")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, approverAuthz{allowed: "mgr-1"})
	txm := &nonceTxManager{committed: map[string]bool{}, fail: errors.New("connection reset")}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, TxMgr: txm}), testPOSRepo(testutil.NewMockEntityRepository())).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier"})
	tok, err := approval.Issue("mgr-1", "t1", "c1", openBinding, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	err = txm.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		_, err := svc.verifySessionApproval(txCtx, tok, "", openBinding)
		return err
	})
	if !errors.Is(err, approval.ErrNonceClaim) || apperr.IsForbidden(err) {
		t.Fatalf("claim failure = %v, want the claim error", err)
	}
}
