package users

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/auth/preferences"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// newTestService builds a Service from d, filling every unset collaborator
// except Email with a simple in-memory fake.
func newTestService(t *testing.T, d Deps) *Service {
	t.Helper()
	if d.Users == nil {
		d.Users = &fakeUsers{}
	}
	if d.CRUD == nil {
		d.CRUD = crud.NewCRUDPort(testutil.NewMockEntityRepository())
	}
	if d.HR == nil {
		d.HR = plugincaps.NewCRUDHRLookup(d.CRUD)
	}
	if d.System == nil {
		d.System = plugincaps.NewCRUDSystemLookup(d.CRUD)
	}
	if d.TxMgr == nil {
		d.TxMgr = testutil.NoOpTxManager{}
	}
	if d.Preferences == nil {
		d.Preferences = preferences.NewService(d.Users)
	}
	if d.Security == nil {
		d.Security = passThroughSecurity{}
	}
	if d.Roles == nil {
		d.Roles = &fakeRoles{}
	}
	if d.Sessions == nil {
		d.Sessions = &fakeSessions{}
	}
	if d.Verifier == nil {
		d.Verifier = &fakeVerifier{}
	}
	if d.Outbox == nil {
		d.Outbox = &recordingOutbox{}
	}
	if d.CompanyAccess == nil {
		d.CompanyAccess = allowCompanyAccess{}
	}
	if d.JWT == nil {
		d.JWT = platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	}
	if d.RefreshStore == nil {
		d.RefreshStore = platformauth.NewMemoryRefreshTokenStore()
	}
	if d.Audit == nil {
		d.Audit = platformaudit.NullWriter{}
	}
	return NewService(d)
}

// fakeUsers implements only the repository methods the tests in this package
// reach; any other method panics on the nil embedded interface.
type fakeUsers struct {
	authrepo.UserRepository
	rolesByUserID map[string]string
	// activeCompanyRoles lists company IDs (per user) for UserHasActiveRoleForCompany.
	activeCompanyRoles map[string][]string
	companyTenantIDs   map[string]string
}

func (f *fakeUsers) GetResolvedRoleIdentity(_ context.Context, userID string) (*authrepo.ResolvedRoleIdentity, error) {
	if role, ok := f.rolesByUserID[userID]; ok && role != "" {
		return &authrepo.ResolvedRoleIdentity{RoleType: role}, nil
	}
	return nil, nil
}

func (f *fakeUsers) UserHasActiveRoleForCompany(_ context.Context, userID, companyID string) (bool, error) {
	want := strings.TrimSpace(companyID)
	for _, c := range f.activeCompanyRoles[userID] {
		if strings.EqualFold(strings.TrimSpace(c), want) {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeUsers) GetCompanyTenantID(_ context.Context, companyID string) (string, error) {
	return f.companyTenantIDs[companyID], nil
}

// GetCompanyAccess reports no company assignments.
func (f *fakeUsers) GetCompanyAccess(context.Context, string) ([]types.UserCompanyAccess, error) {
	return nil, nil
}

// leanSystemLookup lists companies the way the system module's lookup does:
// every company that is not deleted, as id, tenant, name, currency and
// is_active only.
type leanSystemLookup struct {
	plugincaps.SystemLookupPort
	companies []map[string]any
}

func (l leanSystemLookup) ListCompanies(_ context.Context, tenantID string, _, _ int32) ([]map[string]any, int64, error) {
	var out []map[string]any
	for _, c := range l.companies {
		if tenantID != "" && c["tenant_id"] != tenantID {
			continue
		}
		out = append(out, map[string]any{
			"id": c["id"], "tenant_id": c["tenant_id"], "name": c["name"], "currency": c["currency"], "is_active": c["is_active"],
		})
	}
	return out, int64(len(out)), nil
}

// leanHR lists employees the way the entity repository does: the requested
// __fields, or by default the lean columns (no photo_url).
type leanHR struct{ plugincaps.HRLookupPort }

func (h leanHR) ListEmployees(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := h.HRLookupPort.ListEmployees(ctx, filters, limit, offset)
	columns, _ := filters["__fields"].([]string)
	if len(columns) == 0 {
		columns = []string{
			"id", "tenant_id", "company_id", "full_name", "email", "employee_number", "department_id",
			"pos_role", "created_at", "updated_at", "salary", "employment_status", "user_id", "badge_id",
		}
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		lean := make(map[string]any, len(columns))
		for _, column := range columns {
			if value, ok := row[column]; ok {
				lean[column] = value
			}
		}
		out = append(out, lean)
	}
	return out, total, err
}

// passThroughSecurity returns the client settings unchanged.
type passThroughSecurity struct{}

func (passThroughSecurity) MergeClientSettings(_ context.Context, _ *types.User, raw json.RawMessage) (json.RawMessage, error) {
	return raw, nil
}

func (passThroughSecurity) Reset(context.Context, *types.User) error { return nil }

// fakeRoles records the roles granted.
type fakeRoles struct {
	granted []string
	refuse  error
}

func (f *fakeRoles) CheckRolesToGive(_ context.Context, _ string, roles []plugincaps.CompanyRole) ([]plugincaps.CompanyRole, error) {
	return roles, f.refuse
}

func (f *fakeRoles) EnsureUserRole(_ context.Context, userID, roleType, _, _ string) error {
	f.granted = append(f.granted, userID+":"+roleType)
	return nil
}

// fakeSessions records whose credentials were revoked.
type fakeSessions struct {
	revoked []string
}

func (f *fakeSessions) RevokeAllUserCredentials(_ context.Context, userID string) error {
	f.revoked = append(f.revoked, userID)
	return nil
}

// fakeVerifier records the users sent a verification email and those whose
// reset links were revoked.
type fakeVerifier struct {
	sent         []string
	revokedLinks []string
}

func (f *fakeVerifier) RevokePasswordResetLinks(_ context.Context, userID string) error {
	f.revokedLinks = append(f.revokedLinks, userID)
	return nil
}

func (f *fakeVerifier) SendEmailVerification(_ context.Context, userID string) error {
	f.sent = append(f.sent, userID)
	return nil
}

// VerifyAccountPassword accepts only "Current-Pass-1".
func (f *fakeVerifier) VerifyAccountPassword(_ context.Context, _, password string) error {
	if password != "Current-Pass-1" {
		return apperr.Forbidden("incorrect password for this account")
	}
	return nil
}

// recordingOutbox keeps every event it is asked to enqueue.
type recordingOutbox struct {
	events []outboxEvent
}

type outboxEvent struct {
	Type      events.Type
	TenantID  string
	CompanyID string
	EntityID  string
	Payload   map[string]any
}

func (o *recordingOutbox) PublishEventTx(_ context.Context, eventType events.Type, tenantID, companyID, entityID string, payload map[string]any) error {
	o.events = append(o.events, outboxEvent{
		Type: eventType, TenantID: tenantID, CompanyID: companyID, EntityID: entityID, Payload: payload,
	})
	return nil
}

// allowCompanyAccess grants every company access check.
type allowCompanyAccess struct{}

func (allowCompanyAccess) CheckUserCompanyAccess(context.Context, string, string, string) (bool, error) {
	return true, nil
}
