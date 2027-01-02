package loyaltyhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	loyaltytypes "github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// mockLoyaltyService satisfies loyaltytypes.Service for handler tests.
type mockLoyaltyService struct {
	crud.Service
	awardCalled  bool
	takeBack     float64
	lastCustomer string
	lastRefType  string
	lastRefID    string
}

func (m *mockLoyaltyService) Ledgers() crud.Service { return m }

func (m *mockLoyaltyService) AwardPoints(_ context.Context, _, customerID string, _ float64, refType, refID string) error {
	m.awardCalled = true
	m.lastCustomer = customerID
	m.lastRefType = refType
	m.lastRefID = refID
	return nil
}

func (m *mockLoyaltyService) RedeemPoints(_ context.Context, _, customerID string, _ float64, refType, refID string) error {
	m.lastCustomer = customerID
	m.lastRefType = refType
	m.lastRefID = refID
	return nil
}

func (m *mockLoyaltyService) MoveToTier(context.Context, string, string, string) error { return nil }

func (m *mockLoyaltyService) TakeBackPoints(_ context.Context, _, customerID string, points float64, refType, refID string) error {
	m.takeBack = points
	m.lastCustomer = customerID
	m.lastRefType = refType
	m.lastRefID = refID
	return nil
}

func (m *mockLoyaltyService) ReverseSale(_ context.Context, _, _, _ string) error {
	return nil
}

func (m *mockLoyaltyService) ReverseDocument(_ context.Context, _, _, _, _, _ string) error {
	return nil
}

func (m *mockLoyaltyService) ReverseReturn(_ context.Context, _, _, _, _ string, _ float64, _ bool) error {
	return nil
}

func (m *mockLoyaltyService) ReverseDocumentReturn(_ context.Context, _, _, _, _, _, _ string, _ float64, _ bool) error {
	return nil
}

func (m *mockLoyaltyService) RestoreVoidedCreditNotePoints(_ context.Context, _, _, _, _ string) error {
	return nil
}

func (m *mockLoyaltyService) RestoreReturnPoints(_ context.Context, _, _, _, _ string, _ float64) (float64, error) {
	return 0, nil
}

func (m *mockLoyaltyService) GetBalance(_ context.Context, _, customerID string) (*loyaltytypes.LoyaltyAccount, error) {
	m.lastCustomer = customerID
	return &loyaltytypes.LoyaltyAccount{}, nil
}

func loyaltyRouter(svc *mockLoyaltyService) *chi.Mux {
	r := chi.NewRouter()
	r.Route("/loyalty", func(r chi.Router) {
		NewRoutes(svc, authztest.RealAuthorizationPort()).Mount(r)
	})
	return r
}

func TestHandleGetBalance_Unauthenticated(t *testing.T) {
	router := loyaltyRouter(&mockLoyaltyService{})

	r := httptest.NewRequest(http.MethodGet, "/loyalty/points/customer-1", nil)
	// No context scope — no role → 401.

	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for unauthenticated request, got %d", w.Code)
	}
}

func TestHandleGetBalance_Authenticated(t *testing.T) {
	router := loyaltyRouter(&mockLoyaltyService{})

	r := httptest.NewRequest(http.MethodGet, "/loyalty/points/customer-1", nil)
	r = r.WithContext(testutil.AdminContext(t))

	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for authenticated request, got %d (body: %s)", w.Code, w.Body.String())
	}
}

func TestHandleAwardPoints_Unauthenticated(t *testing.T) {
	router := loyaltyRouter(&mockLoyaltyService{})

	body := `{"customer_id":"c1","points":50,"reference_type":"manual","reference_id":"s1"}`
	r := httptest.NewRequest(http.MethodPost, "/loyalty/award", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	// No role in context → 401.

	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for unauthenticated request, got %d", w.Code)
	}
}

func TestHandleAwardPoints_Authenticated(t *testing.T) {
	svc := &mockLoyaltyService{}
	router := loyaltyRouter(svc)

	body := `{"customer_id":"c1","points":50,"reference_type":"manual","reference_id":"s1"}`
	r := httptest.NewRequest(http.MethodPost, "/loyalty/award", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r = r.WithContext(testutil.AdminContext(t))

	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for authenticated request, got %d (body: %s)", w.Code, w.Body.String())
	}
	if !svc.awardCalled {
		t.Error("expected AwardPoints to be called")
	}
}

