//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The HR onboarding hub stores each employee's checklist item as a Task linked
// with linked_entity_type "EmployeeOnboarding" (frontend lib/data/queries/onboarding.ts).
func TestEmployeeOnboardingTasksHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	repo := repository.NewPostgresEntityRepository(db)
	handler := flowEntityHandler(tenantID, companyID, repo)
	otherCompany := flowEntityHandler(tenantID, testutil.FlowTestCompanyID2, repo)

	employeeA := "it-onb-emp-" + uuid.NewString()
	employeeB := "it-onb-emp-" + uuid.NewString()
	create := func(employeeID, title string) string {
		t.Helper()
		resp := doEntityPostIT(t, handler, "/Task/", map[string]any{
			"company_id":         companyID,
			"title":              title,
			"status":             "todo",
			"linked_entity_type": "EmployeeOnboarding",
			"linked_entity_id":   employeeID,
			"linked_entity_name": "Onboarding Test",
		})
		if resp.Code != http.StatusOK && resp.Code != http.StatusCreated {
			t.Fatalf("create onboarding task: %d %s", resp.Code, resp.Body.String())
		}
		row := decodeFlowData(t, resp)
		id, _ := row["id"].(string)
		if id == "" {
			t.Fatalf("create onboarding task returned no id: %#v", row)
		}
		return id
	}
	contractID := create(employeeA, "Sign contract")
	laptopID := create(employeeB, "Laptop handover")

	filterWith := func(h http.Handler, ids []string, extra map[string]any) []map[string]any {
		t.Helper()
		filters := map[string]any{
			"linked_entity_type": "EmployeeOnboarding",
			"linked_entity_id":   map[string]any{"$in": ids},
		}
		for key, value := range extra {
			filters[key] = value
		}
		resp := doEntityPostIT(t, h, "/Task/filter", map[string]any{
			"filters": filters,
			"fields":  []string{"id", "company_id", "title", "status", "linked_entity_id", "created_at"},
			"sort":    "created_at",
			"limit":   500,
		})
		if resp.Code != http.StatusOK {
			t.Fatalf("filter onboarding tasks: %d %s", resp.Code, resp.Body.String())
		}
		return decodeFlowRows(t, resp)
	}
	filter := func(h http.Handler, ids []string) []map[string]any {
		t.Helper()
		return filterWith(h, ids, nil)
	}

	rows := filter(handler, []string{employeeA, employeeB})
	if len(rows) != 2 {
		t.Fatalf("expected both employees' onboarding tasks, got %#v", rows)
	}
	for _, row := range rows {
		if row["linked_entity_id"] == nil || row["status"] != "todo" {
			t.Fatalf("filter projection must carry linked_entity_id and status: %#v", row)
		}
	}

	if resp := doEntityRequestIT(t, handler, http.MethodPut, "/Task/"+contractID, map[string]any{"status": "completed"}); resp.Code != http.StatusOK {
		t.Fatalf("complete onboarding task: %d %s", resp.Code, resp.Body.String())
	}
	rows = filter(handler, []string{employeeA})
	if len(rows) != 1 || rows[0]["status"] != "completed" {
		t.Fatalf("expected completed contract task, got %#v", rows)
	}

	if got := filter(otherCompany, []string{employeeA, employeeB}); len(got) != 0 {
		t.Fatalf("another company must not see these onboarding tasks: %#v", got)
	}
	if resp := doEntityRequestIT(t, otherCompany, http.MethodPut, "/Task/"+contractID, map[string]any{"status": "todo"}); resp.Code == http.StatusOK {
		t.Fatalf("another company must not update this onboarding task: %s", resp.Body.String())
	}

	// The Task Manager archives a task, shows it again behind "Show archived"
	// (include_archived) and restores it.
	if resp := doEntityRequestIT(t, handler, http.MethodPost, "/Task/"+laptopID+"/archive", nil); resp.Code != http.StatusOK {
		t.Fatalf("archive task: %d %s", resp.Code, resp.Body.String())
	}
	if got := filter(handler, []string{employeeB}); len(got) != 0 {
		t.Fatalf("an archived task must leave the default list: %#v", got)
	}
	if got := filterWith(handler, []string{employeeB}, map[string]any{"include_archived": true}); len(got) != 1 {
		t.Fatalf("include_archived must list the archived task, got %#v", got)
	}
	if resp := doEntityRequestIT(t, handler, http.MethodPost, "/Task/"+laptopID+"/restore", nil); resp.Code != http.StatusOK {
		t.Fatalf("restore task: %d %s", resp.Code, resp.Body.String())
	}
	if got := filter(handler, []string{employeeB}); len(got) != 1 {
		t.Fatalf("a restored task must be listed again: %#v", got)
	}

	if resp := doEntityRequestIT(t, handler, http.MethodDelete, "/Task/"+contractID, nil); resp.Code != http.StatusOK && resp.Code != http.StatusNoContent {
		t.Fatalf("remove onboarding task: %d %s", resp.Code, resp.Body.String())
	}
	if rows = filter(handler, []string{employeeA}); len(rows) != 0 {
		t.Fatalf("removed task still listed: %#v", rows)
	}
}

func doEntityRequestIT(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw := []byte("{}")
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			t.Fatalf("marshal: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeFlowData(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	if data, ok := body["data"].(map[string]any); ok {
		return data
	}
	return body
}

func decodeFlowRows(t *testing.T, rec *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	var body any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	if m, ok := body.(map[string]any); ok {
		if d, ok := m["data"]; ok {
			body = d
		}
		if m2, ok := body.(map[string]any); ok {
			if items, ok := m2["items"]; ok {
				body = items
			}
		}
	}
	list, _ := body.([]any)
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if row, ok := item.(map[string]any); ok {
			out = append(out, row)
		}
	}
	return out
}
