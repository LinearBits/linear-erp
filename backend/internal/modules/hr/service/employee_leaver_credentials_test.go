package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Ending someone's employment clears their till PIN and badge in the same
// save, whether or not they have a login; an edit that keeps them working, or
// sends the badge back with a leaver status, keeps nothing behind.
func TestEmployeeLeaverLosesTillCredentials(t *testing.T) {
	for _, status := range []string{"terminated", " Resigned "} {
		t.Run(status, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedTestCompanies(repo)
			repo.Seed("Employee", map[string]any{
				"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Sam Example",
				"employment_status": "active", "pos_role": "cashier",
				"pos_pin_hash": "$2a$hash", "pos_pin_fingerprint": "fp-1", "badge_id": "B-100",
			})
			registry := pluginkit.NewServiceRegistry()
			registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
			registry.Register(plugincaps.CapUserWrite, &fakeUserWrite{})
			svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
				CRUD: crud.NewCRUDPort(repo), Registry: registry, TxMgr: testTxManager{},
			}))
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

			if _, err := svc.Employees().Update(ctx, "emp-1", map[string]any{"job_title": "Clerk", "badge_id": "B-100"}); err != nil {
				t.Fatal(err)
			}
			row, _ := repo.Get(ctx, "Employee", "emp-1")
			if conv.AsString(row["pos_pin_hash"]) == "" || conv.AsString(row["badge_id"]) != "B-100" {
				t.Fatalf("an edit of a working employee dropped their credentials: %v", row)
			}

			if _, err := svc.Employees().Update(ctx, "emp-1", map[string]any{"employment_status": status, "badge_id": "B-100"}); err != nil {
				t.Fatal(err)
			}
			row, _ = repo.Get(ctx, "Employee", "emp-1")
			for _, field := range []string{"pos_pin_hash", "pos_pin_fingerprint", "badge_id"} {
				if v := conv.AsString(row[field]); v != "" {
					t.Errorf("%s = %q after the employment ended", field, v)
				}
			}
		})
	}
}
