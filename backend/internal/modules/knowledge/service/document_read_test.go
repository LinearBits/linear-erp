package service

import (
	"context"
	"sort"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func readDeps(t *testing.T) pluginkit.ServiceDeps {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	doc := func(id, status string, public bool, creator string) map[string]any {
		return map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "title": id,
			"status": status, "is_public": public, "created_by_id": creator}
	}
	repo.Seed("Document",
		doc("published-public", "published", true, "writer"),
		doc("published-private", "published", false, "writer"),
		doc("draft-public", "draft", true, "writer"),
		doc("viewer-draft", "draft", false, "viewer"),
	)
	repo.Seed("DocumentVersion", map[string]any{"id": "v1", "tenant_id": "t1", "company_id": "c1", "document_id": "published-private"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	pluginkit.RegisterCapability(deps.Registry, pluginkit.AuthorizationCapability, authztest.RealAuthorizationPort())
	return deps
}

func ids(rows []map[string]any) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, convID(row["id"]))
	}
	sort.Strings(out)
	return out
}

// A member who does not manage articles reads the published public ones and
// their own, whichever read the entities API runs; a manager reads them all.
func TestDocumentReadersSeeOnlyPublishedPublicArticles(t *testing.T) {
	deps := readDeps(t)
	docs := NewDocumentReadService(deps)
	viewer := tenant.WithScope(context.Background(), tenant.Scope{UserID: "viewer", TenantID: "t1", CompanyID: "c1", Role: "viewer"})
	manager := tenant.WithScope(context.Background(), tenant.Scope{UserID: "boss", TenantID: "t1", CompanyID: "c1", Role: "manager"})

	rows, _, err := docs.List(viewer, nil, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(rows); len(got) != 1 || got[0] != "published-public" {
		t.Fatalf("viewer lists %v, want only published-public", got)
	}
	// Asking for drafts or private articles by filter finds nothing.
	for _, filter := range []map[string]any{{"status": "draft"}, {"is_public": false}, {"is_public": "false"}} {
		if n, err := docs.Count(viewer, filter); err != nil || n != 0 {
			t.Fatalf("viewer count %v = %d, %v; want 0", filter, n, err)
		}
	}
	if n, err := docs.Count(viewer, map[string]any{"status": "published", "is_public": "true"}); err != nil || n != 1 {
		t.Fatalf("viewer count of the reader's own filter = %d, %v; want 1", n, err)
	}
	page, err := docs.QueryPage(viewer, plugincaps.QueryPageParams{Limit: 50, IncludeTotal: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(page.Items); len(got) != 1 || got[0] != "published-public" {
		t.Fatalf("viewer page %v, want only published-public", got)
	}
	for id, visible := range map[string]bool{
		"published-public": true, "viewer-draft": true, "published-private": false, "draft-public": false,
	} {
		_, err := docs.Get(viewer, id)
		if visible && err != nil {
			t.Fatalf("viewer get %s: %v", id, err)
		}
		if !visible && err == nil {
			t.Fatalf("viewer read %s", id)
		}
	}

	all, _, err := docs.List(manager, nil, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 4 {
		t.Fatalf("manager lists %v, want all four", ids(all))
	}
	if _, err := docs.Get(manager, "draft-public"); err != nil {
		t.Fatalf("manager get draft: %v", err)
	}

	versions := NewDocumentVersionReadService(deps)
	if rows, _, err := versions.List(viewer, map[string]any{"document_id": "published-private"}, 50, 0); err != nil || len(rows) != 0 {
		t.Fatalf("viewer read versions %v, %v", ids(rows), err)
	}
	if _, err := versions.Get(viewer, "v1"); err == nil {
		t.Fatal("viewer read a version")
	}
	if rows, _, err := versions.List(manager, map[string]any{"document_id": "published-private"}, 50, 0); err != nil || len(rows) != 1 {
		t.Fatalf("manager versions %v, %v", ids(rows), err)
	}
}

func TestDocumentSearchPageDoesNotTruncateVisibleResultsPastHiddenMatches(t *testing.T) {
	deps := readDeps(t)
	inner := &stubDocSearchService{
		rows: []map[string]any{
			{"id": "d1", "status": "draft", "is_public": false, "created_by_id": "other"},
			{"id": "d2", "status": "published", "is_public": false, "created_by_id": "other"},
			{"id": "p1", "status": "published", "is_public": true, "created_by_id": "other"},
			{"id": "d3", "status": "draft", "is_public": false, "created_by_id": "other"},
			{"id": "p2", "status": "published", "is_public": true, "created_by_id": "other"},
		},
	}
	docs := newReaderService(inner, pluginkit.AuthorizationFromRegistry(deps.Registry), documentReaderRule)
	viewer := tenant.WithScope(context.Background(), tenant.Scope{UserID: "viewer", TenantID: "t1", CompanyID: "c1", Role: "viewer"})

	page1, total1, err := docs.SearchPage(viewer, "q", 1, 0)
	if err != nil || total1 != 2 || len(page1) != 1 || page1[0]["id"] != "p1" {
		t.Fatalf("page1 = %v total=%d err=%v, want [p1] total=2", page1, total1, err)
	}
	page2, total2, err := docs.SearchPage(viewer, "q", 1, 1)
	if err != nil || total2 != 2 || len(page2) != 1 || page2[0]["id"] != "p2" {
		t.Fatalf("page2 = %v total=%d err=%v, want [p2] total=2", page2, total2, err)
	}
}

type stubDocSearchService struct {
	crud.Service
	rows []map[string]any
}

func (s *stubDocSearchService) SearchPage(_ context.Context, _ string, limit, offset int) ([]map[string]any, int64, error) {
	if offset >= len(s.rows) {
		return []map[string]any{}, int64(len(s.rows)), nil
	}
	return s.rows[offset:min(offset+limit, len(s.rows))], int64(len(s.rows)), nil
}
