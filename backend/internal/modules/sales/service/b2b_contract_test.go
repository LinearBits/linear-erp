package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An order below the minimum order of the customer's B2B tier is refused
// when it is confirmed; one at the minimum, or a tier in another currency or
// no longer active, lets it through.
func TestSalesOrderConfirmGate_RefusesAnOrderBelowTheB2BTierMinimum(t *testing.T) {
	for _, tc := range []struct {
		name    string
		tier    map[string]any
		price   float64
		refused bool
	}{
		{"below the minimum", map[string]any{"min_order_amount": 150.0}, 100, true},
		{"at the minimum", map[string]any{"min_order_amount": 100.0}, 100, false},
		{"no minimum", map[string]any{}, 100, false},
		{"tier in another currency", map[string]any{"min_order_amount": 150.0, "currency": "USD"}, 100, false},
		{"inactive tier", map[string]any{"min_order_amount": 150.0, "status": "inactive"}, 100, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, ctx := salesOrderApprovalFixture(t)
			tier := map[string]any{"id": "tier-1", "tenant_id": "t1", "company_id": "c1", "name": "Gold", "status": "active"}
			for k, v := range tc.tier {
				tier[k] = v
			}
			repo.Seed("B2bTier", tier)
			repo.Seed("B2bContract", map[string]any{"id": "k1", "tenant_id": "t1", "company_id": "c1",
				"customer_id": "cust-1", "status": "active", "tier_id": "tier-1"})
			patch := map[string]any{"status": salesOrderConfirmed}
			err := svc.salesOrderConfirmGate(ctx, approvalOrder(tc.price), patch)
			if tc.refused {
				if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "minimum order of 150.00") {
					t.Fatalf("err %v, want the order refused for the tier minimum", err)
				}
				return
			}
			if err != nil || patch["status"] != salesOrderConfirmed {
				t.Fatalf("patch %+v err %v, want confirmed", patch, err)
			}
		})
	}
}

// Of a customer's overlapping active contracts, the one that started last is
// current whatever order they are listed in; one not started yet is not.
func TestCurrentB2BContract_IsTheLatestStarted(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	contract := func(id, start string) map[string]any {
		return map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
			"status": "active", "start_date": start, "tier_id": "tier-" + id}
	}
	for _, order := range [][]string{{"old", "new", "future"}, {"future", "new", "old"}} {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
		starts := map[string]string{"old": "2026-01-01", "new": "2026-11-01", "future": "2027-01-01"}
		for _, id := range order {
			repo.Seed("B2bContract", contract(id, starts[id]))
		}
		got, err := currentB2BContract(context.Background(), crud.NewCRUDPort(repo), "t1", "c1", "cust-1", now)
		if err != nil {
			t.Fatal(err)
		}
		ok := got != nil
		if !ok || got["id"] != "new" {
			t.Fatalf("listed %v: current = %v, want new", order, got["id"])
		}
	}
}
