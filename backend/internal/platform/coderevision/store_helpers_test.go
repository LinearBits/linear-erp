package coderevision

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func registerTestPublishTargets(store *Store) *Store {
	execRequired := func(ctx context.Context, q db.DBTX, sql string, args ...any) error {
		tag, err := q.Exec(ctx, sql, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFoundMsg("published resource not found")
		}
		return nil
	}
	return store.
		WithPublishTarget(ResourceLogic, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, _, _ string) error {
			_, err := q.Exec(ctx, "UPDATE target_logic SET published_revision_id = $1 WHERE id = $2", revisionID, resourceID)
			return err
		}).
		WithPublishTarget(ResourceWorkflow, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, _, _ string) error {
			return execRequired(ctx, q, "UPDATE target_workflow SET published_revision_id = $1 WHERE id = $2", revisionID, resourceID)
		}).
		WithPublishTarget(ResourcePlatformLogicTemplate, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, _, _ string) error {
			return execRequired(ctx, q, "UPDATE target_platform_logic_template SET published_revision_id = $1 WHERE id = $2", revisionID, resourceID)
		}).
		WithPublishTarget(ResourcePlatformWorkflowTemplate, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, _, _ string) error {
			return execRequired(ctx, q, "UPDATE target_platform_workflow_template SET published_revision_id = $1 WHERE id = $2", revisionID, resourceID)
		}).
		WithPublishTarget(ResourceTenantLogicTemplate, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, _, _ string) error {
			return execRequired(ctx, q, "UPDATE target_tenant_logic_template SET published_revision_id = $1 WHERE id = $2", revisionID, resourceID)
		}).
		WithPublishTarget(ResourceTenantWorkflowTemplate, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, _, _ string) error {
			return execRequired(ctx, q, "UPDATE target_tenant_workflow_template SET published_revision_id = $1 WHERE id = $2", revisionID, resourceID)
		})
}

func TestMarshalContentHashesCanonicalJSON(t *testing.T) {
	raw, hash, err := marshalContent(map[string]any{"name": "demo", "enabled": true})
	if err != nil {
		t.Fatalf("marshalContent: %v", err)
	}
	if !json.Valid(raw) || len(hash) != 64 {
		t.Fatalf("raw=%s hash=%q", raw, hash)
	}
	_, _, err = marshalContent(func() {})
	if err == nil || !strings.Contains(err.Error(), "marshal content") {
		t.Fatalf("expected marshal error, got %v", err)
	}
}

func TestResourceScopeAndTableHelpers(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	if sk := scopeForResource(ctx, ResourcePlatformLogicTemplate, "plt-1"); sk.ScopeLevel != ScopePlatform || sk.TenantID != "" {
		t.Fatalf("platform scope=%+v", sk)
	}
	if sk := scopeForResource(ctx, ResourceFeatureFlagBundle, "tenant-2"); sk.ScopeLevel != ScopeTenant || sk.TenantID != "tenant-2" {
		t.Fatalf("tenant feature flag scope=%+v", sk)
	}
	if sk := scopeForResource(ctx, ResourcePluginSettings, "plugin-settings-1"); sk.ScopeLevel != ScopeTenant || sk.TenantID != "tenant-1" || sk.CompanyID != "" {
		t.Fatalf("plugin settings scope=%+v", sk)
	}
	if sk := scopeForResource(ctx, ResourceWorkflow, "wf-1"); sk.ScopeLevel != ScopeCompany || sk.CompanyID != "company-1" {
		t.Fatalf("company scope=%+v", sk)
	}
	if nullable("") != nil || nullable("x") != "x" || nullableScopeID("") != nil || nullableScopeID("tenant-1") != "tenant-1" {
		t.Fatal("nullable helpers mismatch")
	}
	for _, rt := range []string{ResourceTemplate, ResourceDecisionTable} {
		if table, ok := resourceTable(rt); !ok || table == "" {
			t.Fatalf("resourceTable(%q)=%q,%v", rt, table, ok)
		}
	}
	if _, ok := resourceTable(ResourceWorkflow); ok {
		t.Fatal("expected ResourceWorkflow to use a registered PublishTarget instead of resourceTable")
	}
	if _, ok := resourceTable("unknown"); ok {
		t.Fatal("unexpected table for unknown resource")
	}
}

func TestSetPublishedRevisionResourceMatrix(t *testing.T) {
	cases := []struct {
		resourceType string
		resourceID   string
		wantSQL      string
	}{
		{ResourceLogic, "logic.key", "UPDATE target_logic"},
		{ResourcePlatformLogicTemplate, "plt-1", "UPDATE target_platform_logic_template"},
		{ResourcePlatformWorkflowTemplate, "pwt-1", "UPDATE target_platform_workflow_template"},
		{ResourceTenantLogicTemplate, "tlt-1", "UPDATE target_tenant_logic_template"},
		{ResourceTenantWorkflowTemplate, "twt-1", "UPDATE target_tenant_workflow_template"},
		{ResourceFeatureFlagBundle, "platform", "UPDATE platform_feature_flag_bundles"},
		{ResourcePluginSettings, "settings-1", "UPDATE tenant_plugin_settings"},
		{ResourceWorkflow, "wf-1", "UPDATE target_workflow"},
		{ResourceTemplate, "tpl-1", `UPDATE "templates"`},
		{ResourceDecisionTable, "dt-1", `UPDATE "decision_tables"`},
	}
	for _, tc := range cases {
		t.Run(tc.resourceType+"/"+tc.resourceID, func(t *testing.T) {
			pool := &fakePool{execTag: pgconn.NewCommandTag("UPDATE 1")}
			store := registerTestPublishTargets(NewStore(pool, testutil.NoOpTxManager{}))
			err := store.setPublishedRevision(context.Background(), tc.resourceType, tc.resourceID, "rev-1", "tenant-1", "company-1")
			if err != nil {
				t.Fatalf("setPublishedRevision: %v", err)
			}
			if !strings.Contains(pool.lastExec, tc.wantSQL) {
				t.Fatalf("SQL %q does not contain %q", pool.lastExec, tc.wantSQL)
			}
		})
	}

	pool := &fakePool{execTag: pgconn.NewCommandTag("UPDATE 0")}
	store := registerTestPublishTargets(NewStore(pool, testutil.NoOpTxManager{}))
	if err := store.setPublishedRevision(context.Background(), ResourceWorkflow, "wf-404", "rev-1", "tenant-1", "company-1"); !apperr.IsNotFound(err) {
		t.Fatalf("expected not found on zero rows, got %v", err)
	}
	// Decision-table-only logic rules have no workflows row to point at.
	if err := store.setPublishedRevision(context.Background(), ResourceLogic, "pos.return.policy", "rev-1", "tenant-1", "company-1"); err != nil {
		t.Fatalf("table-only logic rule: %v", err)
	}
	if err := store.setPublishedRevision(context.Background(), "unknown", "id", "rev-1", "tenant-1", "company-1"); err == nil {
		t.Fatal("expected unknown resource type to fail")
	}
}
