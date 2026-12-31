package erp

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LinearBits/linear-bits/shared/logging"
	"github.com/LinearBits/linear-bits/shared/serviceauth"
)

func TestStandaloneHiringInternalAPIGuards(t *testing.T) {
	const secret = "erp-standalone-hiring-secret-0123456789"
	verifier, err := serviceauth.NewVerifier(secret, "linear-erp", []string{"linear-jobs"})
	if err != nil {
		t.Fatal(err)
	}
	signer, err := serviceauth.NewSigner(secret, "linear-jobs", time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	rt := &Runtime{}
	mux := http.NewServeMux()
	mountStandaloneInternalAPI(mux, rt, &StandalonePorts{Verifier: verifier})

	req := httptest.NewRequest(http.MethodGet, "/api/internal/v1/hiring/status", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth /hiring/status = %d, want 401", rec.Code)
	}

	tok, err := signer.Sign(serviceauth.IdentityClaims{Audience: "linear-erp", Scope: logging.ScopeJobs})
	if err != nil {
		t.Fatal(err)
	}
	signedReq := httptest.NewRequest(http.MethodGet, "/api/internal/v1/hiring/status", nil)
	signedReq.Header.Set(serviceauth.AuthorizationHeader, serviceauth.BearerPrefix+tok)
	signedReq.Header.Set(serviceauth.ScopeHeader, logging.ScopeJobs)
	signedRec := httptest.NewRecorder()
	mux.ServeHTTP(signedRec, signedReq)
	if signedRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("uninitialized rt /hiring/status = %d, want 503", signedRec.Code)
	}

	badReq := httptest.NewRequest(http.MethodPost, "/api/internal/v1/hiring/postings", bytes.NewReader([]byte(`{invalid`)))
	badReq.Header.Set(serviceauth.AuthorizationHeader, serviceauth.BearerPrefix+tok)
	badReq.Header.Set(serviceauth.ScopeHeader, logging.ScopeJobs)
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("bad JSON /hiring/postings = %d, want 400", badRec.Code)
	}
}
