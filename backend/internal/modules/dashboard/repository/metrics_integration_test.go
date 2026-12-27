//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Assigning an existing template to a role keeps the name the designer gave
// it; only a new role template is named after the role.
func TestAssignDashboardToRoleKeepsTemplateLabel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)

	tn, co := uuid.NewString(), "co-"+uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Dashboard Tenant')`, tn); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Dashboard Co', 'EGP')`, co, tn); err != nil {
		t.Fatal(err)
	}
	repo := New(pool)
	now := time.Now().UTC()
	label := func(id string) (label, scope, role string) {
		t.Helper()
		if err := tx.QueryRow(ctx, `SELECT label, scope, COALESCE(role_id, '') FROM dashboard_definitions WHERE id = $1`, id).Scan(&label, &scope, &role); err != nil {
			t.Fatal(err)
		}
		return
	}

	existing := uuid.NewString()
	if err := repo.SaveDashboardTemplate(ctx, existing, tn, co, "home", "Sales team", "tenant", "", "", false, nil, now); err != nil {
		t.Fatal(err)
	}
	if err := repo.AssignDashboardToRole(ctx, existing, tn, co, "home", "", "role-1", "", true, nil, now); err != nil {
		t.Fatal(err)
	}
	if l, scope, role := label(existing); l != "Sales team" || scope != "role" || role != "role-1" {
		t.Fatalf("assigned template = %q %s %s, want its label kept, scope role, role-1", l, scope, role)
	}
	if err := repo.AssignDashboardToRole(ctx, existing, tn, co, "home", "Floor staff", "role-1", "", true, nil, now); err != nil {
		t.Fatal(err)
	}
	if l, _, _ := label(existing); l != "Floor staff" {
		t.Fatalf("relabelled template = %q, want Floor staff", l)
	}

	created := uuid.NewString()
	if err := repo.AssignDashboardToRole(ctx, created, tn, co, "home", "", "role-2", "", true, nil, now); err != nil {
		t.Fatal(err)
	}
	if l, _, _ := label(created); l != "Role dashboard (role-2)" {
		t.Fatalf("new role template = %q, want it named after the role", l)
	}
}
