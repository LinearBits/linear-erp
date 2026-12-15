package service

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func newTaxEntryTestService(t *testing.T) (*DefaultService, plugincaps.CRUDPort) {
	t.Helper()
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	reg := pluginkit.NewServiceRegistry()
	return NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: reg}), &fakeRepo{}).(*DefaultService), port
}

func taxEntriesFor(t *testing.T, ctx context.Context, port plugincaps.CRUDPort, entityType, entityID string) map[string]map[string]any {
	t.Helper()
	rows, _, err := port.List(ctx, string(types.EntityTaxEntry), map[string]any{"entity_type": entityType, "entity_id": entityID}, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	byRule := map[string]map[string]any{}
	for _, r := range rows {
		byRule[r["tax_rule_id"].(string)] = r
	}
	return byRule
}

func TestTaxEntryDocumentWritesRequireTenantAndCompany(t *testing.T) {
	for _, tc := range []struct {
		name  string
		scope tenant.Scope
	}{
		{"no scope", tenant.Scope{}},
		{"tenant only", tenant.Scope{TenantID: "t1"}},
		{"company only", tenant.Scope{CompanyID: "c1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, port := newTaxEntryTestService(t)
			validCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			lines := []map[string]any{{"tax_rule_id": "r1", "tax_amount": 1.0, "tax_rate": 10.0}}
			if err := svc.PersistTaxEntriesForOrder(validCtx, "sale", "s-1", lines); err != nil {
				t.Fatal(err)
			}
			ctx := tenant.WithScope(context.Background(), tc.scope)
			persistErr := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-2", lines)
			voidErr := svc.VoidTaxEntriesForEntity(ctx, "sale", "s-1", "voided")
			if persistErr == nil || voidErr == nil {
				t.Fatalf("missing scope persist = %v, void = %v; want both rejected", persistErr, voidErr)
			}
			if got := taxEntriesFor(t, validCtx, port, "sale", "s-1")["r1"]["status"]; got != "applied" {
				t.Fatalf("scoped tax entry status = %v, want applied", got)
			}
			if got := taxEntriesFor(t, validCtx, port, "sale", "s-2"); len(got) != 0 {
				t.Fatalf("unscoped tax entries = %v, want none", got)
			}
		})
	}
}

func TestTaxEntriesStayWithinCompany(t *testing.T) {
	svc, port := newTaxEntryTestService(t)
	first := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	second := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2"})
	for _, tc := range []struct {
		ctx    context.Context
		amount float64
	}{
		{first, 1.0},
		{second, 2.0},
	} {
		if err := svc.PersistTaxEntriesForOrder(tc.ctx, "sale", "shared-id", []map[string]any{{
			"tax_rule_id": "r1", "tax_amount": tc.amount, "tax_rate": 10.0,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.VoidTaxEntriesForEntity(first, "sale", "shared-id", "cancelled"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ctx       context.Context
		companyID string
		amount    float64
		status    string
	}{
		{first, "c1", 1.0, "voided"},
		{second, "c2", 2.0, "applied"},
	} {
		rows, _, err := port.List(tc.ctx, string(types.EntityTaxEntry), map[string]any{
			"tenant_id": "t1", "company_id": tc.companyID, "entity_type": "sale", "entity_id": "shared-id",
		}, 10, 0)
		if err != nil || len(rows) != 1 || rows[0]["amount"] != tc.amount || rows[0]["status"] != tc.status {
			t.Fatalf("company %s entries = %v, err = %v", tc.companyID, rows, err)
		}
	}
}

func TestPersistTaxEntriesRejectsChangedRetry(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []map[string]any
	}{
		{"amount", []map[string]any{{"tax_rule_id": "r1", "tax_amount": 2.0, "tax_rate": 10.0}}},
		{"rate", []map[string]any{{"tax_rule_id": "r1", "tax_amount": 1.0, "tax_rate": 11.0}}},
		{"rule omitted", []map[string]any{{"tax_rule_id": "r2", "tax_amount": 1.0, "tax_rate": 10.0}}},
		{"all rules omitted", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, port := newTaxEntryTestService(t)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-1", []map[string]any{{
				"tax_rule_id": "r1", "tax_amount": 1.0, "tax_rate": 10.0,
			}}); err != nil {
				t.Fatal(err)
			}
			err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-1", tc.lines)
			if !apperr.IsConflict(err) {
				t.Fatalf("changed %s retry err = %v, want conflict", tc.name, err)
			}
			entries := taxEntriesFor(t, ctx, port, "sale", "s-1")
			if len(entries) != 1 {
				t.Fatalf("changed retry created new entries: %v", entries)
			}
			row := entries["r1"]
			if row["amount"] != 1.0 || row["rate"] != 10.0 {
				t.Fatalf("stored entry changed on retry: %+v", row)
			}
		})
	}
}

