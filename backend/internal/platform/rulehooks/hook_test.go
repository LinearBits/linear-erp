package rulehooks

import (
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

// The record types of these tests. SalesOrder is declared in lower case, as
// many modules do.
func init() {
	for _, def := range []entityregistry.EntityDefinition{
		{Name: "salesorder", TableName: "sales_orders", AllowedStatuses: []string{"draft", "confirmed", "voided"}},
		{Name: "Customer", TableName: "customers"},
		{Name: "PriceList", TableName: "price_lists"},
		{Name: "BankFile", TableName: "bank_files", ReadOnly: true},
		{Name: "SaleItem", TableName: "sale_items", ReadOnly: true},
		{Name: "ServerJob", TableName: "server_jobs", Internal: true},
		{Name: "auditlog", TableName: "audit_logs"},
	} {
		entityregistry.Register(def)
	}
	entitypolicy.Register("salesorder", entitypolicy.Behavior{
		TenantScoped: true, CompanyScoped: true, Voidable: true, RestrictedFields: []string{"total"},
	})
	entitypolicy.Register("Customer", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})
	entitypolicy.Register("PriceList", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
	entitypolicy.Register("BankFile", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
}

func TestAKeyNamesOnePlace(t *testing.T) {
	for _, hook := range []Hook{Record("SalesOrder", Create), Record("sales_order", Void), Action("approveSalesOrder")} {
		got, ok := Parse(hook.Key())
		if !ok || got != hook {
			t.Errorf("Parse(%q) = %+v, %v, want %+v", hook.Key(), got, ok, hook)
		}
	}
	if a, b := Record("SalesOrder", Create).Key(), Record("sales_order", Create).Key(); a != b || a != "record.salesorder.create" {
		t.Errorf("two spellings of one record type give the keys %q and %q", a, b)
	}
	for _, key := range []string{
		"", "sales.discount", "record.salesorder", "record.salesorder.", "record.salesorder.approve", "record.Sales Order.create",
		"record.salesorder.create.again", "record..create", "action.", "action.approve sales order", "action.Approve", "workflow.create",
	} {
		if Is(key) {
			t.Errorf("%q counts as the key of a rule", key)
		}
	}
}

// A rule on one of these could keep a company from undoing the rule itself, or
// lock everybody out.
func TestNoRuleStandsBeforeWhatWouldLockACompanyOut(t *testing.T) {
	for _, function := range []string{
		"setWorkflowRuleSwitches", "saveModuleSettings", "resetPasswordWithToken", "acceptInvitation", "updateCustomRolePermissions",
	} {
		if Is(Action(function).Key()) || OpenAction(function) {
			t.Errorf("a rule can stand before %s", function)
		}
	}
	for _, entity := range []string{"AuditLog", "DecisionTable", "Workflow", "UserSession", "Role"} {
		if Is(Record(entity, Update).Key()) || Open(entity) || MomentsOf(entity) != nil {
			t.Errorf("a rule can stand before a change of %s", entity)
		}
	}
	if Open("ServerJob") || Open("NoSuchType") {
		t.Error("a rule can stand before a record of the server, or of a type that is not there")
	}
}

func TestTheMomentsARecordTypeHas(t *testing.T) {
	for entity, want := range map[string][]Moment{
		"SalesOrder": {Create, Update, Status, Void, Delete},
		"Customer":   {Create, Update, Status, Archive, Restore, Delete},
		"PriceList":  {Create, Update, Status, Delete},
		// Its module alone writes it: nobody edits or deletes one.
		"BankFile": {Create, Status},
		// Nobody announces a line on its own, so a rule would never be asked.
		"SaleItem":  nil,
		"ServerJob": nil,
	} {
		if got := MomentsOf(entity); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", entity, got, want)
		}
	}
}

func TestAPlaceInWords(t *testing.T) {
	for want, hook := range map[string]Hook{
		"When a sales order is created":                    Record("salesorder", Create),
		"When a sales order is voided":                     Record("SalesOrder", Void),
		"When a customer is brought back from the archive": Record("Customer", Restore),
		"Before a sales order is approved":                 Action("approveSalesOrder"),
		"Before a price list is published":                 Action("publishPriceList"),
		// "Sales orders" is no record type, and neither is "membership" here.
		"Before “Approve sales orders”": Action("approveSalesOrders"),
		"Before “Sell membership”":      Action("sellMembership"),
		// No verb says what becomes of the customer.
		"Before “Merge customer”":                            Action("mergeCustomer"),
		"Before “Cancel”":                                    Action("cancel"),
		"Before “POS checkout”":                              Action("posCheckout"),
		"Before “Change employee PIN and tell the employee”": Action("changeEmployeePIN_and_tell_the_employee"),
	} {
		if got := hook.When(""); got != want {
			t.Errorf("%s reads %q, want %q", hook.Key(), got, want)
		}
	}
	if got := Record("salesorder", Delete).When("WholesaleOrder"); got != "When a wholesale order is deleted" {
		t.Errorf("with a name of its own: %q", got)
	}
}
