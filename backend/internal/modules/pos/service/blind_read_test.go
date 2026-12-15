package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TestBlindClose_EntityReadsHideTheTillCash: with blind close on, the session's
// cashier reading cashier sessions and registers through the entities API (the
// Cashier Sessions page, the register picker) gets no running cash: not the
// session's takings and not the open register's balance, which is the
// expected drawer cash. A supervisor reads both; the internal service is not
// affected.
func TestBlindClose_EntityReadsHideTheTillCash(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0, "total_cash": 40.0, "total_sales": 40.0})
	sessions, registers := BlindReadServices(f.svc)

	// Off: everyone reads the figures.
	reg, err := registers.Get(f.ctx, "reg-1")
	if err != nil {
		t.Fatal(err)
	}
	if reg["current_balance"] == nil {
		t.Fatalf("blind close off: register lost current_balance: %v", reg)
	}

	seedPOSSetting(f, possettings.KeyBlindClose, true)

	reg, err = registers.Get(f.ctx, "reg-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg["current_balance"]; ok {
		t.Errorf("cashier's blind register read carries current_balance = %v", reg["current_balance"])
	}
	rows, _, err := registers.List(f.ctx, map[string]any{}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if _, ok := row["current_balance"]; ok {
			t.Errorf("cashier's blind register list carries current_balance = %v", row["current_balance"])
		}
	}
	sess, err := sessions.Get(f.ctx, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"total_cash", "total_sales", "expected_balance"} {
		if v, ok := sess[key]; ok && v != nil {
			t.Errorf("cashier's blind session read carries %s = %v", key, v)
		}
	}
	list, err := sessions.ListData(f.ctx, map[string]any{}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0]["total_cash"] != nil {
		t.Fatalf("cashier's blind session list carries figures: %v", list)
	}

	// The service itself still reads the drawer (open and close use it).
	if internal, err := f.svc.Registers().Get(f.ctx, "reg-1"); err != nil || internal["current_balance"] == nil {
		t.Fatalf("internal register read lost current_balance: %v %v", internal, err)
	}

	supervisor := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "sup-1", Role: "supervisor"})
	if reg, err := registers.Get(supervisor, "reg-1"); err != nil || reg["current_balance"] == nil {
		t.Fatalf("supervisor's register read lost current_balance: %v %v", reg, err)
	}
	if sess, err := sessions.Get(supervisor, "sess-1"); err != nil || sess["total_cash"] == nil {
		t.Fatalf("supervisor's session read lost total_cash: %v %v", sess, err)
	}

	// The till's typed register (getPosInitData, resolvePosRegisterContext).
	balance := 999.0
	typed := &types.Register{Status: "open", CurrentBalance: &balance}
	typed.CompanyID = "c1"
	if err := f.svc.blindRegister(f.ctx, typed); err != nil {
		t.Fatal(err)
	}
	if typed.CurrentBalance != nil {
		t.Errorf("cashier's blind typed register carries current_balance = %v", *typed.CurrentBalance)
	}
}
