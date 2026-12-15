package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestNormalizeSupportCaseUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"status": "Resolved"}
	if err := NormalizeSupportCaseUpdate(ctx, data); err != nil {
		t.Fatalf("expected partial update success, got %v", err)
	}
	if data["status"] != "resolved" {
		t.Fatalf("expected status resolved, got %v", data["status"])
	}
	if _, ok := data["subject"]; ok {
		t.Fatal("expected subject not to be injected")
	}

	blank := map[string]any{"subject": " "}
	if err := NormalizeSupportCaseUpdate(ctx, blank); err == nil {
		t.Fatal("expected blank subject to fail")
	}
	if err := NormalizeSupportCaseUpdate(ctx, map[string]any{"priority": "critical"}); err == nil {
		t.Fatal("expected unknown priority to fail")
	}
	priority := map[string]any{"priority": " HIGH "}
	if err := NormalizeSupportCaseUpdate(ctx, priority); err != nil {
		t.Fatalf("priority: %v", err)
	}
	if priority["priority"] != "high" {
		t.Fatalf("priority = %v, want high", priority["priority"])
	}
}

func TestNormalizeSupportCaseCreate(t *testing.T) {
	ctx := context.Background()
	data := map[string]any{"subject": "  Login  ", "priority": "Urgent"}
	if err := NormalizeSupportCaseCreate(ctx, data); err != nil {
		t.Fatalf("create: %v", err)
	}
	if data["subject"] != "Login" || data["status"] != "open" || data["priority"] != "urgent" {
		t.Fatalf("normalized %#v", data)
	}
	if err := NormalizeSupportCaseCreate(ctx, map[string]any{"subject": "Done", "status": "closed"}); err == nil {
		t.Fatal("expected a case created as closed to fail")
	}
	if err := NormalizeSupportCaseCreate(ctx, map[string]any{"subject": "Done", "priority": "critical"}); err == nil {
		t.Fatal("expected unknown priority to fail")
	}
}

func TestNormalizeSupportArticleUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"name": "  Returns help  "}
	if err := NormalizeSupportArticleUpdate(ctx, data); err != nil {
		t.Fatalf("expected partial update success, got %v", err)
	}
	if data["name"] != "Returns help" {
		t.Fatalf("name = %v, want trimmed", data["name"])
	}
	if _, ok := data["status"]; ok {
		t.Fatal("expected status not to be injected")
	}

	invalid := map[string]any{"status": "queued"}
	if err := NormalizeSupportArticleUpdate(ctx, invalid); err == nil {
		t.Fatal("expected invalid status to fail")
	}
	if err := NormalizeSupportArticleUpdate(ctx, map[string]any{"name": " "}); err == nil {
		t.Fatal("expected blank name to fail")
	}
}

func TestNormalizeSupportArticleCreate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"name": " Returns ", "body": "b", "published_at": "2020-01-01T00:00:00Z"}
	if err := NormalizeSupportArticleCreate(ctx, data); err != nil {
		t.Fatalf("create: %v", err)
	}
	if data["name"] != "Returns" || data["status"] != "draft" {
		t.Fatalf("name/status = %v/%v", data["name"], data["status"])
	}
	if _, ok := data["published_at"]; ok {
		t.Fatal("a draft has no published_at, and the client cannot set it")
	}
	if err := NormalizeSupportArticleCreate(ctx, map[string]any{"body": "b"}); err == nil {
		t.Fatal("expected missing name to fail")
	}
}

func TestSupportArticlePublishingStampsPublishedAt(t *testing.T) {
	data := map[string]any{"status": "Published"}
	if err := NormalizeSupportArticleUpdate(context.Background(), data); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, ok := data["published_at"].(time.Time); !ok {
		t.Fatalf("published_at = %v, want the publish time", data["published_at"])
	}
}

func TestNormalizeNilMap(t *testing.T) {
	ctx := context.Background()

	if err := NormalizeSupportCaseCreate(ctx, nil); err == nil {
		t.Error("expected NormalizeSupportCaseCreate with nil map to fail")
	}
	if err := NormalizeSupportCaseUpdate(ctx, nil); err == nil {
		t.Error("expected NormalizeSupportCaseUpdate with nil map to fail")
	}
	if err := NormalizeSupportArticleCreate(ctx, nil); err == nil {
		t.Error("expected NormalizeSupportArticleCreate with nil map to fail")
	}
	if err := NormalizeSupportArticleUpdate(ctx, nil); err == nil {
		t.Error("expected NormalizeSupportArticleUpdate with nil map to fail")
	}
}

// Saving an already published article keeps its published_at; publishing a
// draft stamps it.
func TestSupportArticleUpdateKeepsPublishedAt(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("SupportArticle", map[string]any{"id": "a-pub", "tenant_id": "t1", "company_id": "c1", "name": "A", "body": "b", "status": "published"})
	mock.Seed("SupportArticle", map[string]any{"id": "a-draft", "tenant_id": "t1", "company_id": "c1", "name": "B", "body": "b", "status": "draft"})
	reg := pluginkit.NewServiceRegistry()
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: reg}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	edit := map[string]any{"name": "A2", "status": "published"}
	if err := svc.NormalizeSupportArticleUpdate(ctx, "a-pub", edit); err != nil {
		t.Fatal(err)
	}
	if _, ok := edit["published_at"]; ok {
		t.Fatalf("editing a published article restamped published_at: %v", edit["published_at"])
	}
	publish := map[string]any{"status": "published"}
	if err := svc.NormalizeSupportArticleUpdate(ctx, "a-draft", publish); err != nil {
		t.Fatal(err)
	}
	if _, ok := publish["published_at"].(time.Time); !ok {
		t.Fatalf("publishing a draft: published_at = %v", publish["published_at"])
	}
}
