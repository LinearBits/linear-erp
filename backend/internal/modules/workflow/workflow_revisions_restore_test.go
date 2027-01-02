package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// revisionPool holds the workflow of updatableWorkflowPool plus one revision of
// revisionOf, and counts how often revisions are read.
type revisionPool struct {
	updatableWorkflowPool
	revisionOf    string
	revisionReads int
}

func scanWorkflowRevision(resourceID string) func(dest ...any) error {
	return func(dest ...any) error {
		*(dest[0].(*string)) = "rev-1"
		*(dest[1].(*string)) = "t1"
		*(dest[2].(*string)) = "c1"
		*(dest[3].(*coderevision.ScopeLevel)) = coderevision.ScopeCompany
		*(dest[4].(*string)) = coderevision.ResourceWorkflow
		*(dest[5].(*string)) = resourceID
		*(dest[6].(*int)) = 3
		*(dest[7].(*json.RawMessage)) = json.RawMessage(`{"name":"Restored","trigger":"manual","nodes":[],"edges":[]}`)
		*(dest[10].(*coderevision.RevisionStatus)) = coderevision.StatusPublished
		*(dest[18].(*time.Time)) = storedWorkflowVersion
		return nil
	}
}

func (p *revisionPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	// A restore of a live workflow records the version it puts live: nothing
	// is published or pending approval yet, and it is the first version.
	if strings.Contains(sql, "FROM code_revisions") && (strings.Contains(sql, "status = 'published'") || strings.Contains(sql, "pending_approval") || strings.Contains(sql, "pending")) {
		return mockRow{scanFunc: func(...any) error { return pgx.ErrNoRows }}
	}
	if strings.Contains(sql, "MAX(revision_number)") {
		return mockRow{scanFunc: func(dest ...any) error { *(dest[0].(*int)) = 1; return nil }}
	}
	if strings.Contains(sql, "FROM code_revisions") {
		p.revisionReads++
		return mockRow{scanFunc: scanWorkflowRevision(p.revisionOf)}
	}
	// A reader who is not the owner does not see the private workflow.
	if strings.Contains(sql, "FROM workflows") && strings.Contains(sql, "workflow_shares") {
		return mockRow{scanFunc: func(...any) error { return pgx.ErrNoRows }}
	}
	return p.updatableWorkflowPool.QueryRow(ctx, sql, args...)
}

func (p *revisionPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "FROM code_revisions") {
		p.revisionReads++
		return &sliceRows{scan: scanWorkflowRevision(p.revisionOf)}, nil
	}
	if strings.Contains(sql, "FROM workflows") && !strings.Contains(sql, "workflow_shares") {
		return &documentRows{rows: [][]any{{p.revisionOf, "Visible"}}}, nil
	}
	return &sliceRows{done: true}, nil
}

func restoreDraftRequest(body string) *http.Request {
	return withDelegateParams(
		delegateAdminRequest(http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-1/restore-draft", body),
		"tenantId", "t1", "id", "wf-1", "revisionId", "rev-1",
	)
}

// Restoring a revision overwrites the draft. It used to do so without saying
// which version it replaced, silently discarding an edit made in the
// meantime; it now takes the version like every other write.
func TestRestoreWorkflowDraft_IsAVersionedWrite(t *testing.T) {
	pool := &revisionPool{revisionOf: "wf-1"}
	h := newDelegateTestHandler(t, txPool{pool})
	restore := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.RestoreWorkflowDraftRevision(rec, restoreDraftRequest(body))
		return rec
	}

	if rec := restore(``); rec.Code != http.StatusBadRequest {
		t.Fatalf("restore without a version: status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	rec := restore(`{"version":"2026-10-05T07:00:00Z"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"version":"2026-10-05T08:00:00.123456Z"`) {
		t.Fatalf("restore based on a stale version: status=%d body=%s, want 409 naming the current version", rec.Code, rec.Body.String())
	}
	if len(pool.execs) != 0 {
		t.Fatalf("a refused restore wrote to the database: %v", pool.execs)
	}

	rec = restore(`{"version":"2026-10-05T08:00:00.123456Z"}`)
	if rec.Code != http.StatusOK || !pool.wrote("UPDATE workflows") {
		t.Fatalf("status=%d body=%s statements=%v, want the revision written", rec.Code, rec.Body.String(), pool.execs)
	}
	var body struct {
		Data struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Data.Name != "Restored" {
		t.Fatalf("response = %s, want the restored workflow", rec.Body.String())
	}
}

func TestRestoreWorkflowDraft_RevisionOfAnotherWorkflowIsNotFound(t *testing.T) {
	pool := &revisionPool{revisionOf: "wf-other"}
	h := newDelegateTestHandler(t, txPool{pool})
	rec := httptest.NewRecorder()
	h.RestoreWorkflowDraftRevision(rec, restoreDraftRequest(`{"version":"2026-10-05T08:00:00.123456Z"}`))

	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "workflow revision not found") {
		t.Fatalf("status=%d body=%s, want 404 workflow revision not found", rec.Code, rec.Body.String())
	}
	if len(pool.execs) != 0 {
		t.Fatalf("a revision of another workflow was written: %v", pool.execs)
	}
}

// A revision carries the whole graph of its workflow. Listing revisions used
// to skip the workflow lookup, so anyone with workflow:view could read the
// graph of another user's private workflow through its revisions.
func TestListWorkflowRevisions_AppliesPrivateVisibility(t *testing.T) {
	pool := &revisionPool{revisionOf: "wf-1"}
	svc := newDelegateTestHandler(t, pool).svc()

	stranger := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier",
	})
	revisions, err := svc.ListWorkflowRevisions(stranger, "wf-1")
	if !apperr.IsNotFound(err) || len(revisions) != 0 {
		t.Fatalf("revisions=%v err=%v, want workflow not found", revisions, err)
	}
	if pool.revisionReads != 0 {
		t.Fatal("the revisions of a workflow the caller cannot open were read")
	}

	revisions, err = svc.ListWorkflowRevisions(extendedDelegateCtx(), "wf-1")
	if err != nil || len(revisions) != 1 || revisions[0].ID != "rev-1" {
		t.Fatalf("revisions=%v err=%v, want the workflow's revision for a user who can open it", revisions, err)
	}
}

