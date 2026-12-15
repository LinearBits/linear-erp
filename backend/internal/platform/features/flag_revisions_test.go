package features

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// oneRevisionPool answers every read of code_revisions with one pending
// revision of the given resource and records every write.
type oneRevisionPool struct {
	resourceType, resourceID string
	writes                   []string
}

type revisionRow struct{ p *oneRevisionPool }

func (r revisionRow) Scan(dest ...any) error {
	*(dest[0].(*string)) = "rev-1"
	*(dest[1].(*string)) = "t1"
	*(dest[3].(*coderevision.ScopeLevel)) = coderevision.ScopeTenant
	*(dest[4].(*string)) = r.p.resourceType
	*(dest[5].(*string)) = r.p.resourceID
	*(dest[7].(*json.RawMessage)) = json.RawMessage(`{"nodes":[]}`)
	*(dest[10].(*coderevision.RevisionStatus)) = coderevision.StatusPendingApproval
	*(dest[11].(*string)) = "submitter"
	*(dest[18].(*time.Time)) = time.Now()
	return nil
}

func (p *oneRevisionPool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if !strings.Contains(sql, "FROM code_revisions") {
		p.writes = append(p.writes, sql)
	}
	return revisionRow{p}
}

func (p *oneRevisionPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	p.writes = append(p.writes, sql)
	return nil, pgx.ErrNoRows
}

func (p *oneRevisionPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.writes = append(p.writes, sql)
	return pgconn.CommandTag{}, nil
}

func (p *oneRevisionPool) Begin(context.Context) (pgx.Tx, error) { return nil, pgx.ErrTxClosed }

func (p *oneRevisionPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, pgx.ErrTxClosed
}

// The flag routes take a bare revision id and the revision store acts on a
// revision of any resource. Approving a workflow revision here marked it
// published without applying it to the workflow (then failed on the content);
// rejecting or restoring one skipped the workflow's own checks.
func TestFlagBundleRevisionActionsRefuseARevisionOfAnotherResource(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "approver", Role: "tenant_admin"})
	for name, pool := range map[string]*oneRevisionPool{
		"workflow revision":            {resourceType: coderevision.ResourceWorkflow, resourceID: "wf-1"},
		"flag bundle of another scope": {resourceType: coderevision.ResourceFeatureFlagBundle, resourceID: "platform"},
	} {
		svc := &FlagBundleService{revs: coderevision.NewStore(pool, nil)}
		if _, err := svc.ApproveFlagBundleRevision(ctx, "rev-1"); !apperr.IsNotFound(err) {
			t.Errorf("%s: approve err = %v, want not found", name, err)
		}
		if _, err := svc.RejectFlagBundleRevision(ctx, "rev-1", "no"); !apperr.IsNotFound(err) {
			t.Errorf("%s: reject err = %v, want not found", name, err)
		}
		if _, err := svc.RequestFlagBundleLiveRestore(ctx, "rev-1", ""); !apperr.IsNotFound(err) {
			t.Errorf("%s: live restore err = %v, want not found", name, err)
		}
		if len(pool.writes) != 0 {
			t.Errorf("%s: a refused action wrote: %v", name, pool.writes)
		}
	}
}
