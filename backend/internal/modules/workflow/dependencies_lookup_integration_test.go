//go:build integration

package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestWorkflowLookupPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { require.NoError(t, tx.Rollback(context.WithoutCancel(ctx))) }()
	tenantID, companyID, other := uuid.NewString(), uuid.NewString(), uuid.NewString()
	reader, owner := uuid.NewString(), uuid.NewString()
	ctx = tenant.WithScope(db.ContextWithTx(ctx, tx), tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: reader})
	_, err = tx.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Lookup')`, tenantID)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency)
		VALUES ($1, $3, 'Visible', 'USD'), ($2, $3, 'Sibling', 'USD')`, companyID, other, tenantID)
	require.NoError(t, err)
	live, private, sibling := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, wf := range []struct{ id, company string }{{live, companyID}, {private, companyID}, {sibling, other}} {
		_, err = tx.Exec(ctx, `INSERT INTO code_revisions
			(id, tenant_id, company_id, resource_type, resource_id, revision_number, content)
			VALUES ($1, $2, $3, 'workflow', $4, 1, $5)`, "rev-"+wf.id, tenantID, wf.company, wf.id, dependencyGraph)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `INSERT INTO workflows (id, tenant_id, company_id, name, created_by, published_revision_id)
			VALUES ($1, $2, $3, 'Notify', $4, $5)`, wf.id, tenantID, wf.company, owner, "rev-"+wf.id)
		require.NoError(t, err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO workflow_shares (id, workflow_id, tenant_id, company_id, visibility)
		VALUES ($1, $2, $3, $4, 'private')`, uuid.NewString(), private, tenantID, companyID)
	require.NoError(t, err)
	svc := &Service{repo: NewRepository(pool), revs: coderevision.NewStore(pool, nil)}
	names, err := svc.repo.VisibleWorkflowNames(ctx, []string{live, private, sibling})
	require.NoError(t, err)
	require.Equal(t, map[string]string{live: "Notify"}, names)
	revs, err := svc.revs.CompanyContents(ctx, []string{"rev-" + live, "rev-" + sibling})
	require.NoError(t, err)
	require.Len(t, revs, 1)
	require.Contains(t, revs, "rev-"+live)
	_, err = tx.Exec(ctx, `INSERT INTO workflows (id, tenant_id, company_id, name, created_by, updated_at)
		SELECT gen_random_uuid(), $1, $2, 'Unrelated', $3, now() + interval '1 minute'
		FROM generate_series(1, 5000)`, tenantID, companyID, owner)
	require.NoError(t, err)
	impact, err := svc.FindDependencies(ctx, "edge_function", "notify")
	require.NoError(t, err)
	require.Len(t, impact.Workflows, 1)
	require.Equal(t, live, impact.Workflows[0].WorkflowID)
	require.True(t, impact.Workflows[0].InPublished)
	require.False(t, impact.Workflows[0].InDraft)
}
