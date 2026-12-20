//go:build integration

package approval_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Against the real approval_token_nonces table: the claim lives and dies with
// the operation's transaction, and concurrent consumers get one winner.
func TestConsumeInTxAgainstPostgres(t *testing.T) {
	testutil.RequireIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenReadCommittedIntegrationPool(t, ctx)

	approval.SetSigningSecret("approval-nonce-integration")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	// The claim row references its tenant and company.
	tenantID, companyID := uuid.NewString(), "company-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Approval nonce", "Approval nonce")
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM approval_token_nonces WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tax_zones WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1::uuid`, tenantID)
	})
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "cashier-1", Role: "cashier"})
	want := approval.Binding{Action: approval.ActionVoidSale, ResourceID: "sale-1"}
	tok, err := approval.Issue("mgr-1", tenantID, companyID, want, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	consumeIn := func(tx pgx.Tx) error {
		if err := tenant.ApplyRLSSession(scoped, tx); err != nil {
			return err
		}
		_, err := approval.Consume(db.ContextWithTx(scoped, tx), tok, tenantID, companyID, want, time.Now())
		return err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = consumeIn(tx)
	_ = tx.Rollback(ctx)
	if err != nil {
		t.Fatalf("first consume: %v", err)
	}

	// Rolled back: the approval is still usable. Race several consumers for it.
	const n = 6
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins, used := 0, 0
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = tx.Rollback(context.Background()) }()
			<-start
			err = consumeIn(tx)
			if err == nil {
				// Hold the claim briefly so the others block on it, then commit.
				time.Sleep(100 * time.Millisecond)
				err = tx.Commit(ctx)
			}
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				wins++
			case errors.Is(err, approval.ErrUsed):
				used++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if wins != 1 || used != n-1 {
		t.Fatalf("wins=%d used=%d, want exactly one committed consume", wins, used)
	}

	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := consumeIn(tx); !errors.Is(err, approval.ErrUsed) {
		t.Fatalf("consume after commit = %v, want ErrUsed", err)
	}

	var action, approver, consumedBy string
	if err := pool.QueryRow(tenant.BypassContext(ctx),
		`SELECT action, approver_user_id, consumed_by FROM approval_token_nonces WHERE tenant_id = $1::uuid`, tenantID,
	).Scan(&action, &approver, &consumedBy); err != nil {
		t.Fatalf("read claim: %v", err)
	}
	if action != approval.ActionVoidSale || approver != "mgr-1" || consumedBy != "cashier-1" {
		t.Fatalf("claim row = %q %q %q", action, approver, consumedBy)
	}
}