func TestPersistTaxEntriesCompletesPartialWrite(t *testing.T) {
	svc, port := newTaxEntryTestService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := port.Create(ctx, string(types.EntityTaxEntry), map[string]any{
		"id": "entry-1", "tenant_id": "t1", "company_id": "c1", "entity_type": "sale",
		"entity_id": "s-1", "tax_rule_id": "r1", "amount": 1.0, "rate": 10.0, "status": "applied",
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-1", []map[string]any{
		{"tax_rule_id": "r1", "tax_amount": 1.0, "tax_rate": 10.0},
		{"tax_rule_id": "r2", "tax_amount": 2.0, "tax_rate": 5.0},
	}); err != nil {
		t.Fatal(err)
	}
	entries := taxEntriesFor(t, ctx, port, "sale", "s-1")
	if len(entries) != 2 || entries["r1"]["amount"] != 1.0 || entries["r2"]["amount"] != 2.0 {
		t.Fatalf("recovered tax entries = %v", entries)
	}
}

func TestPersistTaxEntriesForOrder_DocumentAmounts(t *testing.T) {
	tests := []struct {
		name  string
		lines []map[string]any
		want  map[string]float64
	}{
		{
			name: "return lines record negative entries per rule",
			lines: []map[string]any{
				{"tax_rule_id": "r1", "tax_amount": -1.25, "tax_rate": 10.0},
				{"tax_rule_id": "r1", "tax_amount": -0.75, "tax_rate": 10.0},
				{"tax_rule_id": "r2", "tax_amount": -0.5, "tax_rate": 5.0},
			},
			want: map[string]float64{"r1": -2, "r2": -0.5},
		},
		{
			name: "zero, unattributed and netted-to-zero lines are skipped",
			lines: []map[string]any{
				{"tax_rule_id": "r1", "tax_amount": 0.0},
				{"tax_rule_id": "", "tax_amount": 3.0},
				{"tax_rule_id": "r2", "tax_amount": 1.0},
				{"tax_rule_id": "r2", "tax_amount": -1.0},
				{"tax_rule_id": "r3", "tax_amount": 2.0},
			},
			want: map[string]float64{"r3": 2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, port := newTaxEntryTestService(t)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			for i := 0; i < 2; i++ {
				if err := svc.PersistTaxEntriesForOrder(ctx, "return", "ret-1", tt.lines); err != nil {
					t.Fatalf("persist #%d: %v", i, err)
				}
			}
			got := taxEntriesFor(t, ctx, port, "return", "ret-1")
			if len(got) != len(tt.want) {
				t.Fatalf("entries = %v, want rules %v", got, tt.want)
			}
			for rule, amount := range tt.want {
				row, ok := got[rule]
				if !ok {
					t.Fatalf("missing entry for %s: %v", rule, got)
				}
				if !almostEqual(row["amount"].(float64), amount) || row["status"] != "applied" || row["company_id"] != "c1" {
					t.Fatalf("%s entry = %v, want applied amount %v in c1", rule, row, amount)
				}
			}
		})
	}
}

func TestVoidTaxEntriesForEntity(t *testing.T) {
	svc, port := newTaxEntryTestService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	sale := []map[string]any{
		{"tax_rule_id": "r1", "tax_amount": 4.0, "tax_rate": 10.0},
		{"tax_rule_id": "r2", "tax_amount": 1.0, "tax_rate": 5.0},
	}
	if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-1", sale); err != nil {
		t.Fatal(err)
	}
	if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-2", sale); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := svc.VoidTaxEntriesForEntity(ctx, "sale", "s-1", " sale voided "); err != nil {
			t.Fatalf("void #%d: %v", i, err)
		}
	}

	for rule, row := range taxEntriesFor(t, ctx, port, "sale", "s-1") {
		if row["status"] != "voided" || row["voided_at"] == nil || row["void_reason"] != "sale voided" {
			t.Fatalf("s-1 %s not voided: %v", rule, row)
		}
	}
	for rule, row := range taxEntriesFor(t, ctx, port, "sale", "s-2") {
		if row["status"] != "applied" {
			t.Fatalf("void leaked onto s-2 %s: %v", rule, row)
		}
	}

	// A voided entry no longer counts as recorded, so the document can be
	// re-recorded (e.g. a sale resumed after its entries were voided).
	if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-1", sale[:1]); err != nil {
		t.Fatal(err)
	}
	rows, _, err := port.List(ctx, string(types.EntityTaxEntry), map[string]any{"entity_id": "s-1", "status": "applied"}, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["tax_rule_id"] != "r1" {
		t.Fatalf("applied entries after re-record = %v", rows)
	}

	if err := svc.VoidTaxEntriesForEntity(ctx, "", "s-1", ""); err != nil {
		t.Fatalf("blank entity type must be a no-op: %v", err)
	}
}

