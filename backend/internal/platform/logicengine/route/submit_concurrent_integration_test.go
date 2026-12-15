//go:build integration

package route_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Submissions of one record made at the same moment open one approval
// request, over the real schema. "Is a request pending?" read under a row
// lock protects nothing while no request exists, so each of several
// transactions used to find none and open its own; the record then sat in the
// inbox several times, each copy able to move it. Now the submissions take
// turns on the record (an advisory lock held to the end of the transaction),
// the later ones find the request of the first, and a unique index on pending
// requests stands behind the lock.
func TestConcurrentSubmissionsOpenOneRequest_Integration(t *testing.T) {
	base, cancel := context.WithTimeout(tenant.BypassContext(context.Background()), 60*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, base)
	tenantID, companyID := uuid.NewString(), "apr-"+uuid.NewString()
	if _, err := pool.Exec(base, `INSERT INTO tenants (id, name) VALUES ($1, 'Approval concurrency test')`, tenantID); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := pool.Exec(base, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Approval concurrency test', 'USD')`, companyID, tenantID); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	t.Cleanup(func() {
		ctx := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(ctx, `DELETE FROM approval_workflows WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM approval_chains WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	// The system module is not loaded in this test binary: declare its two
	// entities the way its manifest does, so the store can reach their tables.
	for name, table := range map[string]string{"ApprovalWorkflow": "approval_workflows", "ApprovalChain": "approval_chains"} {
		if _, known := entityregistry.Get(name); !known {
			entityregistry.Register(entityregistry.EntityDefinition{Name: name, TableName: table})
			entitypolicy.Register(name, entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
			entitypolicy.RegisterEntitySupport(name, entitypolicy.SupportImplemented)
		}
	}
	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool))
	scoped := tenant.WithScope(base, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u-buyer", Role: "manager"})

	const submissions = 8
	submit := func(recordType, recordID string, open func(ctx context.Context) error) {
		t.Helper()
		var wg sync.WaitGroup
		start := make(chan struct{})
		errs := make([]error, submissions)
		for i := 0; i < submissions; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				errs[i] = postgres.RunInTx(scoped, pool, func(tx pgx.Tx) error {
					return open(db.ContextWithTx(scoped, tx))
				})
			}(i)
		}
		close(start)
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("%s %s, submission %d: %v", recordType, recordID, i, err)
			}
		}
		var pending int
		if err := pool.QueryRow(base, `SELECT count(*) FROM approval_workflows
			WHERE tenant_id = $1 AND entity_type = $2 AND entity_id = $3 AND status = 'pending'`,
			tenantID, recordType, recordID).Scan(&pending); err != nil {
			t.Fatal(err)
		}
		if pending != 1 {
			t.Fatalf("%s %s has %d pending requests after %d concurrent submissions, want 1", recordType, recordID, pending, submissions)
		}
	}

	// Routed by the approval.route rule (no chain covers expenses).
	submit("expense", "exp-1", func(ctx context.Context) error {
		_, err := route.SubmitEntityApproval(ctx, port, "expense", "exp-1", "EXP-1", 500, "manager")
		return err
	})

	// Routed by a chain, through the path the modules that call Route take.
	chain := approvalchain.Chain{ID: "chain-1", Name: "Timesheets", RecordType: approvalchain.RecordTimesheet, Active: true,
		Stages: []approvalchain.Stage{{Name: "Manager", Approver: approvalchain.Approver{Type: approvalchain.ApproverRole, Role: "manager"}, RequiredApprovals: 1}}}
	submit(approvalchain.RecordTimesheet, "ts-1", func(ctx context.Context) error {
		_, err := approvalchain.Open(ctx, port, chain, approvalchain.RecordTimesheet, "ts-1", "TS-1", 40, []string{"u-buyer"}, time.Now())
		return err
	})

	// The index is the guarantee behind the lock: a second pending request of
	// the record cannot be stored by any path.
	_, err := pool.Exec(base, `INSERT INTO approval_workflows (id, tenant_id, company_id, entity_type, entity_id, status)
		VALUES ($1, $2, $3, 'expense', 'exp-1', 'pending')`, uuid.NewString(), tenantID, companyID)
	if err == nil {
		t.Fatal("a second pending request of one record was stored")
	}
	// A decided request does not stand in the way of the next submission.
	if _, err := pool.Exec(base, `UPDATE approval_workflows SET status = 'rejected' WHERE tenant_id = $1 AND entity_id = 'exp-1'`, tenantID); err != nil {
		t.Fatal(err)
	}
	if err := postgres.RunInTx(scoped, pool, func(tx pgx.Tx) error {
		_, err := route.SubmitEntityApproval(db.ContextWithTx(scoped, tx), port, "expense", "exp-1", "EXP-1", 500, "manager")
		return err
	}); err != nil {
		t.Fatalf("resubmission after a rejection: %v", err)
	}
}
