package giftcardshttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	giftcardstypes "github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func TestProtectedRouteRequiresAuth(t *testing.T) {
	r := chi.NewRouter()
	r.Route("/giftcards", func(r chi.Router) {
		NewRoutes(nil, authztest.RealAuthorizationPort()).Mount(r)
	})

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/giftcards/issue"},
		{http.MethodPost, "/giftcards/load/CODE"},
		{http.MethodGet, "/giftcards/balance/CODE"},
		{http.MethodGet, "/giftcards/outstanding"},
		{http.MethodPost, "/giftcards/breakage"},
		{http.MethodPost, "/giftcards/breakage/reviewed"},
		{http.MethodPost, "/giftcards/verify"},
		{http.MethodPost, "/giftcards/reset-pin/card-1"},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401 without auth, got %d (body: %s)", rec.Code, rec.Body.String())
			}
		})
	}
}

type routingGiftCardService struct {
	giftcardstypes.Service
	operation, identifier, tenantID string
	review                          giftcardstypes.BreakageReview
}

func (s *routingGiftCardService) LoadCard(_ context.Context, tenantID string, req giftcardstypes.LoadRequest) (*giftcardstypes.LoadResult, error) {
	s.operation, s.identifier, s.tenantID = "load", req.Code, tenantID
	return &giftcardstypes.LoadResult{Card: &giftcardstypes.GiftCard{Code: req.Code}}, nil
}

func (s *routingGiftCardService) ReplaceCard(_ context.Context, _ string, req giftcardstypes.ReplaceCardRequest) (*giftcardstypes.ReplaceCardResult, error) {
	card := &giftcardstypes.GiftCard{Base: giftcardstypes.Base{ID: "new-" + req.CardID}}
	return &giftcardstypes.ReplaceCardResult{Replaced: &giftcardstypes.GiftCard{Base: giftcardstypes.Base{ID: req.CardID}}, Card: card}, nil
}

func (s *routingGiftCardService) ResetPIN(_ context.Context, tenantID string, req giftcardstypes.ResetPINRequest) (*giftcardstypes.ResetPINResult, error) {
	s.operation, s.identifier, s.tenantID = "reset", req.CardID, tenantID
	return &giftcardstypes.ResetPINResult{Card: &giftcardstypes.GiftCard{Base: giftcardstypes.Base{ID: req.CardID}}}, nil
}

type routingGiftCardAuth struct {
	plugincaps.AuthorizationPort
	resource, action string
}

func (a *routingGiftCardAuth) CheckPermission(_ context.Context, resource, action string) error {
	a.resource, a.action = resource, action
	return nil
}

func TestLoadAndResetPINDispatchIndependently(t *testing.T) {
	svc, auth := &routingGiftCardService{}, &routingGiftCardAuth{}
	r := chi.NewRouter()
	r.Route("/giftcards", func(r chi.Router) { NewRoutes(svc, auth).Mount(r) })
	for _, tc := range []struct{ path, body, operation, identifier string }{
		{"/giftcards/load/reset-pin", `{"amount":10,"reference_type":"manual","reference_id":"ref-1"}`, "load", "reset-pin"},
		{"/giftcards/reset-pin/load", `{}`, "reset", "load"},
	} {
		t.Run(tc.operation, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req = req.WithContext(testutil.ScopedContext(t, "t1", "c1", "u1", "manager"))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || svc.operation != tc.operation || svc.identifier != tc.identifier || svc.tenantID != "t1" {
				t.Fatalf("status=%d operation=%s identifier=%s tenant=%s body=%s", rec.Code, svc.operation, svc.identifier, svc.tenantID, rec.Body.String())
			}
			if auth.resource != "giftcard" || auth.action != plugincaps.ActionEdit {
				t.Fatalf("unexpected authorization: %s:%s", auth.resource, auth.action)
			}
		})
	}
}

func (s *routingGiftCardService) OutstandingSummary(_ context.Context, tenantID string) (*giftcardstypes.OutstandingSummary, error) {
	s.operation, s.tenantID = "outstanding", tenantID
	return &giftcardstypes.OutstandingSummary{Currency: "EGP", Outstanding: 800, Cards: 5, ExpiredValue: 35, ExpiredCards: 2}, nil
}

