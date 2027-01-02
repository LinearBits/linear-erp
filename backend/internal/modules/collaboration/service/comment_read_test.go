package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// recordStub holds the records each caller can fetch in their scope.
type recordStub map[string]map[string]any

func (r recordStub) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if row, ok := r[strings.ToLower(entity)+"/"+id]; ok {
		return row, nil
	}
	return nil, apperr.NotFound(entity, id)
}

// taskReaders may view tasks, and of them only the rows not marked hidden.
type taskReaders struct {
	authztest.DenyAll
	viewTasks bool
}

func (a taskReaders) CheckPermission(_ context.Context, resource, action string) error {
	if a.viewTasks && strings.EqualFold(resource, "task") && action == "view" {
		return nil
	}
	return apperr.Forbidden("no")
}

func (taskReaders) PassesDataScope(_ context.Context, _ string, item map[string]any) bool {
	return item["hidden"] != true
}

func TestCommentsFollowTheRecordsReadRights(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	records := recordStub{
		"task/t-open":   {"id": "t-open"},
		"task/t-hidden": {"id": "t-hidden", "hidden": true},
	}
	reader := newCommentReadService(NewCommentService(deps), records, taskReaders{viewTasks: true})
	outsider := newCommentReadService(NewCommentService(deps), records, taskReaders{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1", Role: "staff"})

	created, err := reader.Create(ctx, map[string]any{
		"content": "on the open task", "entity_type": "task", "entity_id": "t-open",
		"linked_entity_type": "invoice", "linked_entity_id": "inv-9",
	})
	if err != nil {
		t.Fatalf("comment on a readable task: %v", err)
	}
	if created["linked_entity_type"] != "task" || created["linked_entity_id"] != "t-open" {
		t.Fatalf("a comment links the record it is on, got %#v", created)
	}
	id := convID(created["id"])

	for name, data := range map[string]map[string]any{
		"outside the data scope": {"content": "x", "entity_type": "task", "entity_id": "t-hidden"},
		"no such record":         {"content": "x", "entity_type": "task", "entity_id": "t-none"},
		"no view right":          {"content": "x", "entity_type": "invoice", "entity_id": "inv-9"},
	} {
		if _, err := reader.Create(ctx, data); err == nil {
			t.Errorf("comment %s was posted", name)
		}
	}

	onOpen := map[string]any{"entity_type": "task", "entity_id": "t-open"}
	if rows, _, err := reader.List(ctx, onOpen, 50, 0); err != nil || len(rows) != 1 {
		t.Fatalf("reader list = %d rows, err %v; want the one comment", len(rows), err)
	}
	if rows, _, err := outsider.List(ctx, onOpen, 50, 0); err != nil || len(rows) != 0 {
		t.Fatalf("a caller without task:view listed %d comments (err %v)", len(rows), err)
	}
	if _, err := outsider.Get(ctx, id); !apperr.IsNotFound(err) {
		t.Fatalf("a caller without task:view read the comment: %v", err)
	}
	if _, err := outsider.Update(ctx, id, map[string]any{"is_pinned": true}); !apperr.IsNotFound(err) {
		t.Fatalf("a caller without task:view pinned the comment: %v", err)
	}
	if err := outsider.Delete(ctx, id); !apperr.IsNotFound(err) {
		t.Fatalf("a caller without task:view deleted the comment: %v", err)
	}

	// A list naming no record keeps to the caller's own comments.
	someoneElse := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u2", TenantID: "t1", CompanyID: "c1", Role: "staff"})
	if rows, _, err := reader.List(someoneElse, map[string]any{}, 50, 0); err != nil || len(rows) != 0 {
		t.Fatalf("an unfiltered list showed another person's comments: %d rows, err %v", len(rows), err)
	}
	if rows, _, err := reader.List(ctx, map[string]any{}, 50, 0); err != nil || len(rows) != 1 {
		t.Fatalf("the author's unfiltered list = %d rows, err %v; want their comment", len(rows), err)
	}
}

// searchStub serves stored search pages over rows.
type searchStub struct {
	crud.Service
	rows []map[string]any
}

func (s searchStub) SearchPage(_ context.Context, _ string, limit, offset int) ([]map[string]any, int64, error) {
	if offset >= len(s.rows) {
		return []map[string]any{}, int64(len(s.rows)), nil
	}
	return s.rows[offset:min(offset+limit, len(s.rows))], int64(len(s.rows)), nil
}

func TestCommentSearchTotalCountsOnlyReadableComments(t *testing.T) {
	var rows []map[string]any
	for i := range 6 {
		task := "t-open"
		if i%2 == 1 {
			task = "t-hidden"
		}
		rows = append(rows, map[string]any{"id": i, "entity_type": "task", "entity_id": task})
	}
	records := recordStub{"task/t-open": {"id": "t-open"}, "task/t-hidden": {"id": "t-hidden", "hidden": true}}
	svc := newCommentReadService(searchStub{rows: rows}, records, taskReaders{viewTasks: true})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1", Role: "staff"})

	first, total, err := svc.SearchPage(ctx, "x", 2, 0)
	if err != nil || total != 3 || len(first) != 2 || first[0]["id"] != 0 || first[1]["id"] != 2 {
		t.Fatalf("first page = %v total %d err %v; want comments 0 and 2 of 3 readable", first, total, err)
	}
	second, total, err := svc.SearchPage(ctx, "x", 2, 2)
	if err != nil || total != 3 || len(second) != 1 || second[0]["id"] != 4 {
		t.Fatalf("second page = %v total %d err %v; want comment 4 of 3 readable", second, total, err)
	}
}

// A comment on a Document must check DocumentReadService (not raw deps.CRUD)
// and past-scanCap SearchPage pagination must resume at scanned + (offset - len(readable)).
func TestNewCommentReadServiceConsultsRegisteredCRUDAndResumesPastScanCap(t *testing.T) {
	prev := crud.DefaultRegistry()
	reg := crud.NewServiceRegistry()
	hiddenDocSvc := stubDocReader{rows: map[string]map[string]any{}}
	reg.Register("Document", hiddenDocSvc)
	crud.SetDefaultRegistryForTest(reg)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(prev) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Document", map[string]any{"id": "secret-doc", "tenant_id": "t1", "company_id": "c1", "title": "Secret", "status": "draft", "is_public": false})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	comments := NewCommentReadService(deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1", Role: "viewer"})

	if _, err := comments.Create(ctx, map[string]any{"content": "leak", "entity_type": "Document", "entity_id": "secret-doc"}); err == nil {
		t.Fatal("comment on hidden Document was allowed via raw CRUD bypass")
	}

	// Build 1020 rows so SearchPage exceeds commentSearchScanCap (1000) with 25 readable items inside scanCap
	// and additional readable items beyond scanCap; page with offset=30 must not skip or loop back to 0..999.
	allRows := make([]map[string]any, 1040)
	for i := range allRows {
		task := "t-hidden"
		if i < 25 || i >= 1000 {
			task = "t-open"
		}
		allRows[i] = map[string]any{"id": i, "entity_type": "task", "entity_id": task}
	}
	records := recordStub{"task/t-open": {"id": "t-open"}, "task/t-hidden": {"id": "t-hidden", "hidden": true}}
	svc := newCommentReadService(searchStub{rows: allRows}, records, taskReaders{viewTasks: true})
	got, _, err := svc.SearchPage(ctx, "x", 5, 30)
	if err != nil || len(got) != 5 || got[0]["id"] != 1005 {
		t.Fatalf("past-cap SearchPage(limit=5, offset=30) = %v (err %v), want starting at id 1005", got, err)
	}
}

type stubDocReader struct {
	crud.Service
	rows map[string]map[string]any
}

func (s stubDocReader) Get(_ context.Context, id string) (map[string]any, error) {
	if row, ok := s.rows[id]; ok {
		return row, nil
	}
	return nil, apperr.NotFound("Document", id)
}
