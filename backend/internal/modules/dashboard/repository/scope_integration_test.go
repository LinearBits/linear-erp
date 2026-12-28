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

func TestDashboardScopeOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)
	repo := New(pool)
	tenantID, companyA, companyB := uuid.NewString(), "co-"+uuid.NewString(), "co-"+uuid.NewString()
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Dashboard Scope Tenant')`, []any{tenantID}},
		{`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Company A', 'EGP')`, []any{companyA, tenantID}},
		{`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Company B', 'EGP')`, []any{companyB, tenantID}},
	} {
		if _, err := tx.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Now().UTC()
	sharedDef, companyADef, companyBDef := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, item := range []struct {
		id, company  string
		defaultValue bool
	}{
		{sharedDef, "", false},
		{companyADef, companyA, true},
		{companyBDef, companyB, true},
	} {
		if err := repo.SaveDashboardTemplate(ctx, item.id, tenantID, item.company, "sales", "Sales", "tenant", "", "", item.defaultValue, nil, now); err != nil {
			t.Fatalf("save definition %s: %v", item.id, err)
		}
	}
	for _, scope := range []struct {
		company string
		want    int
	}{
		{"", 1}, {companyA, 2}, {companyB, 2},
	} {
		items, err := repo.ListDashboardTemplates(ctx, tenantID, scope.company, "sales")
		if err != nil || len(items) != scope.want {
			t.Fatalf("templates for %q = %+v, err=%v; want %d", scope.company, items, err, scope.want)
		}
	}

	for _, company := range []string{companyA, companyB} {
		if err := repo.AssignDashboardToRole(ctx, uuid.NewString(), tenantID, company, "sales", "Cashier", "cashier", "", true, nil, now); err != nil {
			t.Fatalf("assign role for %s: %v", company, err)
		}
	}
	var roleDefaults int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM dashboard_definitions WHERE tenant_id=$1::uuid AND role_id='cashier' AND is_default`, tenantID).Scan(&roleDefaults); err != nil || roleDefaults != 2 {
		t.Fatalf("role defaults=%d err=%v; want one per company", roleDefaults, err)
	}

	sharedWidget, companyWidget := uuid.NewString(), uuid.NewString()
	saveWidget := func(callCtx context.Context, id, company, definitionID, key string) error {
		return repo.SaveWidgetInstance(callCtx, id, tenantID, company, definitionID, key, "kpi-metric", "Revenue", []byte(`{}`), "md", "", true, []byte(`{}`), "", now)
	}
	if err := saveWidget(ctx, sharedWidget, "", sharedDef, "sales"); err != nil {
		t.Fatal(err)
	}
	if err := saveWidget(ctx, companyWidget, companyA, sharedDef, "sales"); err != nil {
		t.Fatalf("company widget may reference tenant-wide definition: %v", err)
	}
	for _, scope := range []struct {
		company string
		want    int
	}{
		{"", 1}, {companyA, 2}, {companyB, 1},
	} {
		items, err := repo.ListWidgetInstances(ctx, tenantID, scope.company, "sales")
		if err != nil || len(items) != scope.want {
			t.Fatalf("widgets for %q = %+v, err=%v; want %d", scope.company, items, err, scope.want)
		}
	}

	expectFailure := func(label string, call func(context.Context) error) {
		t.Helper()
		savepoint, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = savepoint.Rollback(context.Background()) }()
		if err := call(db.ContextWithTx(ctx, savepoint)); err == nil {
			t.Fatalf("%s unexpectedly succeeded", label)
		}
	}
	expectFailure("cross-company definition", func(callCtx context.Context) error {
		return saveWidget(callCtx, uuid.NewString(), companyB, companyADef, "sales")
	})
	expectFailure("wrong dashboard key", func(callCtx context.Context) error {
		return saveWidget(callCtx, uuid.NewString(), companyA, sharedDef, "inventory")
	})
	expectFailure("cross-company definition update", func(callCtx context.Context) error {
		return repo.SaveDashboardTemplate(callCtx, companyADef, tenantID, companyB, "sales", "Wrong", "tenant", "", "", false, nil, now)
	})
	expectFailure("wrong dashboard key update", func(callCtx context.Context) error {
		return repo.SaveDashboardTemplate(callCtx, companyADef, tenantID, companyA, "inventory", "Wrong", "tenant", "", "", false, nil, now)
	})
	expectFailure("cross-company role update", func(callCtx context.Context) error {
		return repo.AssignDashboardToRole(callCtx, companyADef, tenantID, companyB, "sales", "Wrong", "cashier", "", true, nil, now)
	})
	expectFailure("cross-company widget update", func(callCtx context.Context) error {
		return saveWidget(callCtx, companyWidget, companyB, sharedDef, "sales")
	})
	expectFailure("wrong widget definition update", func(callCtx context.Context) error {
		return saveWidget(callCtx, companyWidget, companyA, companyADef, "sales")
	})
	expectFailure("wrong widget dashboard update", func(callCtx context.Context) error {
		return saveWidget(callCtx, companyWidget, companyA, sharedDef, "inventory")
	})
	expectFailure("company deleting shared widget", func(callCtx context.Context) error {
		return repo.DeleteWidgetInstance(callCtx, sharedWidget, tenantID, companyA)
	})
	expectFailure("tenant deleting company widget", func(callCtx context.Context) error {
		return repo.DeleteWidgetInstance(callCtx, companyWidget, tenantID, "")
	})
	if err := repo.DeleteWidgetInstance(ctx, companyWidget, tenantID, companyA); err != nil {
		t.Fatalf("owner delete: %v", err)
	}
	expectFailure("resave deleted widget", func(callCtx context.Context) error {
		return saveWidget(callCtx, companyWidget, companyA, sharedDef, "sales")
	})
	var deleted bool
	if err := tx.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM dashboard_widget_instances WHERE id=$1`, companyWidget).Scan(&deleted); err != nil || !deleted {
		t.Fatalf("owner delete persisted=%v err=%v", deleted, err)
	}
}
