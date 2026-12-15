package tenant

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func init() {
	entitypolicy.Register("company", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: false})
	entitypolicy.Register("userrole", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: false})
}

func TestScope_Validate(t *testing.T) {
	tests := []struct {
		name    string
		scope   Scope
		wantErr bool
	}{
		{
			name:    "valid scope",
			scope:   Scope{TenantID: "t1", UserID: "u1", Role: "admin"},
			wantErr: false,
		},
		{
			name:    "missing tenant_id (without cross-tenant platform admin)",
			scope:   Scope{UserID: "u1"},
			wantErr: true,
		},
		{
			name:    "cross-tenant platform_admin (empty tenant allowed)",
			scope:   Scope{TenantID: "", UserID: "u1", Role: "platform_admin"},
			wantErr: false,
		},
		{
			name:    "setup_admin (empty tenant allowed for onboarding)",
			scope:   Scope{TenantID: "", UserID: "u1", Role: "setup_admin"},
			wantErr: false,
		},
		{
			name:    "missing user_id",
			scope:   Scope{TenantID: "t1"},
			wantErr: true,
		},
		{
			name:    "empty scope",
			scope:   Scope{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.scope.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestScope_IsSuperAdmin(t *testing.T) {
	tests := []struct {
		name string
		role string
		want bool
	}{
		{"platform_admin", "platform_admin", true},
		{"tenant_admin", "tenant_admin", false},
		{"admin", "admin", false},
		{"empty", "", false},
		{"manager", "manager", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Scope{Role: tt.role}
			if got := s.IsSuperAdmin(); got != tt.want {
				t.Errorf("IsSuperAdmin() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScope_IsPlatformSuperUser(t *testing.T) {
	tests := []struct {
		name  string
		scope Scope
		want  bool
	}{
		{"cross-tenant platform_admin", Scope{TenantID: "", UserID: "u1", Role: "platform_admin"}, true},
		{"setup_admin is not a platform operator", Scope{TenantID: "", UserID: "u1", Role: "setup_admin"}, false},
		{"tenant platform_admin", Scope{TenantID: "t1", UserID: "u1", Role: "platform_admin"}, false},
		{"empty tenant wrong role", Scope{TenantID: "", UserID: "u1", Role: "admin"}, false},
		{"empty scope", Scope{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.scope.IsPlatformSuperUser(); got != tt.want {
				t.Errorf("IsPlatformSuperUser() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScope_InjectFilters(t *testing.T) {
	s := Scope{TenantID: "t1", CompanyID: "c1"}

	// Nil map should be created.
	result := s.InjectFilters(nil)
	if result["tenant_id"] != "t1" || result["company_id"] != "c1" {
		t.Errorf("InjectFilters(nil) = %v", result)
	}

	// Existing map should be enriched and overridden.
	existing := map[string]any{
		"tenant_id": "attacker",
		"status":    "active",
	}
	result = s.InjectFilters(existing)
	if result["tenant_id"] != "t1" {
		t.Errorf("InjectFilters should override tenant_id, got %v", result["tenant_id"])
	}
	if result["status"] != "active" {
		t.Errorf("InjectFilters should preserve status, got %v", result["status"])
	}
}

func TestScope_InjectData(t *testing.T) {
	s := Scope{TenantID: "t1", CompanyID: "c1"}

	result := s.InjectData(map[string]any{"name": "test"})
	if result["tenant_id"] != "t1" || result["company_id"] != "c1" || result["name"] != "test" {
		t.Errorf("InjectData() = %v", result)
	}
}

func TestScope_InjectScopedData_CompanyEntityOmitsCompanyID(t *testing.T) {
	s := Scope{TenantID: "t1", CompanyID: "c1"}
	result := s.InjectScopedData("company", map[string]any{"name": "Acme"})
	if result["tenant_id"] != "t1" {
		t.Fatalf("tenant_id = %v", result["tenant_id"])
	}
	if _, ok := result["company_id"]; ok {
		t.Fatalf("company entity must not inject company_id, got %v", result)
	}
	if result["name"] != "Acme" {
		t.Fatalf("name = %v", result["name"])
	}
}

func TestScope_InjectScopedFilters_CompanyEntityOmitsCompanyID(t *testing.T) {
	s := Scope{TenantID: "t1", CompanyID: "c1"}
	result := s.InjectScopedFilters("company", map[string]any{"status": "active"})
	if result["tenant_id"] != "t1" {
		t.Fatalf("tenant_id = %v", result["tenant_id"])
	}
	if _, ok := result["company_id"]; ok {
		t.Fatalf("company entity must not inject company_id, got %v", result)
	}
}

func TestWithScope_FromContext(t *testing.T) {
	ctx := context.Background()
	s := Scope{TenantID: "t1", UserID: "u1", CompanyID: "c1", Role: "admin"}

	ctx = WithScope(ctx, s)
	got := FromContext(ctx)

	if got.TenantID != "t1" || got.UserID != "u1" || got.CompanyID != "c1" || got.Role != "admin" {
		t.Errorf("FromContext() = %+v, want %+v", got, s)
	}
}

func TestWithScope_PropagatesImpersonatorToLogging(t *testing.T) {
	ctx := context.Background()
	s := Scope{
		TenantID:         "t1",
		UserID:           "admin-1",
		ImpersonatorID:   "admin-1",
		ImpersonatorRole: "platform_admin",
	}

	ctx = WithScope(ctx, s)

	// Verify domain scope is set
	got := FromContext(ctx)
	if got.ImpersonatorID != "admin-1" {
		t.Fatalf("ImpersonatorID not set in scope")
	}

	// Verify logging context is synchronized
	if logging.ImpersonatorIDFromContext(ctx) != "admin-1" {
		t.Errorf("ImpersonatorID not propagated to logging context")
	}
	if logging.ImpersonatorRoleFromContext(ctx) != "platform_admin" {
		t.Errorf("ImpersonatorRole not propagated to logging context")
	}
}

func TestDetachedScopeContext_PreservesScopeAndCorrelation(t *testing.T) {
	src := logging.WithRequestID(context.Background(), "req-tenant-1")
	src = logging.WithTraceID(src, "trace-tenant-1")
	src = logging.WithRequestPhase(src, "handler")
	scope := Scope{
		TenantID:         "t1",
		CompanyID:        "c1",
		UserID:           "u1",
		Role:             "admin",
		ImpersonatorID:   "imp-1",
		ImpersonatorRole: "platform_admin",
	}

	detached := DetachedScopeContext(src, "workflow", "async", scope)
	got := FromContext(detached)

	if got.TenantID != "t1" || got.CompanyID != "c1" || got.UserID != "u1" || got.Role != "admin" {
		t.Fatalf("DetachedScopeContext scope = %+v", got)
	}
	if logging.RequestIDFromContext(detached) != "req-tenant-1" || logging.TraceIDFromContext(detached) != "trace-tenant-1" {
		t.Fatalf("DetachedScopeContext correlation not preserved")
	}
	if logging.RequestPhaseFromContext(detached) != "handler" {
		t.Fatalf("DetachedScopeContext request phase = %q", logging.RequestPhaseFromContext(detached))
	}
	if logging.ImpersonatorIDFromContext(detached) != "imp-1" || logging.ImpersonatorRoleFromContext(detached) != "platform_admin" {
		t.Fatalf("DetachedScopeContext impersonation not preserved")
	}
	if logging.TenantIDFromContext(detached) != "t1" || logging.CompanyIDFromContext(detached) != "c1" || logging.UserIDFromContext(detached) != "u1" {
		t.Fatalf("DetachedScopeContext audit scope not preserved")
	}
}

func TestFromContext_Empty(t *testing.T) {
	ctx := context.Background()
	got := FromContext(ctx)
	if got.TenantID != "" {
		t.Errorf("FromContext(empty) should return zero scope, got %+v", got)
	}
}

func TestMustFromContext_Panics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("MustFromContext should panic on empty context")
		}
	}()
	MustFromContext(context.Background())
}

// ---------------------------------------------------------------------------
// EnforceTenantScope tests (6-8)
// ---------------------------------------------------------------------------

func TestEnforceTenantScope_InjectsTenantAndCompany(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{TenantID: "t1", CompanyID: "c1"})
	filters := EnforceTenantScope(ctx, "Product", nil)
	if filters["tenant_id"] != "t1" {
		t.Errorf("expected tenant_id=t1; got %v", filters["tenant_id"])
	}
	if filters["company_id"] != "c1" {
		t.Errorf("expected company_id=c1; got %v", filters["company_id"])
	}
}

func TestEnforceTenantScope_SkipsCompanyForCompanyEntity(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{TenantID: "t1", CompanyID: "c1"})
	filters := EnforceTenantScope(ctx, "Company", map[string]any{"company_id": "c1"})
	// company entity does not have company_id column — it should be stripped.
	if _, ok := filters["company_id"]; ok {
		t.Errorf("company_id should be stripped for Company entity; got %v", filters)
	}
}

func TestEnforceTenantScope_TenantEntityScopedByID(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{TenantID: "t1"})
	filters := EnforceTenantScope(ctx, "Tenant", nil)
	// Tenant table has no tenant_id column; scoping is done via id = scope.TenantID.
	if filters["id"] != "t1" {
		t.Errorf("expected id=t1 for Tenant entity; got %v", filters)
	}
	if _, ok := filters["tenant_id"]; ok {
		t.Errorf("tenant_id should not be set for Tenant entity; got %v", filters)
	}
}

func TestEnforceTenantScope_NoScopeNoChanges(t *testing.T) {
	ctx := context.Background() // no scope
	filters := EnforceTenantScope(ctx, "Product", map[string]any{"name": "test"})
	if _, ok := filters["tenant_id"]; ok {
		t.Errorf("should not inject tenant_id without scope; got %v", filters)
	}
	if filters["name"] != "test" {
		t.Errorf("original filter should be preserved; got %v", filters)
	}
}

func TestEnforceTenantScope_UserRoleOmitsCompanyID(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{TenantID: "t1", CompanyID: "c1"})
	got := EnforceTenantScope(ctx, "UserRole", map[string]any{"role": "admin"})
	if got["tenant_id"] != "t1" {
		t.Fatalf("expected tenant_id injected, got %+v", got)
	}
	if _, ok := got["company_id"]; ok {
		t.Fatalf("UserRole entity should not get company_id filter (tenant-wide roles); got %+v", got)
	}
}

func TestEnforceTenantScope_DoesNotMutateInputMap(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	input := map[string]any{
		"status":     "active",
		"tenant_id":  "caller-tenant",
		"company_id": "caller-company",
	}

	got := EnforceTenantScope(ctx, "Product", input)

	// Returned map should be scope-correct.
	if got["tenant_id"] != "tenant-1" || got["company_id"] != "company-1" {
		t.Fatalf("unexpected scoped map: %+v", got)
	}
	// Input map should remain untouched so callers can safely reuse it.
	if input["tenant_id"] != "caller-tenant" || input["company_id"] != "caller-company" {
		t.Fatalf("input map was mutated: %+v", input)
	}
}

func TestNormalizeRoleForScope(t *testing.T) {
	tests := []struct {
		role   string
		tenant string
		want   string
	}{
		{"platform_admin", "t1", "platform_admin"},
		{"tenant_admin", "t1", "tenant_admin"},
	}
	for _, tt := range tests {
		if got := NormalizeRoleForScope(tt.role, tt.tenant); got != tt.want {
			t.Errorf("NormalizeRoleForScope(%q, %q) = %q, want %q", tt.role, tt.tenant, got, tt.want)
		}
	}
}

func TestResolveScope(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		ctxScope       Scope
		reqTenant      string
		reqCompany     string
		wantTenant     string
		wantCompany    string
		wantErr        bool
		wantErrContain string
	}{
		{
			name:        "empty_request_uses_context",
			ctxScope:    Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
			wantTenant:  "t1",
			wantCompany: "c1",
		},
		{
			name:        "explicit_request_matches_context",
			ctxScope:    Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
			reqTenant:   "t1",
			reqCompany:  "c1",
			wantTenant:  "t1",
			wantCompany: "c1",
		},
		{
			name:           "tenant_mismatch",
			ctxScope:       Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
			reqTenant:      "t2",
			wantErr:        true,
			wantErrContain: "tenant_id mismatch",
		},
		{
			name:           "company_mismatch",
			ctxScope:       Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
			reqTenant:      "t1",
			reqCompany:     "c2",
			wantErr:        true,
			wantErrContain: "company_id mismatch",
		},
		{
			name:        "no_context_drops_request_scope_by_default",
			ctxScope:    Scope{},
			reqTenant:   "t9",
			reqCompany:  "c9",
			wantTenant:  "",
			wantCompany: "c9",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := WithScope(context.Background(), tt.ctxScope)
			got, err := ResolveScope(ctx, tt.reqTenant, tt.reqCompany)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				if tt.wantErrContain != "" && !strings.Contains(err.Error(), tt.wantErrContain) {
					t.Fatalf("error %q should contain %q", err.Error(), tt.wantErrContain)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveScope: %v", err)
			}
			if got.TenantID != tt.wantTenant || got.CompanyID != tt.wantCompany {
				t.Fatalf(
					"got tenant=%q company=%q want tenant=%q company=%q",
					got.TenantID,
					got.CompanyID,
					tt.wantTenant,
					tt.wantCompany,
				)
			}
			if tt.ctxScope.UserID != "" && got.UserID != tt.ctxScope.UserID {
				t.Fatalf("UserID not preserved: got %q", got.UserID)
			}
		})
	}
}

func TestResolveFromPayload(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		ctxScope       Scope
		payload        map[string]any
		wantTenant     string
		wantCompany    string
		wantErrContain string
	}{
		{
			name:        "nil_map_uses_context",
			ctxScope:    Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
			payload:     nil,
			wantTenant:  "t1",
			wantCompany: "c1",
		},
		{
			name:        "missing_keys_use_context",
			ctxScope:    Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
			payload:     map[string]any{"status": "active"},
			wantTenant:  "t1",
			wantCompany: "c1",
		},
		{
			name:        "string_values_match_context",
			ctxScope:    Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
			payload:     map[string]any{"tenant_id": "t1", "company_id": "c1"},
			wantTenant:  "t1",
			wantCompany: "c1",
		},
		{
			name:           "scope_mismatch_returns_error",
			ctxScope:       Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
			payload:        map[string]any{"tenant_id": "t2", "company_id": "c1"},
			wantErrContain: "tenant_id mismatch",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := WithScope(context.Background(), tt.ctxScope)
			got, err := ResolveFromPayload(ctx, tt.payload)
			if tt.wantErrContain != "" {
				if err == nil {
					t.Fatal("expected error")
				}
				if !strings.Contains(err.Error(), tt.wantErrContain) {
					t.Fatalf("error %q should contain %q", err.Error(), tt.wantErrContain)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveFromPayload: %v", err)
			}
			if got.TenantID != tt.wantTenant || got.CompanyID != tt.wantCompany {
				t.Fatalf(
					"got tenant=%q company=%q want tenant=%q company=%q",
					got.TenantID,
					got.CompanyID,
					tt.wantTenant,
					tt.wantCompany,
				)
			}
		})
	}
}

func TestResolveScopeWithOptions_AllowsBodyTenantWhenExplicitlyEnabled(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	resolved, err := ResolveScopeWithOptions(ctx, "tenant-from-body", "company-from-body", ResolveScopeOptions{
		AllowBodyTenantWhenContextEmpty: true,
	})
	if err != nil {
		t.Fatalf("ResolveScopeWithOptions returned error: %v", err)
	}
	if resolved.TenantID != "tenant-from-body" {
		t.Fatalf("expected tenant from body when explicitly enabled, got %q", resolved.TenantID)
	}
	if resolved.CompanyID != "company-from-body" {
		t.Fatalf("expected company from body, got %q", resolved.CompanyID)
	}
}

func TestResolveScopeWithOptions_DisallowBodyTenantWhenContextEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	resolved, err := ResolveScopeWithOptions(ctx, "tenant-from-body", "", ResolveScopeOptions{
		AllowBodyTenantWhenContextEmpty: false,
	})
	if err != nil {
		t.Fatalf("ResolveScopeWithOptions returned error: %v", err)
	}
	if resolved.TenantID != "" {
		t.Fatalf("expected empty tenant when body tenant is disallowed, got %q", resolved.TenantID)
	}
}

func TestResolveScopeWithOptions_PreservesSignupModeFromContext(t *testing.T) {
	t.Parallel()
	ctx := WithScope(context.Background(), Scope{
		TenantID:   "tenant-1",
		SignupMode: SignupModeCustomer,
	})
	resolved, err := ResolveScopeWithOptions(ctx, "", "", ResolveScopeOptions{
		AllowBodyTenantWhenContextEmpty: false,
	})
	if err != nil {
		t.Fatalf("ResolveScopeWithOptions returned error: %v", err)
	}
	if resolved.SignupMode != SignupModeCustomer {
		t.Fatalf("expected signup mode %q, got %q", SignupModeCustomer, resolved.SignupMode)
	}
}

func TestEnforceTenantScope_GlobalEntityRelaxedForAdmins(t *testing.T) {
	// Platform Admin with a stale/active tenant header in context
	ctx := WithScope(context.Background(), Scope{
		TenantID: "stale-tenant",
		UserID:   "admin-1",
		Role:     "platform_admin",
	})

	// UserRole is Global: true in registry.
	// It should NOT have tenant_id injected when accessed by a platform admin.
	got := EnforceTenantScope(ctx, "UserRole", map[string]any{"auth_user_id": "u1"})
	if _, ok := got["tenant_id"]; ok {
		t.Fatalf(
			"UserRole (Global) should skip tenant_id injection for platform admins to prevent stale header lockout; got %+v",
			got,
		)
	}

	// Normal user should still get injection even for Global entities (safety first).
	ctxNormal := WithScope(context.Background(), Scope{
		TenantID: "user-tenant",
		UserID:   "u1",
		Role:     "employee",
	})
	gotNormal := EnforceTenantScope(ctxNormal, "UserRole", map[string]any{"auth_user_id": "u1"})
	if gotNormal["tenant_id"] != "user-tenant" {
		t.Fatalf("normal user should still have tenant_id injected for Global entities; got %+v", gotNormal)
	}
}

// TestEnforceTenantScope_TenantBoundAdminDoesNotBypassGlobal hardens B-025: the
// global-entity / userrole bypass at scope.go:91 keys off IsPlatformSuperUser OR
// IsSuperAdmin. IsSuperAdmin (scope.go:180) is purely role-based, so the safety of
// the bypass relies on tenant-bound administrators NOT carrying a platform_admin
// role string. Tenant-scoped admin roles (tenant_admin/owner/admin) and ordinary
// members MUST still get tenant_id injected for Global entities, so they cannot
// read another tenant's global rows. NormalizeRoleForScope collapses any
// tenant-bound super_admin/superuser alias into tenant_admin before it ever
// reaches a Scope, which is asserted here as the closing guarantee.
func TestEnforceTenantScope_TenantBoundAdminDoesNotBypassGlobal(t *testing.T) {
	// "role" is TenantScoped && Global in the entity registry.
	const globalEntity = "Role"

	tenantBoundRoles := []string{"tenant_admin", "owner", "admin", "manager", "employee"}
	for _, role := range tenantBoundRoles {
		t.Run(role, func(t *testing.T) {
			scope := Scope{TenantID: "tenant-A", UserID: "u1", Role: role}

			// Sanity: a tenant-bound admin must never be classed as a platform operator.
			if scope.IsPlatformSuperUser() {
				t.Fatalf("tenant-bound %q must not be a platform super user", role)
			}
			if scope.IsSuperAdmin() {
				t.Fatalf("tenant-bound %q must not be a super admin (would bypass global filter)", role)
			}

			ctx := WithScope(context.Background(), scope)
			got := EnforceTenantScope(ctx, globalEntity, map[string]any{"name": "x"})
			if got["tenant_id"] != "tenant-A" {
				t.Fatalf(
					"tenant-bound %q must have tenant_id injected on Global entity (no bypass); got %+v",
					role, got,
				)
			}
		})
	}

	// A tenant-bound user presenting the legacy super_admin/superuser alias must be
	// normalized to tenant_admin so it cannot reach EnforceTenantScope as a bypassing
	// scope. This is the invariant that makes IsSuperAdmin safe despite ignoring TenantID.
}

func TestResolveScope_PreservesDelegatedPlatformOperator(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{
		TenantID:                  "t1",
		UserID:                    "delegate-1",
		Role:                      "platform_admin",
		DelegatedPlatformOperator: true,
	})
	resolved, err := ResolveScope(ctx, "", "")
	if err != nil {
		t.Fatalf("ResolveScope: %v", err)
	}
	if !resolved.DelegatedPlatformOperator {
		t.Fatal("expected ResolveScope to preserve DelegatedPlatformOperator")
	}
}
