package service

import (
	"context"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPosModifierGroupAndOptionValidationOnUpdate(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	deps, repo := depstest.Stored(t, "POSModifierGroup",
		map[string]any{
			"id": "mg-1", "tenant_id": "t1", "company_id": "c1",
			"name": "Toppings", "selection_mode": "multiple", "min_select": 1, "max_select": 3, "is_active": true,
		},
	)
	repo.Seed("POSModifierOption", map[string]any{
		"id": "mo-1", "tenant_id": "t1", "company_id": "c1",
		"group_id": "mg-1", "name": "Olives", "price_delta": 1.0, "is_active": true,
	})

	groups := newPosModifierGroupService(deps)
	if _, err := groups.Update(ctx, "mg-1", map[string]any{"min_select": 4}); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "min_select") {
		t.Fatalf("expected min_select > max_select error on partial update, got %v", err)
	}
	if _, err := groups.Update(ctx, "mg-1", map[string]any{"selection_mode": "single"}); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "single selection") {
		t.Fatalf("expected single mode max_select > 1 error on partial update, got %v", err)
	}

	options := newPosModifierOptionService(deps)
	if _, err := options.Update(ctx, "mo-1", map[string]any{"group_id": "   "}); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "group_id") {
		t.Fatalf("expected blank group_id rejection on update, got %v", err)
	}
}

func TestCashReasonUpdateRejectsBlankLabelAndScopesCompanyDuplicates(t *testing.T) {
	deps, repo := depstest.Stored(t, "CashTransactionReason",
		map[string]any{"id": "r-c1-a", "tenant_id": "t1", "company_id": "c1", "label": "Petty Cash", "reason_type": "cash_out", "is_active": true},
		map[string]any{"id": "r-c1-b", "tenant_id": "t1", "company_id": "c1", "label": "Safe Drop", "reason_type": "cash_out", "is_active": true},
		map[string]any{"id": "r-c2-a", "tenant_id": "t1", "company_id": "c2", "label": "Bank Run", "reason_type": "cash_in", "is_active": true},
	)
	_ = repo
	reasons := newCashTransactionReasonService(deps)
	c1Ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	if _, err := reasons.Update(c1Ctx, "r-c1-b", map[string]any{"label": "   "}); !apperr.IsBadRequest(err) {
		t.Fatalf("expected blank label rejection on update, got %v", err)
	}
	if _, err := reasons.Update(c1Ctx, "r-c1-b", map[string]any{"label": "petty cash"}); !apperr.IsConflict(err) {
		t.Fatalf("expected same-company duplicate label conflict on update, got %v", err)
	}
	if _, err := reasons.Update(c1Ctx, "r-c1-b", map[string]any{"label": "Bank Run"}); err != nil {
		t.Fatalf("expected other-company label not to conflict on update, got %v", err)
	}
}

func TestAdjustRegisterCash_TrimsRegisterAndSessionIDsForReplay(t *testing.T) {
	f := newCloseFixture(t, map[string]any{})
	first, err := f.svc.AdjustRegisterCash(f.ctx, plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID: "reg-1", SessionID: "sess-1", Type: "pay_in", Amount: 10, IdempotencyKey: "trim-replay-1",
	})
	if err != nil {
		t.Fatalf("first AdjustRegisterCash: %v", err)
	}
	replay, err := f.svc.AdjustRegisterCash(f.ctx, plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID: " reg-1 ", SessionID: " sess-1 ", Type: "pay_in", Amount: 10, IdempotencyKey: "trim-replay-1",
	})
	if err != nil || replay == nil || replay.ID != first.ID {
		t.Fatalf("trimmed replay = %+v, %v; want %s", replay, err, first.ID)
	}
}