// Rejecting a revision and asking for its live restore both answer with the
// revision, graph included. They skipped the workflow lookup the list makes, so
// a user who cannot open a private workflow could read its graph, and reject
// its pending change, with a revision id.
func TestRejectAndLiveRestore_ApplyPrivateVisibility(t *testing.T) {
	pool := &revisionPool{revisionOf: "wf-1"}
	svc := newDelegateTestHandler(t, pool).svc()
	stranger := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier",
	})

	if rev, err := svc.RejectWorkflowRevision(stranger, "wf-1", "rev-1", "no"); !apperr.IsNotFound(err) || rev != nil {
		t.Fatalf("reject: revision=%v err=%v, want workflow not found", rev, err)
	}
	if rev, err := svc.WithdrawWorkflowRevision(stranger, "wf-1", "rev-1", ""); !apperr.IsNotFound(err) || rev != nil {
		t.Fatalf("take back: revision=%v err=%v, want workflow not found", rev, err)
	}
	if rev, err := svc.RequestWorkflowLiveRestore(stranger, "wf-1", "rev-1", ""); !apperr.IsNotFound(err) || rev != nil {
		t.Fatalf("live restore: revision=%v err=%v, want workflow not found", rev, err)
	}
	if pool.revisionReads != 0 || len(pool.execs) != 0 {
		t.Fatalf("revision reads=%d writes=%v for a workflow the caller cannot open", pool.revisionReads, pool.execs)
	}
}

// The changes that wait for approval are listed across all workflows, and each
// carries its graph: one of somebody's private workflow is not listed.
func TestListPendingWorkflowRevisions_LeavesOutWhatTheCallerCannotOpen(t *testing.T) {
	h := newDelegateTestHandler(t, &revisionPool{revisionOf: "wf-1"})
	stranger := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier",
	})
	for name, tc := range map[string]struct {
		ctx  context.Context
		want int
	}{
		"somebody who cannot open it": {stranger, 0},
		"somebody who can":            {extendedDelegateCtx(), 1},
	} {
		pending, err := h.svc().ListPendingWorkflowRevisions(tc.ctx)
		if err != nil || len(pending) != tc.want {
			t.Errorf("%s: revisions = %+v, %v; want %d", name, pending, err, tc.want)
		}
	}

	rec := httptest.NewRecorder()
	h.ListPendingWorkflowRevisions(rec, withDelegateParams(
		delegateAdminRequest(http.MethodGet, "/tenants/t1/workflows/revisions/pending", ""), "tenantId", "t1",
	))
	var answer struct{ Data ListRevisionsResponse }
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	if listed := answer.Data.Revisions; rec.Code != http.StatusOK || len(listed) != 1 || listed[0].ResourceID != "wf-1" {
		t.Errorf("status %d, body %s, want the change of the workflow", rec.Code, rec.Body)
	}
}
