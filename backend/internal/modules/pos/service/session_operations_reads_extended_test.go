package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestParsePayloadPageSizeAcceptsNumericPayloads(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload map[string]any
		page    int
		size    int
	}{
		{"integers", map[string]any{"page": 2, "size": 20}, 2, 20},
		{"JSON numbers", map[string]any{"page": json.Number("3"), "limit": json.Number("10")}, 3, 10},
		{"size cap", map[string]any{"page": float64(2), "size": float64(10000)}, 2, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, size, err := parsePayloadPageSize(tc.payload, 1, 50, 500)
			if err != nil {
				t.Fatal(err)
			}
			if page != tc.page || size != tc.size {
				t.Fatalf("page=%d size=%d, want page=%d size=%d", page, size, tc.page, tc.size)
			}
		})
	}
}

func TestParsePayloadPageSizeRejectsInvalidAndOverflowingValues(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload map[string]any
	}{
		{"fractional page", map[string]any{"page": 2.5}},
		{"zero size", map[string]any{"size": 0}},
		{"malformed limit", map[string]any{"limit": "many"}},
		{"page conversion overflow", map[string]any{"page": 1e30}},
		{"offset overflow", map[string]any{"page": 5_000_000, "size": 500}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := parsePayloadPageSize(tc.payload, 1, 50, 500); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestGetSessionFromPayload_ReturnsSession(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-get", "tenant_id": "t1", "company_id": "c1",
		"register_id": "reg-1", "cashier_id": "emp-u1", "status": "open",
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	out, err := svc.GetSessionFromPayload(ctx, "sess-get")
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("expected map, got %T", out)
	}
	session, _ := payload["session"].(map[string]any)
	if session["id"] != "sess-get" {
		t.Fatalf("session=%v", session)
	}
}

func TestGetSessionFromPayload_RequiresID(t *testing.T) {
	svc := NewService(POSTestDeps(crud.NewCRUDPort(testutil.NewMockEntityRepository())), testPOSRepo(testutil.NewMockEntityRepository()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "cashier"})
	_, err := svc.GetSessionFromPayload(ctx, "")
	if err == nil {
		t.Fatal("expected bad request")
	}
}

func TestGetSessionSummaryFromPayload_ComputesTotals(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-sum", "tenant_id": "t1", "company_id": "c1",
		"register_id": "reg-1", "cashier_id": "emp-u1", "status": "open",
		"total_sales": 150.0, "expected_cash": 150.0,
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	out, err := svc.GetSessionSummaryFromPayload(ctx, "sess-sum")
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("expected map, got %T", out)
	}
	summary, _ := payload["summary"].(map[string]any)
	if summary["session_id"] != "sess-sum" {
		t.Fatalf("summary=%v", summary)
	}
}

func TestGetRegisterFromPayload(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "name": "Front",
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager",
	})

	out, err := svc.GetRegisterFromPayload(ctx, map[string]any{"register_id": "reg-1"})
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("expected map, got %T", out)
	}
	reg, _ := payload["register"].(map[string]any)
	if reg["id"] != "reg-1" {
		t.Fatalf("register=%v", reg)
	}
}
