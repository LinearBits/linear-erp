package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericRegisterWritesLeaveTheDrawerAlone(t *testing.T) {
	created := map[string]any{"name": "Front", "status": "open", "current_balance": 50.0}
	if err := normalizeRegisterCreate(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	if created["status"] != "closed" || created["current_balance"] != nil {
		t.Fatalf("create payload = %#v", created)
	}
	if err := entitypolicy.CheckGenericStatusChange("register", nil, map[string]any{"status": "open"}); err == nil {
		t.Fatal("a generic create cannot open a register")
	}

	patched := map[string]any{"name": "Front", "status": "open", "current_balance": 9.0, "is_locked": true}
	if err := normalizeRegisterUpdate(context.Background(), "reg-1", patched); err != nil {
		t.Fatal(err)
	}
	if _, ok := patched["status"]; ok || patched["current_balance"] != nil || patched["is_locked"] != nil {
		t.Fatalf("update payload = %#v", patched)
	}
	if patched["name"] != "Front" {
		t.Fatalf("name = %#v", patched["name"])
	}
	existing := map[string]any{"status": "closed"}
	if err := entitypolicy.CheckGenericStatusChange("register", existing, map[string]any{"status": "open"}); err == nil {
		t.Fatal("a generic update cannot open a register")
	}

	domain := withRegisterDomainWrite(context.Background())
	opened := map[string]any{"status": "open", "current_balance": 20.0}
	if err := normalizeRegisterUpdate(domain, "reg-1", opened); err != nil {
		t.Fatal(err)
	}
	if opened["status"] != "open" || opened["current_balance"] != 20.0 {
		t.Fatalf("domain update = %#v", opened)
	}

	f := newCloseFixture(t, map[string]any{"status": "open"})
	f.repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "name": "Front",
		"status": "open", "current_balance": 80.0,
	})
	if _, err := f.svc.Registers().Update(f.ctx, "reg-1", map[string]any{
		"name": "Side", "status": "closed", "current_balance": 1,
	}); err != nil {
		t.Fatal(err)
	}
	row, _ := f.repo.Get(f.ctx, "Register", "reg-1")
	if row["name"] != "Side" || row["status"] != "open" || row["current_balance"] != 80.0 {
		t.Fatalf("register = %#v", row)
	}
}

func TestARegisterWithAnOpenSessionCannotBeArchived(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"status": "open"})
	hook := f.svc.registers.Config().AfterLifecycle
	err := hook(f.ctx, "reg-1", crud.LifecycleArchive, nil)
	if err == nil || !strings.Contains(err.Error(), "close its session first") {
		t.Fatalf("archive with open session: want refusal, got %v", err)
	}
	if err := hook(f.ctx, "reg-1", crud.LifecycleRestore, nil); err != nil {
		t.Fatalf("restore: %v", err)
	}
	f.repo.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "status": "closed"})
	if err := hook(f.ctx, "reg-1", crud.LifecycleArchive, nil); err != nil {
		t.Fatalf("archive with no open session: %v", err)
	}
}

func TestARegisterOpeningBalanceCannotBeNegative(t *testing.T) {
	if err := normalizeRegisterCreate(context.Background(), map[string]any{"name": "Front", "opening_balance": -50.0}); err == nil {
		t.Fatal("create with a negative opening balance must be refused")
	}
	if err := normalizeRegisterUpdate(context.Background(), "reg-1", map[string]any{"opening_balance": "-1"}); err == nil {
		t.Fatal("update to a negative opening balance must be refused")
	}
	if err := normalizeRegisterUpdate(context.Background(), "reg-1", map[string]any{"opening_balance": 150.5}); err != nil {
		t.Fatalf("a positive opening balance: %v", err)
	}
}

// A register created without a number gets the next in the company's REG-nn
// sequence (past archived and hand-typed ones) and uses it as its code.
func TestANewRegisterGetsTheNextRegisterNumber(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"status": "closed"})
	f.repo.Seed("Register", map[string]any{
		"id": "reg-3", "tenant_id": "t1", "company_id": "c1", "name": "Old", "register_number": "REG-03", "archived": true,
	})
	row, err := f.svc.Registers().Create(f.ctx, map[string]any{"name": "Side", "company_id": "c1", "tenant_id": "t1"})
	if err != nil {
		t.Fatal(err)
	}
	if row["register_number"] != "REG-04" || row["code"] != "REG-04" {
		t.Fatalf("register_number = %v, code = %v; want REG-04", row["register_number"], row["code"])
	}
	kept, err := f.svc.Registers().Create(f.ctx, map[string]any{"name": "Typed", "register_number": "TILL-A", "company_id": "c1", "tenant_id": "t1"})
	if err != nil {
		t.Fatal(err)
	}
	if kept["register_number"] != "TILL-A" || kept["code"] != "TILL-A" {
		t.Fatalf("typed number = %v, code = %v", kept["register_number"], kept["code"])
	}
}
