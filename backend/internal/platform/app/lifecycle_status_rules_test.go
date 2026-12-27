package app

import (
	"sort"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/profile"
)

// lifecycleEntitiesWithoutStatusRule are entities whose lifecycle functions
// do not move a client-editable status: the entity guards status itself or
// is read-only on the generic API.
var lifecycleEntitiesWithoutStatusRule = map[string]string{
	"BankSignOff":       "read-only on the generic API: completeBankSignOff and reopenBankSignOff write it",
	"Employee":          "employment_status is an edit HR checks itself: closeEmployeeAccess and removePosStaff take the account away",
	"EmployeeLoanEntry": "read-only on the generic API: payroll writes it",
	"FundTransfer":      "read-only on the generic API: transferFunds and voidFundTransfer write it",
	"LandedCost":        "read-only on the generic API: allocateLandedCosts and reverseLandedCost write it",
	"OpeningBalance":    "read-only on the generic API: the functions for opening balances write it",
	"POSKitchenTicket":  "read-only on the generic API: the functions for the kitchen screen write it",
	"TaxPayment":        "read-only on the generic API: payTaxReturn and reverseTaxPayment write it",
	"TaxReport":         "read-only on the generic API: the functions for tax returns write it",
	"TicketComment":     "has no status: resendTicketReply only sends the reply's email again",
	"User":              "read-only on the generic API: the functions for people write it",
	"UserRole":          "read-only on the generic API: the functions for people write it",
	"Webhook":           "read-only on the generic API: the functions for webhooks write it",
	"WebhookLog":        "read-only on the generic API: webhook delivery writes it",
}

// Every entity a lifecycle function transitions must declare which statuses
// the generic API may set, or generic updates would bypass the function.
func TestLifecycleFunctionEntitiesHaveStatusRules(t *testing.T) {
	registry := bootFunctionRegistryForTest(t)
	var missing []string
	for fn, entity := range registry.LifecycleEntities() {
		if _, exempt := lifecycleEntitiesWithoutStatusRule[entity]; exempt {
			continue
		}
		if !entitypolicy.HasLifecycleStatusRule(entity) {
			missing = append(missing, entity+" ("+fn+")")
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("lifecycle entities without an entitypolicy status rule: %v", missing)
	}
	used := map[string]bool{}
	for _, entity := range registry.LifecycleEntities() {
		used[entity] = true
	}
	var stale []string
	for entity := range lifecycleEntitiesWithoutStatusRule {
		if !used[entity] {
			stale = append(stale, entity)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Fatalf("exemptions for entities no lifecycle function transitions: %v", stale)
	}
}

// statusEntitiesWithoutRule are generic-writable entities that declare
// statuses but whose status entitypolicy does not gate: a plain field, or one
// the owning module's own crud hooks validate and act on. A new entity with
// statuses must be added here or get a rule in entitypolicy, so the choice is
// made on purpose rather than by omission.
var statusEntitiesWithoutRule = map[string]string{
	// The inventory create hook drops a client status and sets posted or
	// pending_approval itself; the approval decision posts or cancels it, and
	// a posted adjustment is never edited.
	"stockadjustment": "status set by the inventory create hook and the approval decision",
}

func TestStatusEntitiesAreClassified(t *testing.T) {
	bootFunctionRegistryForTest(t)
	var missing []string
	for _, def := range entityregistry.GetAPIEntities() {
		if def.ReadOnly || len(def.AllowedStatuses) == 0 && len(def.Transitions) == 0 {
			continue
		}
		if entitypolicy.HasLifecycleStatusRule(def.Name) {
			continue
		}
		if _, ok := statusEntitiesWithoutRule[def.Name]; !ok {
			missing = append(missing, def.CanonicalName)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("entities with statuses but no entitypolicy status rule or exemption: %v", missing)
	}
	var stale []string
	for name := range statusEntitiesWithoutRule {
		if name == "stockadjustment" && !profile.HasSuite(suites.SuiteSupply) {
			continue
		}
		def, ok := entityregistry.Get(name)
		if !ok || def.ReadOnly || len(def.AllowedStatuses) == 0 && len(def.Transitions) == 0 || entitypolicy.HasLifecycleStatusRule(def.Name) {
			stale = append(stale, name)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Fatalf("exemptions that no longer match a generic-writable entity with statuses: %v", stale)
	}
}