// The figure is read with view permission and comes from the service's one
// definition of what is still owed.
func TestOutstandingReadsTheSummaryWithViewPermission(t *testing.T) {
	svc, auth := &routingGiftCardService{}, &routingGiftCardAuth{}
	r := chi.NewRouter()
	r.Route("/giftcards", func(r chi.Router) { NewRoutes(svc, auth).Mount(r) })
	req := httptest.NewRequest(http.MethodGet, "/giftcards/outstanding", nil)
	req = req.WithContext(testutil.ScopedContext(t, "t1", "c1", "u1", "manager"))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || svc.operation != "outstanding" || svc.tenantID != "t1" {
		t.Fatalf("status=%d operation=%s tenant=%s body=%s", rec.Code, svc.operation, svc.tenantID, rec.Body.String())
	}
	if auth.resource != "giftcard" || auth.action != plugincaps.ActionView {
		t.Fatalf("unexpected authorization: %s:%s", auth.resource, auth.action)
	}
	for _, want := range []string{`"outstanding":800`, `"expired_value":35`, `"cards":5`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body %s lacks %s", rec.Body.String(), want)
		}
	}
}

func (s *routingGiftCardService) RecognizeBreakage(_ context.Context, tenantID string) (*giftcardstypes.BreakageResult, error) {
	s.operation, s.tenantID = "breakage", tenantID
	return &giftcardstypes.BreakageResult{Currency: "EGP", Cards: 2, Amount: 35, Failed: []giftcardstypes.BreakageFailure{}}, nil
}

func (s *routingGiftCardService) RecognizeReviewedBreakage(_ context.Context, tenantID string, review giftcardstypes.BreakageReview) (*giftcardstypes.BreakageResult, error) {
	s.tenantID, s.review = tenantID, review
	return &giftcardstypes.BreakageResult{}, nil
}

func TestReviewedBreakageCarriesManagerConfirmation(t *testing.T) {
	svc, auth := &routingGiftCardService{}, &routingGiftCardAuth{}
	r := chi.NewRouter()
	r.Route("/giftcards", func(r chi.Router) { NewRoutes(svc, auth).Mount(r) })
	req := httptest.NewRequest(http.MethodPost, "/giftcards/breakage/reviewed", strings.NewReader(`{"cards":2,"amount":35,"currency":"EGP"}`))
	req = req.WithContext(testutil.ScopedContext(t, "t1", "c1", "u1", "manager"))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	want := giftcardstypes.BreakageReview{Cards: 2, Amount: 35, Currency: "EGP"}
	if rec.Code != http.StatusOK || svc.review != want || svc.tenantID != "t1" || auth.resource != "giftcard" || auth.action != plugincaps.ActionEdit {
		t.Fatalf("status %d, review %+v, scope %q, authorization %s:%s", rec.Code, svc.review, svc.tenantID, auth.resource, auth.action)
	}
}

// Recognising expired balances changes the books, so it needs edit
// permission (the service also requires a manager).
func TestBreakageNeedsEditPermission(t *testing.T) {
	svc, auth := &routingGiftCardService{}, &routingGiftCardAuth{}
	r := chi.NewRouter()
	r.Route("/giftcards", func(r chi.Router) { NewRoutes(svc, auth).Mount(r) })
	req := httptest.NewRequest(http.MethodPost, "/giftcards/breakage", nil)
	req = req.WithContext(testutil.ScopedContext(t, "t1", "c1", "u1", "manager"))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || svc.operation != "breakage" || svc.tenantID != "t1" {
		t.Fatalf("status=%d operation=%s tenant=%s body=%s", rec.Code, svc.operation, svc.tenantID, rec.Body.String())
	}
	if auth.resource != "giftcard" || auth.action != plugincaps.ActionEdit {
		t.Fatalf("unexpected authorization: %s:%s", auth.resource, auth.action)
	}
	for _, want := range []string{`"amount":35`, `"cards":2`, `"currency":"EGP"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body %s lacks %s", rec.Body.String(), want)
		}
	}
}
