package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
)

func TestLoadPlatformWidgetTypesFromManifest(t *testing.T) {
	t.Parallel()
	typesList := loadPlatformWidgetTypes()
	if len(typesList) < 8 {
		t.Fatalf("expected at least 8 widget types, got %d", len(typesList))
	}
	if typesList[0].Type == "" {
		t.Fatal("widget type key must not be empty")
	}
	found := false
	for _, wt := range typesList {
		if wt.Type == "kpi-metric" {
			found = true
			if wt.Title == "" || wt.DefaultSize == "" {
				t.Fatal("kpi-metric manifest entry incomplete")
			}
		}
	}
	if !found {
		t.Fatal("kpi-metric not in manifest")
	}
}

func TestAssignDashboardToRoleRequiresFields(t *testing.T) {
	t.Parallel()
	svc := &DefaultConfigService{}
	_, err := svc.AssignDashboardToRole(context.Background(), types.AssignDashboardToRoleRequest{
		TenantID: "t1",
	})
	if err == nil {
		t.Fatal("expected error for missing dashboard_key and role_id")
	}
}

func TestListWidgetTypesReturnsManifest(t *testing.T) {
	t.Parallel()
	svc := &DefaultConfigService{}
	resp, err := svc.ListWidgetTypes(context.Background(), types.ListWidgetTypesRequest{TenantID: "t1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Types) == 0 {
		t.Fatal("expected widget types")
	}
}

func TestListWidgetInstancesRequiresTenant(t *testing.T) {
	t.Parallel()
	svc := &DefaultConfigService{}
	_, err := svc.ListWidgetInstances(context.Background(), types.ListWidgetInstancesRequest{})
	if err == nil {
		t.Fatal("expected error for missing tenant scope")
	}
}

func TestListWidgetTypesFiltersByModuleCode(t *testing.T) {
	t.Parallel()
	svc := &DefaultConfigService{}
	all, err := svc.ListWidgetTypes(context.Background(), types.ListWidgetTypesRequest{TenantID: "t1"})
	if err != nil {
		t.Fatal(err)
	}
	filtered, err := svc.ListWidgetTypes(context.Background(), types.ListWidgetTypesRequest{
		TenantID:   "t1",
		ModuleCode: "sales",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Types) == 0 {
		t.Fatal("expected filtered widget types")
	}
	if len(filtered.Types) > len(all.Types) {
		t.Fatalf("filtered set should not exceed full catalog")
	}
	for _, wt := range filtered.Types {
		if wt.ModuleCode != "" && wt.ModuleCode != "sales" {
			t.Fatalf("unexpected module_code %q on type %s", wt.ModuleCode, wt.Type)
		}
	}
	foundSnapshot := false
	for _, wt := range filtered.Types {
		if wt.Type == "report-snapshot" {
			foundSnapshot = true
			if wt.ModuleCode != "sales" {
				t.Fatalf("report-snapshot module_code = %q, want sales", wt.ModuleCode)
			}
		}
	}
	if !foundSnapshot {
		t.Fatal("expected report-snapshot in sales-filtered types")
	}

	financeFiltered, err := svc.ListWidgetTypes(context.Background(), types.ListWidgetTypesRequest{
		TenantID:   "t1",
		ModuleCode: "finance",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, wt := range financeFiltered.Types {
		if wt.Type == "report-snapshot" {
			t.Fatal("report-snapshot should not appear for finance module filter")
		}
	}
}

func TestIntFromAny(t *testing.T) {
	t.Parallel()
	if got := intFromAny(int64(42)); got != 42 {
		t.Fatalf("intFromAny(int64) = %d, want 42", got)
	}
	if got := intFromAny(float64(3.9)); got != 3 {
		t.Fatalf("intFromAny(float64) = %d, want 3", got)
	}
	if got := intFromAny("nope"); got != 0 {
		t.Fatalf("intFromAny(string) = %d, want 0", got)
	}
}
