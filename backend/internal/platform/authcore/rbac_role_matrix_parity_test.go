package authcore

import "testing"

// TestRoleMatrixParity encodes the subset of frontend/shared/permissionConstants.ts grants
// (BASE_ROLE_PERMISSIONS, effective after ROLE_INHERITANCE_CHAIN) that map to a backend Action
// (view, create, edit, delete, export, import, archive, restore, void, approve, configure,
// manage, assign, access, publish). Frontend-only verbs with no backend Action equivalent
// (adjust, transfer, count, layaway, post, send, receive, etc.) are skipped.
//
// This is a regression guard for docs/planning/domain-cleanup-perf-wave.json's "Align role
// grants with entity API checks" fix: the entity API checks each entity's own resource key
// (plus entitypolicy.ParentPermissionResources), so the Go role registry must carry these grants directly.
//
// Keep entries here in sync with permissionConstants.ts. When the frontend matrix grants a new
// resource action to one of these roles, add it here and to the matching role constructor in
// rbac_roles.go / rbac_roles_staff.go.
func TestRoleMatrixParity(t *testing.T) {
	type grant struct {
		resource string
		actions  []Action
	}

	matrix := map[string][]grant{
		"supervisor": {
			{"batch", []Action{ActionView}},
			{"serialnumber", []Action{ActionView}},
			{"productattribute", []Action{ActionView}},
			{"cashtransactionreason", []Action{ActionView}},
			{"register", []Action{ActionView}},
			{"receipt", []Action{ActionView}},
			{"quotation", []Action{ActionView}},
			{"coupon", []Action{ActionView}},
			{"loyaltyprogram", []Action{ActionView}},
			{"giftcard", []Action{ActionView}},
			{"cashiersession", []Action{ActionExport}},
			{"approvalworkflow", []Action{ActionApprove}},
			{"warehouse", []Action{ActionView}},
			{"pricelist", []Action{ActionView}},
			// The pages behind tips_reports:view and pos:configure list these.
			{"tipentries", []Action{ActionView}},
			{"receipttemplate", []Action{ActionView}},
			// park_order / delete_parked_order: hold and recall at the till.
			{"parkedorder", []Action{ActionView, ActionCreate, ActionEdit, ActionDelete}},
		},
		"manager": {
			{"operation", []Action{ActionView}},
			{"serialnumber", []Action{ActionView}},
			{"parkedorder", []Action{ActionView, ActionCreate, ActionEdit, ActionDelete}},
			// Suppliers and quotations, as the Purchasing and Sales pages offer them.
			{"vendor", []Action{ActionView, ActionCreate, ActionEdit}},
			{"quotation", []Action{ActionView, ActionCreate, ActionEdit}},
			// Managers decide the approval requests the inbox routes to them.
			{"approvalworkflow", []Action{ActionApprove}},
		},
		"cashier": {
			{"invoice", []Action{ActionView}},
			{"receipt", []Action{ActionView}},
			{"endofdayreport", []Action{ActionView}},
			{"loyaltyprogram", []Action{ActionView}},
			{"giftcard", []Action{ActionView}},
			{"stocklevel", []Action{ActionView}},
			{"register", []Action{ActionView}},
			{"parkedorder", []Action{ActionView, ActionCreate, ActionEdit, ActionDelete}},
			{"cashtransactionreason", []Action{ActionView}},
			{"productattribute", []Action{ActionView}},
			{"promotion", []Action{ActionView}},
			{"coupon", []Action{ActionView}},
			{"batch", []Action{ActionView}},
			{"serialnumber", []Action{ActionView}},
			{"sale", []Action{ActionEdit}},
		},
		"pos_cashier": {
			{"invoice", []Action{ActionView}},
			{"stocklevel", []Action{ActionView}},
			{"sale", []Action{ActionEdit}},
		},
		"pos_user": {
			{"invoice", []Action{ActionView}},
			{"stocklevel", []Action{ActionView}},
			{"sale", []Action{ActionEdit}},
		},
		"sales_rep": {
			{"product", []Action{ActionExport}},
			{"productattribute", []Action{ActionView}},
			{"batch", []Action{ActionView}},
			{"serialnumber", []Action{ActionView}},
			{"stocklevel", []Action{ActionView}},
			{"sale", []Action{ActionEdit}},
			{"salesorder", []Action{ActionEdit}},
			{"invoice", []Action{ActionEdit}},
			{"return", []Action{ActionEdit}},
			{"receipt", []Action{ActionView}},
			{"quotation", []Action{ActionView, ActionCreate, ActionEdit}},
			{"promotion", []Action{ActionView}},
			{"coupon", []Action{ActionView}},
			{"customer", []Action{ActionExport}},
			{"customergroup", []Action{ActionView, ActionCreate, ActionEdit}},
			{"loyaltyprogram", []Action{ActionView}},
			{"giftcard", []Action{ActionView}},
			{"cashtransactionreason", []Action{ActionView}},
			{"parkedorder", []Action{ActionView, ActionCreate, ActionEdit, ActionDelete}},
			{"pos", []Action{ActionEdit}},
			{"pricelist", []Action{ActionView, ActionEdit}},
			{"account", []Action{ActionView}},
			{"report", []Action{ActionExport}},
		},
		"inventory_staff": {
			{"stocklevel", []Action{ActionCreate}},
			{"warehouse", []Action{ActionView}},
			{"stocktransfer", []Action{ActionView, ActionCreate, ActionEdit}},
			{"serialnumber", []Action{ActionView, ActionCreate, ActionEdit}},
			{"register", []Action{ActionView}},
			{"pos", []Action{ActionView, ActionAccess}},
		},
		"inventory_clerk": {
			{"product", []Action{ActionEdit, ActionExport}},
			{"productvariant", []Action{ActionEdit}},
			{"stocklevel", []Action{ActionCreate, ActionEdit}},
			{"warehouse", []Action{ActionView}},
			{"stockmovement", []Action{ActionEdit}},
			{"stocktransfer", []Action{ActionView, ActionCreate, ActionEdit}},
			{"stockcount", []Action{ActionView, ActionCreate, ActionEdit}},
			{"batch", []Action{ActionView, ActionCreate, ActionEdit}},
			{"serialnumber", []Action{ActionView, ActionCreate, ActionEdit}},
			{"purchaseorder", []Action{ActionView, ActionCreate}},
			{"goodsreceipt", []Action{ActionEdit}},
			{"account", []Action{ActionView}},
		},
		"inventory_manager": {
			{"product", []Action{ActionImport}},
			{"category", []Action{ActionView, ActionCreate, ActionEdit, ActionDelete, ActionArchive, ActionRestore}},
			{"brand", []Action{ActionView, ActionCreate, ActionEdit, ActionDelete, ActionArchive, ActionRestore}},
			{"productattribute", []Action{ActionView, ActionCreate, ActionEdit, ActionDelete}},
			{"productvariant", []Action{ActionDelete}},
			{"unitofmeasure", []Action{ActionView, ActionCreate, ActionEdit, ActionDelete}},
			{"stocklevel", []Action{ActionDelete}},
			{"warehouse", []Action{ActionDelete, ActionManage}},
			{"stockmovement", []Action{ActionDelete}},
			{"stocktransfer", []Action{ActionDelete, ActionApprove}},
			{"stockcount", []Action{ActionDelete, ActionApprove}},
			{"batch", []Action{ActionDelete}},
			{"serialnumber", []Action{ActionView, ActionCreate, ActionEdit, ActionDelete}},
			{"vendor", []Action{ActionDelete}},
			{"purchaseorder", []Action{ActionDelete, ActionApprove}},
			{"goodsreceipt", []Action{ActionDelete}},
			{"account", []Action{ActionView}},
			{"register", []Action{ActionView}},
			{"pos", []Action{ActionView, ActionAccess}},
		},
		"accountant": {
			{"account", []Action{ActionExport}},
			{"accountsreceivable", []Action{ActionView, ActionEdit}},
			{"product", []Action{ActionView}},
			{"customer", []Action{ActionView}},
			{"accountspayable", []Action{ActionCreate}},
			{"auditlog", []Action{ActionExport}},
		},
		"customer": {
			{"notification", []Action{ActionView}},
		},
		"kb_admin": {
			{"dashboard", []Action{ActionView}},
			{"approvalworkflow", []Action{ActionView, ActionCreate}},
			{"notification", []Action{ActionView, ActionCreate, ActionEdit}},
		},
		"kb_editor": {
			{"dashboard", []Action{ActionView}},
			{"approvalworkflow", []Action{ActionView, ActionCreate}},
			{"notification", []Action{ActionView, ActionCreate, ActionEdit}},
		},
		"kb_author": {
			{"dashboard", []Action{ActionView}},
			{"approvalworkflow", []Action{ActionView, ActionCreate}},
			{"notification", []Action{ActionView, ActionCreate, ActionEdit}},
		},
		"kb_reviewer": {
			{"dashboard", []Action{ActionView}},
			{"approvalworkflow", []Action{ActionView}},
			{"notification", []Action{ActionView, ActionCreate, ActionEdit}},
		},
	}

	for role, grants := range matrix {
		for _, g := range grants {
			for _, act := range g.actions {
				if !HasPermission(role, g.resource, act) {
					t.Errorf("%s should have %s %s (frontend role matrix parity)", role, g.resource, act)
				}
			}
		}
	}
}

