package contractmetadata_test

import (
	"reflect"
	"testing"

	assettypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	b2btypes "github.com/LinearBits/linear-erp/internal/modules/b2b/types"
	benefittypes "github.com/LinearBits/linear-erp/internal/modules/benefits/types"
	bookingtypes "github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	budgetingtypes "github.com/LinearBits/linear-erp/internal/modules/budgeting/types"
	commissiontypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	eventtypes "github.com/LinearBits/linear-erp/internal/modules/events/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type expectedEntityContract struct {
	required      []string
	statuses      []string
	defaultStatus string
}

func TestEntityManifestsMatchCreateValidationContracts(t *testing.T) {
	tests := []struct {
		module string
		spec   entityplugin.Spec
		want   map[string]expectedEntityContract
	}{
		{"assets", assettypes.PluginSpec(), map[string]expectedEntityContract{
			assettypes.EntityAssetCategory:        {[]string{"name"}, []string{"active", "inactive", "archived"}, "active"},
			assettypes.EntityDepreciationSchedule: {[]string{"name", "asset_id", "useful_life_months"}, []string{"draft", "active", "posted"}, "draft"},
			assettypes.EntityDepreciationEntry:    {nil, []string{"posted"}, "posted"},
		}},
		{"b2b", b2btypes.PluginSpec(), map[string]expectedEntityContract{
			b2btypes.EntityB2bContract: {[]string{"contract_number", "customer_id"}, []string{"draft", "active", "terminated"}, "draft"},
			b2btypes.EntityB2bTier:     {[]string{"tier_code"}, []string{"active", "inactive"}, "active"},
		}},
		{"benefits", benefittypes.PluginSpec(), map[string]expectedEntityContract{
			benefittypes.EntityBenefitPlan:       {[]string{"plan_code", "name"}, []string{"draft", "active", "retired"}, "draft"},
			benefittypes.EntityBenefitEnrollment: {[]string{"employee_id", "benefit_plan_id", "enrollment_date"}, []string{"active", "terminated"}, "active"},
		}},
		{"bookings", bookingtypes.PluginSpec(), map[string]expectedEntityContract{
			bookingtypes.EntityBookingService: {[]string{"name"}, []string{"active", "inactive"}, "active"},
			bookingtypes.EntityAppointment:    {[]string{"appointment_start"}, []string{"draft", "scheduled", "confirmed", "completed", "cancelled", "no_show"}, "scheduled"},
		}},
		{"budgeting", budgetingtypes.PluginSpec(), map[string]expectedEntityContract{
			budgetingtypes.EntityBudgetLine: {[]string{"name", "budget_id", "account_id", "amount", "period_start", "period_end"}, []string{"draft", "approved", "locked"}, "draft"},
		}},
		{"commissions", commissiontypes.PluginSpec(), map[string]expectedEntityContract{
			commissiontypes.EntityCommissionRule:  {[]string{"name"}, []string{"draft", "active", "inactive"}, "draft"},
			commissiontypes.EntityCommissionEntry: {[]string{"employee_id", "commission_amount"}, []string{"pending", "approved", "paid", "voided"}, "pending"},
		}},
		{"events", eventtypes.PluginSpec(), map[string]expectedEntityContract{
			eventtypes.EntityEvent:        {[]string{"name", "starts_at"}, eventStatusValues(), "draft"},
			eventtypes.EntityEventSession: {[]string{"event_id", "starts_at"}, eventStatusValues(), "scheduled"},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.module, func(t *testing.T) {
			manifest := entityplugin.BuildManifest(tt.spec)
			for entityName, want := range tt.want {
				got, ok := findManifestEntity(manifest.Entities, entityName)
				if !ok {
					t.Fatalf("entity %s is not declared", entityName)
				}
				if !reflect.DeepEqual(got.RequiredFields, want.required) {
					t.Errorf("%s required fields = %v, want %v", entityName, got.RequiredFields, want.required)
				}
				if !reflect.DeepEqual(got.AllowedStatuses, want.statuses) {
					t.Errorf("%s statuses = %v, want %v", entityName, got.AllowedStatuses, want.statuses)
				}
				if got.DefaultStatus != want.defaultStatus {
					t.Errorf("%s default status = %q, want %q", entityName, got.DefaultStatus, want.defaultStatus)
				}
			}
		})
	}
}

func findManifestEntity(entities []pluginkit.Entity, name string) (pluginkit.Entity, bool) {
	for _, entity := range entities {
		if entity.Name == name {
			return entity, true
		}
	}
	return pluginkit.Entity{}, false
}

func eventStatusValues() []string {
	return []string{"draft", "scheduled", "published", "active", "completed", "cancelled"}
}
