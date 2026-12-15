package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
)

// mockBills is a service that also reads supplier bills.
type mockBills struct {
	mockService
	asked []types.BillExtractRequest
}

func (m *mockBills) ExtractBill(_ context.Context, req types.BillExtractRequest) (*types.BillExtractResponse, error) {
	m.asked = append(m.asked, req)
	return &types.BillExtractResponse{
		Bill:   types.ExtractedBill{IsBill: true, SupplierName: "Nile Paper", Lines: []types.ExtractedBillLine{}, Uncertain: []string{}},
		Checks: []types.BillCheck{}, Model: "claude-opus-5-5", Provider: types.ProviderAnthropic,
	}, nil
}

func TestBillRoute(t *testing.T) {
	svc := &mockBills{}
	router := testRouter(assistantModule(svc))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, aiTestRequest(http.MethodPost, "/ai/bill", []byte(`{"file_key":"t/c/3f2b8c1e-9a4d-4e6f-8b7a-1c2d3e4f5a6b.pdf"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"supplier_name":"Nile Paper"`) {
		t.Fatalf("bill: %d %s", rec.Code, rec.Body.String())
	}
	if len(svc.asked) != 1 || svc.asked[0].FileKey != "t/c/3f2b8c1e-9a4d-4e6f-8b7a-1c2d3e4f5a6b.pdf" {
		t.Fatalf("asked = %+v", svc.asked)
	}

	for name, body := range map[string]string{
		"no key":                  `{"file_key":"  "}`,
		"the file itself":         `{"file_key":"k","data":"JVBERi0="}`,
		"a model of its own":      `{"file_key":"k","model":"claude-fable-5-2"}`,
		"a body that is not JSON": `bill.pdf`,
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, aiTestRequest(http.MethodPost, "/ai/bill", []byte(body)))
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s: status %d, want a client error (%s)", name, rec.Code, rec.Body.String())
		}
	}
	if len(svc.asked) != 1 {
		t.Fatalf("a refused request reached the reader: %+v", svc.asked)
	}

	req := httptest.NewRequest(http.MethodPost, "/ai/bill", strings.NewReader(`{"file_key":"k"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: status %d, want 401", rec.Code)
	}
}

// A service that cannot read bills mounts no bill route.
func TestBillRouteNeedsAReader(t *testing.T) {
	router := testRouter(assistantModule(&mockService{}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, aiTestRequest(http.MethodPost, "/ai/bill", []byte(`{"file_key":"k"}`)))
	if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d, want not found", rec.Code)
	}
}