// TestNotificationWidenedForSessionAndKBRoles pins the "frontend-notifications" fix: every role
// that merges sessionInfraView(), plus the four KB roles, can create and edit notifications
// (background createNotification + mark-as-read). The customer portal role stays view-only.
func TestNotificationWidenedForSessionAndKBRoles(t *testing.T) {
	widened := []string{
		"manager", "supervisor", "cashier", "pos_cashier", "pos_user", "sales_rep",
		"inventory_staff", "inventory_clerk", "inventory_manager", "accountant",
		"viewer", "read_only", "kb_admin", "kb_editor", "kb_author", "kb_reviewer",
	}
	for _, role := range widened {
		if !HasPermission(role, "notification", ActionCreate) {
			t.Errorf("%s should have notification create", role)
		}
		if !HasPermission(role, "notification", ActionEdit) {
			t.Errorf("%s should have notification edit", role)
		}
	}

	if !HasPermission("customer", "notification", ActionView) {
		t.Error("customer should have notification view")
	}
	if HasPermission("customer", "notification", ActionCreate) {
		t.Error("customer must not have notification create")
	}
}

// The till sells, takes payments and pays petty cash (a cash movement); it
// issues no invoices, quotations or expense claims, so a cashier's API must not
// either. A manager keeps the suppliers it raises purchase orders with.
func TestCashierHasNoBackOfficeDocuments(t *testing.T) {
	for _, role := range []string{"cashier", "pos_cashier", "pos_user"} {
		for _, denied := range []struct {
			resource string
			action   Action
		}{
			{"invoice", ActionCreate}, {"quotation", ActionCreate}, {"quotation", ActionView},
			{"expense", ActionCreate}, {"expense", ActionView},
		} {
			if HasPermission(role, denied.resource, denied.action) {
				t.Errorf("%s must not have %s %s", role, denied.resource, denied.action)
			}
		}
		if !HasPermission(role, "invoice", ActionView) || !HasPermission(role, "cashmovement", ActionCreate) {
			t.Errorf("%s lost invoice view or cash movement create the till uses", role)
		}
	}
	for _, act := range []Action{ActionView, ActionCreate, ActionEdit} {
		if !HasPermission("manager", "vendor", act) {
			t.Errorf("manager should have vendor %s", act)
		}
	}
}

func TestManagerOperationsAndSerialTraceAreReadOnly(t *testing.T) {
	for _, resource := range []string{"operation", "serialnumber"} {
		for _, action := range []Action{ActionCreate, ActionEdit, ActionDelete, ActionExport} {
			if HasPermission("manager", resource, action) {
				t.Errorf("manager should not have %s:%s", resource, action)
			}
		}
	}
}
