//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestResolveRuleRoleCodesMatchesScopedGet(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}
	const flags = pluginkit.FlagTenantScoped | pluginkit.FlagCompanyScoped | pluginkit.FlagGlobal |
		pluginkit.FlagArchivable | pluginkit.FlagDefaultActive
	entitywire.ManifestEntities([]pluginkit.Manifest{
		pluginkit.New("commission_it").Title("Commission IT").EntityWithPolicy("role", "roles", flags).Build(),
	})
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	company, other, tenantID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, company, "Commission IT", "Commission A")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, other, "Commission IT", "Commission B")
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: company, Role: "manager"})
	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	svc := &Service{deps: pluginkit.ServiceDeps{CRUD: port}}
	var rules []commissionRule
	var expected []string
	for _, tc := range []struct {
		code            string
		tenant, company any
	}{
		{"global", nil, nil}, {"mine", tenantID, company}, {"archived", tenantID, company},
		{"elsewhere", tenantID, other}, {"no_company", tenantID, nil}, {"deleted", tenantID, company},
	} {
		id := uuid.NewString()
		_, err := db.Exec(ctx, `INSERT INTO roles (id, tenant_id, company_id, name, role_code, archived, deleted_at)
			VALUES ($1, $2, $3, $1, $4, $5, CASE WHEN $6 THEN now() END)`,
			id, tc.tenant, tc.company, tc.code, tc.code == "archived", tc.code == "deleted")
		if err != nil {
			t.Fatal(err)
		}
		row, err := port.Get(ctx, "Role", id)
		if err != nil && !apperr.IsNotFound(err) {
			t.Fatal(err)
		}
		rules = append(rules, commissionRule{RoleID: id})
		expected = append(expected, conv.AsString(row["role_code"]))
	}
	if err := svc.resolveRuleRoleCodes(ctx, rules); err != nil {
		t.Fatal(err)
	}
	for i, rule := range rules {
		if rule.RoleCode != expected[i] {
			t.Fatalf("role %d resolved to %q, scoped Get returned %q", i, rule.RoleCode, expected[i])
		}
	}
}
