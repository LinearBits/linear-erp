//go:build integration

package coderevision

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRevisionActorsOutsideWorkspaceMembersDoNotFailFK(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	rlsPool := testutil.OpenIntegrationRLSDBPool(t, ctx)

	tenantID := seedTenantWithUser(t, ctx, admin)
	otherTenantID := seedTenantWithUser(t, ctx, admin)
	store := NewStore(rlsPool, postgres.NewTxManager(rlsPool))

	// Non-UUID platform/system submitter + non-UUID approver must not fail
	// uuid parsing or workspace_members FK constraints.
	submitter := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: "external-submitter", Role: "tenant_admin"})
	rev, err := store.SubmitForApproval(submitter, ResourceFeatureFlagBundle, tenantID, map[string]any{"v": 1}, "non-uuid actors")
	if err != nil {
		t.Fatalf("SubmitForApproval with non-uuid actor: %v", err)
	}
	if rev.SubmittedByID != "external-submitter" {
		t.Fatalf("submitted_by_id in memory = %q", rev.SubmittedByID)
	}
	approver := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: "external-approver", Role: "tenant_admin"})
	published, err := store.Approve(approver, rev.ID)
	if err != nil {
		t.Fatalf("Approve with non-uuid actor: %v", err)
	}
	if published.Status != StatusPublished {
		t.Fatalf("status = %s, want published", published.Status)
	}

	// Cross-tenant workspace member UUID must resolve to NULL on approved_by_id/submitted_by_id
	// rather than tripping the tenant-scoped FK/trigger, and RecordApplied must likewise succeed.
	otherActor := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: otherTenantID, Role: "tenant_admin"})
	applied, _, err := store.RecordApplied(otherActor, ResourceFeatureFlagBundle, tenantID, map[string]any{"v": 2}, "cross-tenant user")
	if err != nil {
		t.Fatalf("RecordApplied with foreign member uuid: %v", err)
	}

	var storedSubmitted, storedApproved string
	if err := admin.QueryRow(ctx, `
		SELECT COALESCE(submitted_by_id::text, ''), COALESCE(approved_by_id::text, '')
		  FROM code_revisions WHERE id = $1`, applied.ID).Scan(&storedSubmitted, &storedApproved); err != nil {
		t.Fatal(err)
	}
	if storedSubmitted != "" || storedApproved != "" {
		t.Fatalf("expected foreign member uuid resolved to NULL, got submitted=%q approved=%q", storedSubmitted, storedApproved)
	}

	// Same-tenant workspace member UUID IS stored.
	memberSubmitter := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: tenantID, Role: "tenant_admin"})
	ownRev, _, err := store.RecordApplied(memberSubmitter, ResourceFeatureFlagBundle, tenantID, map[string]any{"v": 3}, "own member")
	if err != nil {
		t.Fatalf("RecordApplied with own member uuid: %v", err)
	}
	if err := admin.QueryRow(ctx, `
		SELECT COALESCE(submitted_by_id::text, ''), COALESCE(approved_by_id::text, '')
		  FROM code_revisions WHERE id = $1`, ownRev.ID).Scan(&storedSubmitted, &storedApproved); err != nil {
		t.Fatal(err)
	}
	if storedSubmitted != tenantID || storedApproved != tenantID || uuid.Validate(storedSubmitted) != nil {
		t.Fatalf("expected own member uuid stored, got submitted=%q approved=%q", storedSubmitted, storedApproved)
	}
}
