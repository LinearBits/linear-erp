package service

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// ownScopeAuth restricts rows to the caller's own and hides cost_price.
type ownScopeAuth struct{ permissiveDashAuth }

func (ownScopeAuth) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	filters["created_by"] = "u-own"
	return filters
}

func (ownScopeAuth) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range item {
		if k != "cost_price" {
			out[k] = v
		}
	}
	return out
}

func TestQueryWidgetData_AppliesDataScopeAndFieldRules(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product",
		map[string]any{"id": "p-own", "tenant_id": "tenant-test", "company_id": "company-test", "created_by": "u-own", "cost_price": 3.0},
		map[string]any{"id": "p-other", "tenant_id": "tenant-test", "company_id": "company-test", "created_by": "u-other", "cost_price": 9.0},
	)
	svc := newConfigTestService(t, nil, repo, nil)
	svc.auth = ownScopeAuth{}

	out, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		WidgetTypeKey: "entity-list",
		Config:        map[string]any{"entity": "Product"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := out.Data.([]map[string]any)
	if len(rows) != 1 || rows[0]["id"] != "p-own" {
		t.Fatalf("rows = %+v, want only the caller's own product", rows)
	}
	if _, leaked := rows[0]["cost_price"]; leaked {
		t.Fatalf("read-restricted field returned: %+v", rows[0])
	}

	if _, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		WidgetTypeKey: "kpi-metric",
		Config:        map[string]any{"entity": "Product", "field": "cost_price", "agg": "sum"},
	}); err == nil {
		t.Fatal("expected summing a read-restricted field to be forbidden")
	}
}

func TestRevenueSeriesScope(t *testing.T) {
	svc := newConfigTestService(t, nil, testutil.NewMockEntityRepository(), nil)
	ctx := adminCtx(t)
	cases := []struct {
		name      string
		own       bool
		config    map[string]any
		want      bool
		wantScope repository.RowScope
	}{
		{"default revenue chart", false, map[string]any{"entity": "Sale"}, true, nil},
		{"explicit sum of total", false, map[string]any{"entity": "Sale", "agg": "sum", "valueField": "total", "dateField": "created_at"}, true, nil},
		{"count of sales", false, map[string]any{"entity": "Sale", "agg": "count"}, true, nil},
		{"other field", false, map[string]any{"entity": "Sale", "valueField": "discount_total"}, false, nil},
		{"filtered", false, map[string]any{"entity": "Sale", "filters": map[string]any{"cashier_id": "c1"}}, false, nil},
		{"own-records scope", true, map[string]any{"entity": "Sale"}, true, repository.RowScope{"created_by": "u-own"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc.auth = permissiveDashAuth{}
			if tc.own {
				svc.auth = ownScopeAuth{}
			}
			window, _, ok := svc.saleRevenueWindow(ctx, "tenant-test", "company-test", tc.config["entity"].(string), "chart-timeseries", tc.config)
			if ok != tc.want || !reflect.DeepEqual(window.Scope, tc.wantScope) {
				t.Fatalf("scope = %v, %v; want %v, %v", window.Scope, ok, tc.wantScope, tc.want)
			}
		})
	}
}

// The financial summary reads the statements: a dashboard viewer without
// journal entry rights gets no figures from it.
func TestQueryWidgetData_FinancialSummaryNeedsJournalRights(t *testing.T) {
	svc := newConfigTestService(t, nil, nil, nil)
	svc.auth = denyDashAuth{denyEntity: "journalentry"}
	out, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test", WidgetTypeKey: "financial-summary",
	})
	if err == nil || out.Data != nil {
		t.Fatalf("statement served without journal entry rights: data=%v err=%v", out.Data, err)
	}
}

// A field the role may not read cannot be probed through a widget either: a
// filter, a sort or a date bucket on it is refused like a sum of it, on a
// list and on an aggregate. A readable field still filters and sorts.
func TestQueryWidget_RefusesFiltersAndSortOnUnreadableFields(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product",
		map[string]any{"id": "p1", "tenant_id": "tenant-test", "company_id": "company-test", "created_by": "u-own", "name": "Tea", "cost_price": 3.0},
		map[string]any{"id": "p2", "tenant_id": "tenant-test", "company_id": "company-test", "created_by": "u-own", "name": "Rice", "cost_price": 60.0},
	)
	svc := newConfigTestService(t, nil, repo, nil)
	svc.auth = ownScopeAuth{}
	ctx := adminCtx(t)
	for name, config := range map[string]map[string]any{
		"filter":     {"filters": map[string]any{"cost_price": map[string]any{"$gt": 50}}},
		"sort":       {"sort": "-cost_price"},
		"date field": {"dateField": "cost_price", "period": "30d"},
	} {
		if _, err := svc.queryEntityList(ctx, "tenant-test", "company-test", "Product", config, false); err == nil || !apperr.IsForbidden(err) {
			t.Errorf("list with a %s on a hidden field: %v, want forbidden", name, err)
		}
		if _, err := svc.queryEntityAggregate(ctx, "tenant-test", "company-test", "Product", config); err == nil || !apperr.IsForbidden(err) {
			t.Errorf("count with a %s on a hidden field: %v, want forbidden", name, err)
		}
	}
	out, err := svc.queryEntityList(ctx, "tenant-test", "company-test", "Product", map[string]any{
		"filters": map[string]any{"name": "Tea"}, "sort": "name",
	}, false)
	if err != nil {
		t.Fatalf("a filter and sort on a readable field: %v", err)
	}
	if rows, _ := out.Data.([]map[string]any); len(rows) != 1 || rows[0]["id"] != "p1" {
		t.Fatalf("rows = %v, want the one product named Tea", out.Data)
	}
}

// Both spellings of a cancelled or voided document are in use, and neither
// adds up.
func TestAddedUpWidgetsLeaveOutEverySpellingOfVoidedAndCancelled(t *testing.T) {
	cols := widgetColumns{types: map[string]repository.EntityColumn{
		"status": {Type: "text", Category: "S"}, "total": {Type: "numeric", Category: "N"},
	}}
	filters := map[string]any{}
	countOnlyStandingDocuments("Invoice", filters, cols)
	condition, _ := filters["status"].(map[string]any)
	left, _ := condition["$ine"].([]string)
	for _, status := range []string{"voided", "void", "cancelled", "canceled"} {
		if !slices.Contains(left, status) {
			t.Errorf("documents with status %q are added up: %v", status, filters)
		}
	}
}