func TestPersistTaxEntriesRejectsInvalidAmountBeforeWriting(t *testing.T) {
	for _, amount := range []any{"unknown", nil, math.NaN(), math.Inf(1)} {
		svc, port := newTaxEntryTestService(t)
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
		err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-invalid", []map[string]any{
			{"tax_rule_id": "r1", "tax_amount": 1.0},
			{"tax_rule_id": "r2", "tax_amount": amount},
		})
		if err == nil {
			t.Errorf("accepted invalid tax amount %v", amount)
		}
		if rows := taxEntriesFor(t, ctx, port, "sale", "s-invalid"); len(rows) != 0 {
			t.Fatalf("invalid amount created entries: %v", rows)
		}
	}
}

func TestPersistTaxEntriesRejectsInvalidTotalsBeforeWriting(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []map[string]any
	}{
		{"amount exceeds numeric column", []map[string]any{
			{"tax_rule_id": "r1", "tax_amount": 1.0, "tax_rate": 10.0},
			{"tax_rule_id": "r2", "tax_amount": 10_000_000_000.0, "tax_rate": 10.0},
		}},
		{"rate exceeds rule range", []map[string]any{
			{"tax_rule_id": "r1", "tax_amount": 1.0, "tax_rate": 10.0},
			{"tax_rule_id": "r2", "tax_amount": 1.0, "tax_rate": 101.0},
		}},
		{"same rule has different rates", []map[string]any{
			{"tax_rule_id": "r1", "tax_amount": 1.0, "tax_rate": 10.0},
			{"tax_rule_id": "r1", "tax_amount": 1.0, "tax_rate": 11.0},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, port := newTaxEntryTestService(t)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-invalid", tc.lines); err == nil {
				t.Fatal("invalid tax totals were accepted")
			}
			if rows := taxEntriesFor(t, ctx, port, "sale", "s-invalid"); len(rows) != 0 {
				t.Fatalf("invalid totals created entries: %v", rows)
			}
		})
	}
}

func TestPersistTaxEntryAcceptsNumericBoundary(t *testing.T) {
	svc, port := newTaxEntryTestService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	const amount = 9_999_999_999.9999
	if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-max", []map[string]any{
		{"tax_rule_id": "r1", "tax_amount": amount, "tax_rate": 100.0},
	}); err != nil {
		t.Fatal(err)
	}
	rows := taxEntriesFor(t, ctx, port, "sale", "s-max")
	if len(rows) != 1 {
		t.Fatalf("boundary tax entry = %v", rows)
	}
	minor, ok := money.ToMinorChecked(rows["r1"]["amount"].(float64), money.MaxDecimals)
	if !ok || minor != 99_999_999_999_999 {
		t.Fatalf("boundary tax entry = %v", rows)
	}
}

func TestTaxEntriesProcessMoreThanOnePage(t *testing.T) {
	svc, port := newTaxEntryTestService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	lines := make([]map[string]any, 0, 502)
	for i := 0; i < 501; i++ {
		ruleID := fmt.Sprintf("rule-%03d", i)
		lines = append(lines, map[string]any{"tax_rule_id": ruleID, "tax_amount": 1.0})
		if _, err := port.Create(ctx, string(types.EntityTaxEntry), map[string]any{
			"id": fmt.Sprintf("entry-%03d", i), "tenant_id": "t1", "company_id": "c1",
			"entity_type": "sale", "entity_id": "s-many", "tax_rule_id": ruleID,
			"amount": 1.0, "status": "applied",
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-many", lines[:500]); !apperr.IsConflict(err) {
		t.Fatalf("last-page rule omitted: got %v, want conflict", err)
	}
	if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-many", lines); err != nil {
		t.Fatal(err)
	}
	rows, _, err := port.List(ctx, string(types.EntityTaxEntry), map[string]any{
		"entity_type": "sale", "entity_id": "s-many", "tax_rule_id": "rule-500",
	}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("last rule has %d entries, err=%v", len(rows), err)
	}
	lines = append(lines, map[string]any{"tax_rule_id": "rule-501", "tax_amount": 2.0, "tax_rate": 10.0})
	if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-many", lines); err != nil {
		t.Fatal(err)
	}
	rows, _, err = port.List(ctx, string(types.EntityTaxEntry), map[string]any{
		"entity_type": "sale", "entity_id": "s-many", "tax_rule_id": "rule-501",
	}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("new rule has %d entries, err=%v", len(rows), err)
	}
	if err := svc.VoidTaxEntriesForEntity(ctx, "sale", "s-many", "voided"); err != nil {
		t.Fatal(err)
	}
	rows, _, err = port.List(ctx, string(types.EntityTaxEntry), map[string]any{
		"entity_type": "sale", "entity_id": "s-many", "status": "applied",
	}, 10, 0)
	if err != nil || len(rows) != 0 {
		t.Fatalf("applied entries remain after void: %d, err=%v", len(rows), err)
	}
}
