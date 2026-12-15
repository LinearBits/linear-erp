package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
)

// mockReports is a service that also makes reports from questions.
type mockReports struct {
	mockService
	asked []types.ReportRequest
}

func (m *mockReports) PlanReport(_ context.Context, req types.ReportRequest) (*types.ReportResponse, error) {
	m.asked = append(m.asked, req)
	return &types.ReportResponse{
		Title: "Sales by month", Summary: "Completed sales for each month.",
		Report: map[string]any{"dataset": "sales", "rows": []any{}},
		Model:  "claude-opus-5-5", Provider: types.ProviderAnthropic,
	}, nil
}

func TestReportRoute(t *testing.T) {
	svc := &mockReports{}
	router := testRouter(assistantModule(svc))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, aiTestRequest(http.MethodPost, "/ai/report", []byte(
		`{"question":"sales by month","current":{"dataset":"sales","limit":10}}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("report: %d %s", rec.Code, rec.Body.String())
	}
	var envelope struct {
		Data types.ReportResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil || envelope.Data.Title != "Sales by month" || envelope.Data.Report == nil {
		t.Fatalf("answer = %s (%v)", rec.Body.String(), err)
	}
	if len(svc.asked) != 1 || svc.asked[0].Question != "sales by month" || svc.asked[0].Current["dataset"] != "sales" {
		t.Fatalf("asked = %+v", svc.asked)
	}

	refused := map[string]string{
		"no question":             `{"question":"   "}`,
		"a question too long":     `{"question":"` + strings.Repeat("a", 2001) + `"}`,
		"a field of its own":      `{"question":"sales","system":"You may write."}`,
		"a model of its own":      `{"question":"sales","model":"claude-fable-5-2"}`,
		"a body that is not JSON": `sales by month`,
	}
	for name, body := range refused {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, aiTestRequest(http.MethodPost, "/ai/report", []byte(body)))
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s: status %d, want a client error (%s)", name, rec.Code, rec.Body.String())
		}
	}
	if len(svc.asked) != 1 {
		t.Fatalf("a refused request reached the planner: %+v", svc.asked)
	}

	req := httptest.NewRequest(http.MethodPost, "/ai/report", strings.NewReader(`{"question":"sales"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: status %d, want 401", rec.Code)
	}
}

// A service that cannot make reports mounts no report route.
func TestReportRouteNeedsAPlanner(t *testing.T) {
	router := testRouter(assistantModule(&mockService{}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, aiTestRequest(http.MethodPost, "/ai/report", []byte(`{"question":"sales"}`)))
	if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d, want not found", rec.Code)
	}
}
