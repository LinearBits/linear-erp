package session

import (
	"context"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type companyScopedSessionRepo struct {
	*testutil.MockEntityRepository
}

func (r *companyScopedSessionRepo) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	row, err := r.MockEntityRepository.Get(ctx, entity, id)
	if err != nil || row == nil {
		return row, err
	}
	if entity == "UserSession" {
		wantCompany, _ := row["company_id"].(string)
		if tenant.FromContext(ctx).CompanyID != wantCompany {
			return nil, apperr.NotFound(entity, id)
		}
	}
	return row, nil
}

func (r *companyScopedSessionRepo) Update(ctx context.Context, entity, id string, data map[string]any) (map[string]any, error) {
	if entity == "UserSession" {
		existing, err := r.MockEntityRepository.Get(ctx, entity, id)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			return nil, apperr.NotFound(entity, id)
		}
		wantCompany, _ := existing["company_id"].(string)
		if tenant.FromContext(ctx).CompanyID != wantCompany {
			return nil, apperr.NotFound(entity, id)
		}
	}
	return r.MockEntityRepository.Update(ctx, entity, id, data)
}

func TestTrackSession_ThrottlesPerCompany(t *testing.T) {
	repo := &companyScopedSessionRepo{MockEntityRepository: testutil.NewMockEntityRepository()}
	users := &fakeUserRepo{
		findByIDForAuth: func(context.Context, string) (*authtypes.User, error) {
			return &authtypes.User{ID: "u-1", TenantID: "t-1", Status: "active"}, nil
		},
	}
	crudPort := crud.NewCRUDPort(repo)
	hr := plugincaps.NewCRUDHRLookup(crudPort)
	svc := newTestService(Deps{
		Users: users,
		CRUD:  crudPort,
		HR:    hr,
		Tenants: &fakeTenants{
			listCompanies: func(context.Context, string, int32, int32) ([]map[string]any, int64, error) {
				return []map[string]any{{"id": "co-a"}, {"id": "co-b"}}, 2, nil
			},
		},
	})
	svc.trackSessionMinUpdateInterval = time.Minute

	reqA := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "co-a", UserID: "u-1"})
	if _, err := svc.TrackSession(reqA, authtypes.TrackSessionRequest{
		SessionID: "sess-1", TenantID: "t-1", CompanyID: "co-a", Action: "heartbeat", UserAgent: "agent-a",
	}); err != nil {
		t.Fatalf("first heartbeat in co-a: %v", err)
	}
	if row, _ := repo.MockEntityRepository.Get(context.Background(), "UserSession", "sess-1"); row["company_id"] != "co-a" {
		t.Fatalf("after first co-a heartbeat: row=%v", row)
	}

	// Repeat heartbeat in co-a within throttle interval is skipped.
	if _, err := svc.TrackSession(reqA, authtypes.TrackSessionRequest{
		SessionID: "sess-1", TenantID: "t-1", CompanyID: "co-a", Action: "heartbeat", UserAgent: "agent-a2",
	}); err != nil {
		t.Fatalf("repeat heartbeat in co-a: %v", err)
	}
	if row, _ := repo.MockEntityRepository.Get(context.Background(), "UserSession", "sess-1"); row["user_agent"] != "agent-a" {
		t.Fatalf("expected co-a repeat heartbeat to be throttled, user_agent=%v", row["user_agent"])
	}

	// Switching immediately to co-b within the same interval must NOT be throttled by co-a's entry,
	// and when backed by a company-scoped repo must resolve the existing row via ListCompanies.
	reqB := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "co-b", UserID: "u-1"})
	if _, err := svc.TrackSession(reqB, authtypes.TrackSessionRequest{
		SessionID: "sess-1", TenantID: "t-1", CompanyID: "co-b", Action: "heartbeat", UserAgent: "agent-b",
	}); err != nil {
		t.Fatalf("switch heartbeat to co-b: %v", err)
	}
	if row, _ := repo.MockEntityRepository.Get(context.Background(), "UserSession", "sess-1"); row["user_agent"] != "agent-b" {
		t.Fatalf("expected co-b switch heartbeat to update row despite co-a throttle, user_agent=%v", row["user_agent"])
	}
}

func TestLogout_CrossCompanyAndRefreshTokenClosesTrackedSession(t *testing.T) {
	for _, tc := range []struct {
		name      string
		logoutCtx tenant.Scope
	}{
		{name: "without company header (refresh-token style)", logoutCtx: tenant.Scope{TenantID: "t-1", UserID: "u-1"}},
		{name: "from different active company", logoutCtx: tenant.Scope{TenantID: "t-1", CompanyID: "co-b", UserID: "u-1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &companyScopedSessionRepo{MockEntityRepository: testutil.NewMockEntityRepository()}
			repo.Seed("UserSession", map[string]any{
				"id": "sess-fam-1", "tenant_id": "t-1", "company_id": "co-a", "status": "active", "is_active": true,
			})
			users := &fakeUserRepo{
				findByIDForAuth: func(context.Context, string) (*authtypes.User, error) {
					return &authtypes.User{ID: "u-1", TenantID: "t-1", Status: "active"}, nil
				},
			}
			svc := newTestService(Deps{
				Users: users,
				CRUD:  crud.NewCRUDPort(repo),
				Audit: audit.NullWriter{},
				Tenants: &fakeTenants{
					listCompanies: func(context.Context, string, int32, int32) ([]map[string]any, int64, error) {
						return []map[string]any{{"id": "co-a"}, {"id": "co-b"}}, 2, nil
					},
				},
			})
			if err := svc.Logout(tenant.WithScope(context.Background(), tc.logoutCtx), "u-1", "fam-1", ""); err != nil {
				t.Fatalf("Logout: %v", err)
			}
			row, _ := repo.MockEntityRepository.Get(context.Background(), "UserSession", "sess-fam-1")
			if row["status"] != "logged_out" || row["is_active"] != false {
				t.Fatalf("expected sess-fam-1 closed across companies, got %v", row)
			}
		})
	}
}
