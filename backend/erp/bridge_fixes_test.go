package erp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestHandleListCertificationsGuards(t *testing.T) {
	validTenant := uuid.NewString()
	newBridge := func(identity map[string]any, authStatus int) *standaloneBridge {
		coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/internal/v1/flags":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"flags":      map[string]bool{"erp": true},
					"fetched_at": time.Now().UTC(),
				})
			case "/api/internal/v1/auth/resolve-session":
				if authStatus != 0 {
					w.WriteHeader(authStatus)
					return
				}
				_ = json.NewEncoder(w).Encode(identity)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(coreSrv.Close)
		ports, err := NewStandalonePorts(StandalonePortsConfig{
			CorePlatformURL:  coreSrv.URL,
			ServiceJWTSecret: "0123456789abcdef0123456789abcdef",
			HTTPClient:       coreSrv.Client(),
		})
		if err != nil {
			t.Fatalf("NewStandalonePorts: %v", err)
		}
		if _, err := ports.Flags.Refresh(t.Context()); err != nil {
			t.Fatalf("Flags.Refresh: %v", err)
		}
		return &standaloneBridge{rt: &Runtime{}, ports: ports}
	}

	cases := []struct {
		name       string
		withCookie bool
		identity   map[string]any
		authStatus int
		query      string
		want       int
	}{
		{
			name:       "unauthenticated rejected",
			withCookie: false,
			query:      "?tenant_id=" + validTenant,
			want:       http.StatusUnauthorized,
		},
		{
			name:       "anonymous rejected",
			withCookie: true,
			identity:   map[string]any{"is_anonymous": true},
			query:      "?tenant_id=" + validTenant,
			want:       http.StatusUnauthorized,
		},
		{
			name:       "unverified email rejected",
			withCookie: true,
			identity:   map[string]any{"profile_id": uuid.NewString(), "email": "u@example.com", "email_verified": false},
			query:      "?tenant_id=" + validTenant,
			want:       http.StatusForbidden,
		},
		{
			name:       "suspended member rejected",
			withCookie: true,
			identity:   map[string]any{"profile_id": uuid.NewString(), "email": "u@example.com", "email_verified": true, "is_suspended": true},
			query:      "?tenant_id=" + validTenant,
			want:       http.StatusForbidden,
		},
		{
			name:       "impersonating rejected",
			withCookie: true,
			identity:   map[string]any{"profile_id": uuid.NewString(), "email": "u@example.com", "email_verified": true, "is_impersonating": true},
			query:      "?tenant_id=" + validTenant,
			want:       http.StatusForbidden,
		},
		{
			name:       "invalid tenant_id rejected",
			withCookie: true,
			identity:   map[string]any{"profile_id": uuid.NewString(), "email": "u@example.com", "email_verified": true},
			query:      "?tenant_id=not-a-uuid",
			want:       http.StatusBadRequest,
		},
		{
			name:       "workspace query fails closed when runtime uninitialized",
			withCookie: true,
			identity:   map[string]any{"profile_id": uuid.NewString(), "email": "u@example.com", "email_verified": true},
			query:      "?tenant_id=" + validTenant,
			want:       http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newBridge(tc.identity, tc.authStatus)
			req := httptest.NewRequest(http.MethodGet, "/api/erp/certifications"+tc.query, nil)
			if tc.withCookie {
				req.Header.Set("Cookie", "lb_session=tok")
			}
			rec := httptest.NewRecorder()
			b.handleListCertifications(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d body=%s, want %d", rec.Code, rec.Body.String(), tc.want)
			}
		})
	}
}

func TestHasWorkspaceCertificationReadAccess(t *testing.T) {
	for _, allowed := range []string{"platform_admin", "tenant_admin", "company_admin", "manager", "setup_admin"} {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: allowed, BaseRoleType: allowed})
		if !hasWorkspaceCertificationReadAccess(plugincaps.WithSilentPermissionCheck(ctx)) {
			t.Errorf("role %q should be allowed to view workspace certifications", allowed)
		}
	}
	for _, denied := range []string{"viewer", "employee", "cashier", "sales_rep", "read_only", "customer", "accountant"} {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: denied, BaseRoleType: denied})
		if hasWorkspaceCertificationReadAccess(plugincaps.WithSilentPermissionCheck(ctx)) {
			t.Errorf("role %q must NOT be allowed to view workspace certifications", denied)
		}
	}
}

func TestHandleInternalWebhookRejectsInvalidPayloadJSON(t *testing.T) {
	handler := handleInternalWebhook(&Runtime{})
	req := httptest.NewRequest(http.MethodPost, "/api/internal/v1/events/webhook",
		bytes.NewBufferString(`{"id":1,"topic":"course.started","profile_id":"p1","payload":"not-an-object"}`))
	req.Header.Set("X-Event-ID", "1")
	req.Header.Set("X-Event-Topic", "course.started")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid payload JSON got status %d body=%s, want 400", rec.Code, rec.Body.String())
	}
}

