package service

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
)

// noSaleNotesAuth is a role whose field rules hide a sale's notes.
type noSaleNotesAuth struct{ permissiveDashAuth }

func (noSaleNotesAuth) StripReadRestrictedFields(_ context.Context, entity string, item map[string]any) map[string]any {
	out := make(map[string]any, len(item))
	for k, v := range item {
		if entity == "Sale" && k == "notes" {
			continue
		}
		out[k] = v
	}
	return out
}

// The latest sales on the home dashboard follow the role's field rules, as
// the sale list does, whether they are read now or come from the cache a
// caller with every field filled.
func TestGetDashboardData_RecentSalesHideRestrictedFields(t *testing.T) {
	repo := newOwnerRowsRepo()
	for _, sale := range repo.rows["Sale"] {
		sale["notes"] = "staff price for the owner's cousin"
	}
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	full, err := newScopeTestService(repo, permissiveDashAuth{}, rdb).GetDashboardData(scopeCtx("admin"), types.DashboardRequest{Period: "30d"})
	if err != nil {
		t.Fatal(err)
	}
	if len(full.RecentSales) == 0 || full.RecentSales[0]["notes"] == nil {
		t.Fatalf("full-access recent sales = %v, want their notes", full.RecentSales)
	}
	if !mr.Exists("dashboard:data:t1:c1:30d") {
		t.Fatal("the company-wide figures were not cached")
	}

	for name, rdb := range map[string]*redis.Client{"from the cache": rdb, "read now": nil} {
		t.Run(name, func(t *testing.T) {
			out, err := newScopeTestService(repo, noSaleNotesAuth{}, rdb).GetDashboardData(scopeCtx("clerk"), types.DashboardRequest{Period: "30d"})
			if err != nil {
				t.Fatal(err)
			}
			if len(out.RecentSales) != len(full.RecentSales) {
				t.Fatalf("recent sales = %d, want %d", len(out.RecentSales), len(full.RecentSales))
			}
			for _, sale := range out.RecentSales {
				if _, shown := sale["notes"]; shown {
					t.Fatalf("recent sale shows a field the role may not read: %v", sale)
				}
			}
		})
	}
	// The cached rows stay whole for the next company-wide caller.
	again, err := newScopeTestService(repo, permissiveDashAuth{}, rdb).GetDashboardData(scopeCtx("admin"), types.DashboardRequest{Period: "30d"})
	if err != nil || again.RecentSales[0]["notes"] == nil {
		t.Fatalf("full-access caller after a restricted one: %v, %v", again.RecentSales, err)
	}
}
