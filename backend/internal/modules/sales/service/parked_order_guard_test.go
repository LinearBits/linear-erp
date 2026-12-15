package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func parkedOrderFixture(t *testing.T) parkedOrderGuard {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed(parkedOrderEntity, map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"cashier_id": "u-parker", "created_by_id": "u-parker", "status": "parked",
	})
	repo.Seed(parkedOrderEntity, map[string]any{
		"id": "po-other-co", "tenant_id": "t1", "company_id": "c2", "register_id": "reg-9",
		"cashier_id": "u-parker", "status": "parked",
	})
	return parkedOrderGuard{repo: crud.NewCRUDPort(repo), auth: authztest.RealAuthorizationPort()}
}

func parkedCtx(userID, role, tillRegister string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: userID, Role: role, TillRegisterID: tillRegister,
	})
}

// The parker is the caller: a client-sent cashier or creator is replaced, and
// a till parks only on its own register.
func TestParkedOrderCreateStampsTheParker(t *testing.T) {
	g := parkedOrderFixture(t)
	data := map[string]any{"register_id": "reg-1", "cashier_id": "someone-else", "created_by_id": "someone-else", "recalled_by_cashier_id": "x"}
	if err := g.normalizeCreate(parkedCtx("u-parker", "cashier", "reg-1"), data); err != nil {
		t.Fatal(err)
	}
	if data["cashier_id"] != "u-parker" || data["created_by_id"] != "u-parker" || data["recalled_by_cashier_id"] != nil {
		t.Fatalf("stamped = %v", data)
	}
	if err := g.normalizeCreate(parkedCtx("u-parker", "cashier", "reg-2"), map[string]any{"register_id": "reg-1"}); !apperr.IsForbidden(err) {
		t.Fatalf("parking on another till's register = %v, want forbidden", err)
	}
	if err := g.normalizeCreate(parkedCtx("u-parker", "cashier", ""), map[string]any{}); apperr.HTTPStatus(err) != 422 {
		t.Fatalf("no register = %v, want 422", err)
	}
}

// Only the parker, or a POS manager or supervisor, may resume, discard or
// delete a parked order, on its own register and company.
func TestParkedOrderResumeAndDeleteOwnership(t *testing.T) {
	g := parkedOrderFixture(t)
	resume := func(ctx context.Context, id string, extra map[string]any) error {
		data := map[string]any{"status": "retrieved", "recalled_by_register_id": "reg-1"}
		for k, v := range extra {
			data[k] = v
		}
		return g.normalizeUpdate(ctx, id, data)
	}
	if err := resume(parkedCtx("u-other", "cashier", "reg-1"), "po-1", nil); appErrReason(err) != "parked_order_not_yours" {
		t.Fatalf("another cashier resuming = %v, want parked_order_not_yours", err)
	}
	if err := g.beforeDelete(parkedCtx("u-other", "cashier", "reg-1"), "po-1"); !apperr.IsForbidden(err) {
		t.Fatalf("another cashier deleting = %v, want forbidden", err)
	}
	if err := g.normalizeUpdate(parkedCtx("u-other", "cashier", "reg-1"), "po-1", map[string]any{"status": "voided"}); !apperr.IsForbidden(err) {
		t.Fatalf("another cashier discarding = %v, want forbidden", err)
	}
	if err := resume(parkedCtx("u-parker", "cashier", "reg-2"), "po-1", nil); appErrReason(err) != "till_register_mismatch" {
		t.Fatalf("the parker on another till = %v, want till_register_mismatch", err)
	}
	if err := resume(parkedCtx("u-parker", "cashier", ""), "po-1", map[string]any{"recalled_by_register_id": "reg-2"}); appErrReason(err) != "parked_order_other_register" {
		t.Fatalf("resumed onto another register = %v, want parked_order_other_register", err)
	}
	if err := resume(parkedCtx("u-parker", "cashier", "reg-1"), "po-1", map[string]any{"cashier_id": "u-other"}); !apperr.IsForbidden(err) {
		t.Fatalf("handing the order to another cashier = %v, want forbidden", err)
	}
	if err := resume(parkedCtx("u-parker", "cashier", "reg-1"), "po-other-co", nil); !apperr.IsNotFound(err) {
		t.Fatalf("another company's order = %v, want not found", err)
	}
	data := map[string]any{"status": "retrieved", "recalled_by_cashier_id": "spoofed"}
	if err := g.normalizeUpdate(parkedCtx("u-parker", "cashier", "reg-1"), "po-1", data); err != nil {
		t.Fatalf("the parker resuming: %v", err)
	}
	if data["recalled_by_cashier_id"] != "u-parker" || data["recalled_by_register_id"] != "reg-1" {
		t.Fatalf("resume stamped %v", data)
	}
	for _, role := range []string{"manager", "supervisor"} {
		if err := resume(parkedCtx("u-boss", role, "reg-1"), "po-1", nil); err != nil {
			t.Fatalf("%s resuming another cashier's order: %v", role, err)
		}
		if err := g.beforeDelete(parkedCtx("u-boss", role, ""), "po-1"); err != nil {
			t.Fatalf("%s deleting another cashier's order: %v", role, err)
		}
	}
}

// Through the entity service: another cashier can neither update, void nor
// delete the order; its parker can.
func TestParkedOrderServiceGuardsEveryWrite(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(parkedOrderEntity, map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"cashier_id": "u-parker", "created_by_id": "u-parker", "status": "parked",
	})
	svc := newParkedOrderService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}), authztest.RealAuthorizationPort())
	other := parkedCtx("u-other", "cashier", "reg-1")
	if _, err := svc.Update(other, "po-1", map[string]any{"status": "voided"}); !apperr.IsForbidden(err) {
		t.Fatalf("update by another cashier = %v, want forbidden", err)
	}
	if _, err := svc.Void(other, "po-1"); err == nil {
		t.Fatal("another cashier voided the order")
	}
	if err := svc.Delete(other, "po-1"); !apperr.IsForbidden(err) {
		t.Fatalf("delete by another cashier = %v, want forbidden", err)
	}
	if row, err := svc.Update(parkedCtx("u-parker", "cashier", "reg-1"), "po-1", map[string]any{"status": "retrieved"}); err != nil || row["recalled_by_cashier_id"] != "u-parker" {
		t.Fatalf("the parker resuming = %v, %v", row, err)
	}
}