type stubQueryPageCRUD struct {
	plugincaps.CRUDPort
	pageFn func(ctx context.Context, entity string, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error)
	dataFn func(ctx context.Context, entity string, params plugincaps.QueryPageParams) ([]map[string]any, error)
}

func (s *stubQueryPageCRUD) QueryEntityPage(ctx context.Context, entity string, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	return s.pageFn(ctx, entity, params)
}

func (s *stubQueryPageCRUD) QueryEntityData(ctx context.Context, entity string, params plugincaps.QueryPageParams) ([]map[string]any, error) {
	return s.dataFn(ctx, entity, params)
}

type allowAllAuthPort struct {
	plugincaps.AuthorizationPort
}

func (allowAllAuthPort) PassesDataScope(context.Context, string, map[string]any) bool { return true }
func (allowAllAuthPort) StripReadRestrictedFields(_ context.Context, _ string, row map[string]any) map[string]any {
	return row
}

func TestQueryScopedERPRecordsUsesSQLTotalAndFallsBackWhenFiltered(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:     "t1",
		CompanyID:    "c1",
		Role:         "tenant_admin",
		BaseRoleType: "tenant_admin",
	})
	auth := allowAllAuthPort{}

	t.Run("fast path preserves SQL Total", func(t *testing.T) {
		total := int64(7)
		scanCalled := false
		repo := &stubQueryPageCRUD{
			pageFn: func(_ context.Context, _ string, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
				if !params.IncludeTotal {
					t.Fatal("expected IncludeTotal=true")
				}
				return plugincaps.QueryPageResult{
					Items: []map[string]any{
						{"id": "1", "company_id": "c1", "name": "A"},
						{"id": "2", "company_id": "c1", "name": "B"},
					},
					Total: &total,
				}, nil
			},
			dataFn: func(_ context.Context, _ string, _ plugincaps.QueryPageParams) ([]map[string]any, error) {
				scanCalled = true
				return nil, nil
			},
		}
		sess := &erpEntitySession{
			companyID: "c1",
			scoped:    ctx,
			repo:      repo,
			access:    entityaccess.New(repo, nil, auth, nil),
		}
		rows, gotTotal, err := queryScopedERPRecords(sess, "Customer", true, plugincaps.QueryPageParams{
			Limit:        2,
			Offset:       0,
			IncludeTotal: true,
		})
		if err != nil {
			t.Fatalf("queryScopedERPRecords: %v", err)
		}
		if scanCalled {
			t.Fatal("fast path should not fall back to scan")
		}
		if len(rows) != 2 || gotTotal != 7 {
			t.Fatalf("got len=%d total=%d, want 2 and 7", len(rows), gotTotal)
		}
	})

	t.Run("fallback refills short page and computes exact Total", func(t *testing.T) {
		total := int64(4)
		allRows := []map[string]any{
			{"id": "1", "company_id": "c2", "name": "Foreign"},
			{"id": "2", "company_id": "c1", "name": "Keep1"},
			{"id": "3", "company_id": "c1", "name": "Keep2"},
			{"id": "4", "company_id": "c1", "name": "Keep3"},
		}
		repo := &stubQueryPageCRUD{
			pageFn: func(_ context.Context, _ string, _ plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
				return plugincaps.QueryPageResult{
					Items: allRows[:2],
					Total: &total,
				}, nil
			},
			dataFn: func(_ context.Context, _ string, params plugincaps.QueryPageParams) ([]map[string]any, error) {
				start := int(params.Offset)
				if start >= len(allRows) {
					return nil, nil
				}
				end := min(start+int(params.Limit), len(allRows))
				return allRows[start:end], nil
			},
		}
		sess := &erpEntitySession{
			companyID: "c1",
			scoped:    ctx,
			repo:      repo,
			access:    entityaccess.New(repo, nil, auth, nil),
		}
		rows, gotTotal, err := queryScopedERPRecords(sess, "Customer", true, plugincaps.QueryPageParams{
			Limit:        2,
			Offset:       0,
			IncludeTotal: true,
		})
		if err != nil {
			t.Fatalf("queryScopedERPRecords: %v", err)
		}
		if len(rows) != 2 || gotTotal != 3 || rows[0]["id"] != "2" || rows[1]["id"] != "3" {
			t.Fatalf("got rows=%+v total=%d, want ids [2,3] total=3", rows, gotTotal)
		}
	})
}

var _ = erpcontract.PadIdentity{}
