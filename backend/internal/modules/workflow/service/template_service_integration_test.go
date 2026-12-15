//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// platformTemplateStore is the template store; the canvas templates of the
// service's repository are not part of it and not read here.
type platformTemplateStore struct {
	TemplateRepository
	store *workflowrepo.TemplateStore
}

func (s platformTemplateStore) ListPlatformWorkflowTemplates(ctx context.Context) ([]wftypes.PlatformWorkflowTemplate, error) {
	return s.store.ListPlatformWorkflowTemplates(ctx)
}

func (s platformTemplateStore) GetPlatformWorkflowTemplate(ctx context.Context, id string) (*wftypes.PlatformWorkflowTemplate, error) {
	return s.store.GetPlatformWorkflowTemplate(ctx, id)
}

func (s platformTemplateStore) GetPlatformWorkflowTemplateByKey(ctx context.Context, key string) (*wftypes.PlatformWorkflowTemplate, error) {
	return s.store.GetPlatformWorkflowTemplateByKey(ctx, key)
}

func (s platformTemplateStore) UpsertPlatformWorkflowTemplate(ctx context.Context, t *wftypes.PlatformWorkflowTemplate) error {
	return s.store.UpsertPlatformWorkflowTemplate(ctx, t)
}

func (s platformTemplateStore) DeletePlatformWorkflowTemplate(ctx context.Context, id string) error {
	return s.store.DeletePlatformWorkflowTemplate(ctx, id)
}

// A platform workflow template is written by its key. Creating one under the
// key of a live template must not replace it, and deleting a template retires
// its published revision: created again under the same key the row comes back
// with its id, and a revision left published would be laid over the new
// content on every tenant read.
func TestPlatformWorkflowTemplateKeyIsNotReusedSilently_Integration(t *testing.T) {
	allowTemplateWrites(t)
	base, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	pool := testutil.OpenIntegrationPool(t, tenant.BypassContext(base))
	ctx := tenant.WithScope(tenant.BypassContext(base), tenant.Scope{UserID: "operator-1", Role: "platform_admin"})
	key := "it-starter-" + uuid.NewString()
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM code_revisions WHERE resource_type = $1 AND resource_id IN (SELECT id::text FROM platform_workflow_templates WHERE template_key = $2)`,
			coderevision.ResourcePlatformWorkflowTemplate, key)
		_, _ = pool.Exec(c, `DELETE FROM platform_workflow_templates WHERE template_key = $1`, key)
	})
	revs := coderevision.NewStore(pool, postgres.NewTxManager(pool)).WithAuthz(allowTemplateAuthorization{})
	ts := NewTemplateService(platformTemplateStore{store: workflowrepo.NewTemplateStore(pool)}, nil, revs)

	first, err := ts.CreatePlatformWorkflowTemplate(ctx, UpsertPlatformWorkflowTemplateRequest{TemplateKey: key, Name: "First"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.CreatePlatformWorkflowTemplate(ctx, UpsertPlatformWorkflowTemplateRequest{TemplateKey: key, Name: "Second"}); !apperr.IsConflict(err) {
		t.Fatalf("create under a live key = %v, want conflict", err)
	}
	if kept, err := ts.repo.GetPlatformWorkflowTemplate(ctx, first.ID); err != nil || kept.Name != "First" {
		t.Fatalf("the existing template was replaced: %+v, %v", kept, err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO code_revisions
		(id, resource_type, resource_id, revision_number, content, content_hash, scope_level, status, created_at)
		VALUES ($1, $2, $3, 1, '{"name":"Approved"}', 'hash', 'platform', 'published', now())`,
		uuid.NewString(), coderevision.ResourcePlatformWorkflowTemplate, first.ID); err != nil {
		t.Fatal(err)
	}
	// The gallery shows the published revision, not the row under edit.
	starters, err := ts.publishedPlatformWorkflowTemplates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	shown := ""
	for _, starter := range starters {
		if starter.ID == first.ID {
			shown = starter.Name
		}
	}
	if shown != "Approved" {
		t.Fatalf("the gallery lists the starter as %q, want the published revision's name", shown)
	}

	if err := ts.DeletePlatformWorkflowTemplate(ctx, first.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	again, err := ts.CreatePlatformWorkflowTemplate(ctx, UpsertPlatformWorkflowTemplateRequest{TemplateKey: key, Name: "Second"})
	if err != nil {
		t.Fatalf("create under the key of a deleted template: %v", err)
	}
	published, err := revs.ListWithOptions(ctx, coderevision.ResourcePlatformWorkflowTemplate, again.ID, coderevision.ListOptions{
		Status: coderevision.StatusPublished, Limit: 1,
	})
	if err != nil || len(published) != 0 {
		t.Fatalf("the deleted template's published revision still applies to the new one (id reused: %v): %+v, %v", again.ID == first.ID, published, err)
	}
}
