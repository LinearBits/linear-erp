package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func deniedCompanyQueries() *dbgen.Queries {
	mockDB := new(MockDBTX)
	row := new(MockRow)
	row.On("Scan", mock.Anything).Return(false, nil)
	mockDB.On("QueryRow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(row)
	return dbgen.New(mockDB)
}

func errorCodeOf(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	var body ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error envelope: %v (%s)", err, rr.Body.String())
	}
	return body.Error.Code
}

// Workspace-scope failures (the company the client asked to act in is not its
// valid scope) answer company_scope_mismatch so the client re-scopes.
func TestWorkspaceScopeFailuresReturnCompanyScopeMismatch(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	cases := []struct {
		name    string
		handler http.Handler
		req     func() *http.Request
	}{
		{
			name:    "company scope without membership",
			handler: ValidateCompanyScope(deniedCompanyQueries())(ok),
			req: func() *http.Request {
				clearCompanyAccessCache()
				req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/doThing", nil)
				return req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c-gone", UserID: "u-mismatch"}))
			},
		},
		{
			name:    "API key bound to another company",
			handler: ValidateCompanyScope(nil)(ok),
			req: func() *http.Request {
				req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/doThing", nil)
				ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c-header", UserID: "u1"})
				ctx = context.WithValue(ctx, verifiedAPIKeyScopeContextKey{}, companyAccessKey{userID: "u1", tenantID: "t1", companyID: "c-key"})
				return req.WithContext(ctx)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			tc.handler.ServeHTTP(rr, tc.req())
			if rr.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403: %s", rr.Code, rr.Body.String())
			}
			if code := errorCodeOf(t, rr); code != "company_scope_mismatch" {
				t.Fatalf("code = %q, want company_scope_mismatch", code)
			}
		})
	}
}

func allowedCompanyQueries() *dbgen.Queries {
	mockDB := new(MockDBTX)
	row := new(MockRow)
	row.On("Scan", mock.Anything).Return(true, nil)
	mockDB.On("QueryRow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(row)
	return dbgen.New(mockDB)
}

// The token's company is authoritative: an X-Company-ID naming another company
// is rejected (even when the user is a member of it — the token's role belongs
// to the token company), except on switch-company, which re-issues the token.
func TestCompanyHeaderDifferentFromTokenCompany(t *testing.T) {
	cases := []struct {
		name       string
		path       string
		claims     platformauth.Claims
		header     string
		wantStatus int
	}{
		{name: "header differs from token company", path: "/api/v1/functions/doThing", claims: platformauth.Claims{UserID: "u1", Role: "manager", TenantID: "t1", CompanyID: "c-token"}, header: "c-other", wantStatus: http.StatusForbidden},
		{name: "header matches token company", path: "/api/v1/functions/doThing", claims: platformauth.Claims{UserID: "u1", Role: "manager", TenantID: "t1", CompanyID: "c-token"}, header: "c-token", wantStatus: http.StatusOK},
		{name: "no header", path: "/api/v1/functions/doThing", claims: platformauth.Claims{UserID: "u1", Role: "manager", TenantID: "t1", CompanyID: "c-token"}, wantStatus: http.StatusOK},
		{name: "token without company takes the header", path: "/api/v1/functions/doThing", claims: platformauth.Claims{UserID: "u1", Role: "manager", TenantID: "t1"}, header: "c-other", wantStatus: http.StatusOK},
		{name: "switch-company may carry the target company", path: "/api/v1/auth/switch-company", claims: platformauth.Claims{UserID: "u1", Role: "manager", TenantID: "t1", CompanyID: "c-token"}, header: "c-other", wantStatus: http.StatusOK},
		{name: "auth/me is not company scoped", path: "/api/v1/auth/me", claims: platformauth.Claims{UserID: "u1", Role: "manager", TenantID: "t1", CompanyID: "c-token"}, header: "c-other", wantStatus: http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearCompanyAccessCache()
			ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			handler := TenantScopeMiddleware(nil)(ValidateCompanyScope(allowedCompanyQueries())(ok))
			req := httptest.NewRequest(http.MethodPost, tc.path, nil)
			if tc.header != "" {
				req.Header.Set("X-Company-ID", tc.header)
			}
			claims := tc.claims
			req = req.WithContext(WithClaimsForTest(req.Context(), &claims))
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rr.Code, tc.wantStatus, rr.Body.String())
			}
			if tc.wantStatus == http.StatusForbidden {
				if code := errorCodeOf(t, rr); code != "company_scope_mismatch" {
					t.Fatalf("code = %q, want company_scope_mismatch", code)
				}
			}
		})
	}
}

// On the routes that skip company checks (AuditLog, the session routes), a
// company named only by X-Company-ID (the token carries none) must still be
// one the caller holds a role in; otherwise it lists and writes that
// company's rows.
func TestWhitelistedRouteChecksHeaderCompanyMembership(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	run := func(queries *dbgen.Queries, header string) int {
		clearCompanyAccessCache()
		handler := TenantScopeMiddleware(nil)(ValidateCompanyScope(queries)(ok))
		req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/AuditLog", nil)
		if header != "" {
			req.Header.Set("X-Company-ID", header)
		}
		claims := platformauth.Claims{UserID: "u1", Role: "manager", TenantID: "t1"}
		req = req.WithContext(WithClaimsForTest(req.Context(), &claims))
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr.Code
	}
	if code := run(deniedCompanyQueries(), "c-foreign"); code != http.StatusForbidden {
		t.Fatalf("a header company without membership: status %d, want 403", code)
	}
	if code := run(allowedCompanyQueries(), "c-mine"); code != http.StatusOK {
		t.Fatalf("a header company the caller belongs to: status %d, want 200", code)
	}
	if code := run(deniedCompanyQueries(), ""); code != http.StatusOK {
		t.Fatalf("no header company: status %d, want 200", code)
	}
}