func TestHandleAwardPoints_ReservedReference(t *testing.T) {
	for _, refType := range []string{"sale", "SALE", "return", "LOYALTY_REWARD"} {
		for _, path := range []string{"/loyalty/award", "/loyalty/redeem"} {
			svc := &mockLoyaltyService{}
			body := `{"customer_id":"c1","points":50,"reference_type":"` + refType + `","reference_id":"s1"}`
			r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r = r.WithContext(testutil.AdminContext(t))
			w := httptest.NewRecorder()
			loyaltyRouter(svc).ServeHTTP(w, r)
			if w.Code != http.StatusBadRequest || svc.awardCalled {
				t.Errorf("%s %s: status %d awardCalled %v, want 400 and no call", path, refType, w.Code, svc.awardCalled)
			}
		}
	}
}

// Taking points back is its own route: it never awards, and a sale's or a
// return's points are not taken back by hand.
func TestHandleTakeBackPoints(t *testing.T) {
	post := func(body string) (*mockLoyaltyService, int) {
		svc := &mockLoyaltyService{}
		r := httptest.NewRequest(http.MethodPost, "/loyalty/take-back", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r = r.WithContext(testutil.AdminContext(t))
		w := httptest.NewRecorder()
		loyaltyRouter(svc).ServeHTTP(w, r)
		return svc, w.Code
	}
	svc, code := post(`{"customer_id":"c1","points":30,"reference_type":"MANUAL","reference_id":"TKT-1#a"}`)
	if code != http.StatusOK || svc.takeBack != 30 || svc.awardCalled {
		t.Fatalf("take back: status %d, took %v, awarded %v", code, svc.takeBack, svc.awardCalled)
	}
	for _, body := range []string{
		`{"customer_id":"c1","points":-5,"reference_type":"MANUAL","reference_id":"x"}`,
		`{"customer_id":"c1","points":5,"reference_type":"MANUAL"}`,
		`{"customer_id":"c1","points":5,"reference_type":"SALE","reference_id":"s1"}`,
	} {
		if svc, code := post(body); code != http.StatusBadRequest || svc.takeBack != 0 {
			t.Errorf("%s: status %d, took %v; want 400 and no call", body, code, svc.takeBack)
		}
	}
}

func TestRoutesTrimIdentifiersAndRejectWhitespace(t *testing.T) {
	svc := &mockLoyaltyService{}
	router := loyaltyRouter(svc)

	req := httptest.NewRequest(http.MethodGet, "/loyalty/points/%20%20%20", nil).WithContext(testutil.AdminContext(t))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || svc.lastCustomer != "" {
		t.Fatalf("whitespace balance path: status %d customer=%q", w.Code, svc.lastCustomer)
	}

	req = httptest.NewRequest(http.MethodGet, "/loyalty/points/%20cust-9%20", nil).WithContext(testutil.AdminContext(t))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || svc.lastCustomer != "cust-9" {
		t.Fatalf("trimmed balance path: status %d customer=%q", w.Code, svc.lastCustomer)
	}

	for _, path := range []string{"/loyalty/award", "/loyalty/redeem", "/loyalty/take-back"} {
		bad := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"customer_id":"   ","points":10,"reference_type":"manual","reference_id":"r1"}`))
		bad.Header.Set("Content-Type", "application/json")
		bad = bad.WithContext(testutil.AdminContext(t))
		bw := httptest.NewRecorder()
		router.ServeHTTP(bw, bad)
		if bw.Code != http.StatusBadRequest {
			t.Fatalf("%s blank customer_id: status %d, want 400", path, bw.Code)
		}

		goodSvc := &mockLoyaltyService{}
		good := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"customer_id":" c1 ","points":10,"reference_type":" goodwill ","reference_id":" ref-1 "}`))
		good.Header.Set("Content-Type", "application/json")
		good = good.WithContext(testutil.AdminContext(t))
		gw := httptest.NewRecorder()
		loyaltyRouter(goodSvc).ServeHTTP(gw, good)
		if gw.Code != http.StatusOK || goodSvc.lastCustomer != "c1" || goodSvc.lastRefType != "goodwill" || goodSvc.lastRefID != "ref-1" {
			t.Fatalf("%s trimmed request: status %d got (%q,%q,%q)", path, gw.Code, goodSvc.lastCustomer, goodSvc.lastRefType, goodSvc.lastRefID)
		}
	}
}
