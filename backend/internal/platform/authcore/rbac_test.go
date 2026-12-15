package authcore

import "testing"

func TestPlatformAdminHasAllPermissions(t *testing.T) {
	actions := []Action{ActionView, ActionCreate, ActionEdit, ActionDelete, ActionExport, ActionAdmin}
	resources := []string{"product", "sale", "customer", "employee", "unknown_resource"}

	for _, res := range resources {
		for _, act := range actions {
			if !HasPermission("platform_admin", res, act) {
				t.Errorf("platform_admin should have %s permission on %s", act, res)
			}
		}
	}
}

func TestAdminCanCRUD(t *testing.T) {
	if !HasPermission("admin", "product", ActionCreate) {
		t.Error("admin should be able to create products")
	}
	if !HasPermission("admin", "sale", ActionDelete) {
		t.Error("admin should be able to delete sales")
	}
}

func TestCashierCanCreateSales(t *testing.T) {
	if !HasPermission("cashier", "sale", ActionCreate) {
		t.Error("cashier should be able to create sales")
	}
	if !HasPermission("cashier", "sale", ActionView) {
		t.Error("cashier should be able to view sales")
	}
}

func TestCashierCannotDeleteProducts(t *testing.T) {
	if HasPermission("cashier", "product", ActionDelete) {
		t.Error("cashier should not be able to delete products")
	}
	if HasPermission("cashier", "product", ActionEdit) {
		t.Error("cashier should not be able to edit products")
	}
}

func TestViewerCanOnlyView(t *testing.T) {
	if !HasPermission("viewer", "product", ActionView) {
		t.Error("viewer should be able to view products")
	}
	if HasPermission("viewer", "product", ActionCreate) {
		t.Error("viewer should not be able to create products")
	}
	if HasPermission("viewer", "product", ActionDelete) {
		t.Error("viewer should not be able to delete products")
	}
}

func TestPosSessionTokenRolesAreKnown(t *testing.T) {
	// PIN login stamps claims.Role with pos_cashier / pos_supervisor / pos_admin.
	// An unregistered marker 403s every till call.
	if !HasPermission("pos_supervisor", "pos", ActionView) {
		t.Error("pos_supervisor must view pos")
	}
	if !HasPermission("pos_supervisor", "cashiersession", ActionCreate) {
		t.Error("pos_supervisor must create cashier sessions")
	}
	if !HasPermission("pos_supervisor", "parkedorder", ActionView) {
		t.Error("pos_supervisor must view parked orders")
	}
	// Whoever rings a sale holds and recalls orders, from a till PIN session
	// or from the back office login: the terminal opened there sends that
	// login's role, and a manager's held order was refused.
	for _, role := range []string{"supervisor", "manager"} {
		if !HasPermission(role, "parkedorder", ActionCreate) {
			t.Errorf("%s must hold and recall parked orders", role)
		}
	}
	if !HasPermission("pos_admin", "pos", ActionView) {
		t.Error("pos_admin must view pos")
	}
	if !HasPermission("pos_admin", "cashiersession", ActionCreate) {
		t.Error("pos_admin must create cashier sessions")
	}
	sup := GetRoleLimits("pos_supervisor")
	if sup.MaxDiscountPercent != 25 || !sup.CanRefund {
		t.Errorf("pos_supervisor limits = %+v, want supervisor limits", sup)
	}
	admin := GetRoleLimits("pos_admin")
	if admin.MaxDiscountPercent != 100 || !admin.CanManageUsers {
		t.Errorf("pos_admin limits = %+v, want company_admin limits", admin)
	}
}

func TestUnknownRoleHasNoPermissions(t *testing.T) {
	if HasPermission("nonexistent_role", "product", ActionView) {
		t.Error("unknown role should have no permissions")
	}
}

func TestManagerPermissions(t *testing.T) {
	if !HasPermission("manager", "product", ActionCreate) {
		t.Error("manager should be able to create products")
	}
	if HasPermission("manager", "employee", ActionDelete) {
		t.Error("manager should not be able to delete employees")
	}
	if !HasPermission("manager", "userrole", ActionView) {
		t.Error("manager should have userrole view (UserRole entity reads)")
	}
	if !HasPermission("manager", "userrole", ActionEdit) {
		t.Error("manager should have userrole edit (parity with employee)")
	}
}

// TestEmployeeResourceUsesSingular ensures RBAC uses singular "employee" (not "employees") so that
// auth handlers checking employee Create/Edit are consistent.
func TestEmployeeResourceUsesSingular(t *testing.T) {
	if !HasPermission("admin", "employee", ActionCreate) {
		t.Error("admin should have employee create (singular resource name)")
	}
	if !HasPermission("admin", "employee", ActionEdit) {
		t.Error("admin should have employee edit (singular resource name)")
	}
	if !HasPermission("manager", "employee", ActionCreate) {
		t.Error("manager should have employee create")
	}
	if !HasPermission("manager", "employee", ActionView) {
		t.Error("manager should have employee view")
	}
}

func TestSupervisorUserroleViewOnly(t *testing.T) {
	if !HasPermission("supervisor", "userrole", ActionView) {
		t.Error("supervisor should have userrole view")
	}
	if HasPermission("supervisor", "userrole", ActionEdit) {
		t.Error("supervisor should not have userrole edit")
	}
}

// TestCashierHasPosPermission ensures cashier can open_cash_drawer (pos Edit).
func TestPosTillCanReadCatalogItSells(t *testing.T) {
	// Opening a variant, a coupon, or a serial on the till is a read.
	// It must not 403 (LB-1101) for the roles that operate the register.
	reads := []string{"ProductAttribute", "Promotion", "Coupon", "Batch", "SerialNumber", "CashTransactionReason"}
	for _, role := range []string{"cashier", "pos_cashier", "pos_user", "pos_supervisor", "supervisor", "sales_rep"} {
		for _, resource := range reads {
			if !HasPermission(role, resource, ActionView) {
				t.Errorf("%s must view %s", role, resource)
			}
			if HasPermission(role, resource, ActionEdit) {
				t.Errorf("%s must not edit %s", role, resource)
			}
		}
	}
	for _, role := range []string{"cashier", "pos_cashier", "pos_user", "sales_rep"} {
		if !HasPermission(role, "sale", ActionEdit) {
			t.Errorf("%s must edit sale (line discounts / price override on the till)", role)
		}
		if !HasPermission(role, "pos", ActionEdit) {
			t.Errorf("%s must edit pos (cart / park workflows)", role)
		}
	}
}

func TestCashierHasPosPermission(t *testing.T) {
	if !HasPermission("cashier", "pos", ActionView) {
		t.Error("cashier should have pos view")
	}
	if !HasPermission("cashier", "pos", ActionEdit) {
		t.Error("cashier should have pos edit for open_cash_drawer")
	}
}

// TestViewerCannotBulkCreate ensures viewer has view-only; bulk actions require Create/Edit/Delete.
func TestViewerCannotBulkCreate(t *testing.T) {
	if HasPermission("viewer", "product", ActionCreate) {
		t.Error("viewer should not have product create")
	}
	if HasPermission("viewer", "product", ActionDelete) {
		t.Error("viewer should not have product delete")
	}
}

// TestActionAdminWildcard ensures that a role with ActionAdmin on a resource
// automatically inherits all specific actions (View, Create, etc.) for that resource.
func TestActionAdminWildcard(t *testing.T) {
	// Accountant has view-only on user (least-privilege correction).
	if !HasPermission("accountant", "user", ActionView) {
		t.Error("accountant should have user view")
	}
	if HasPermission("accountant", "user", ActionEdit) {
		t.Error("accountant should NOT have user edit (view-only)")
	}
	// admin has ActionAdmin on product — verify wildcard inheritance works.
	if !HasPermission("admin", "product", ActionView) {
		t.Error("admin should have product view (inherited from ActionAdmin)")
	}
	if !HasPermission("admin", "product", ActionDelete) {
		t.Error("admin should have product delete (inherited from ActionAdmin)")
	}
}

func TestCustomerPermissions(t *testing.T) {
	if !HasPermission("customer", "portal", ActionView) {
		t.Error("customer should have portal view")
	}
	if !HasPermission("customer", "sale", ActionView) {
		t.Error("customer should have sale view")
	}
	if HasPermission("customer", "product", ActionView) {
		t.Error("customer should not have product view")
	}
	if HasPermission("customer", "pos", ActionView) {
		t.Error("customer should not have pos view")
	}
}

func TestSetupAdminPermissions(t *testing.T) {
	if !HasPermission("setup_admin", "tenant", ActionAdmin) {
		t.Error("setup_admin should have tenant admin")
	}
	if !HasPermission("setup_admin", "pos", ActionAdmin) {
		t.Error("setup_admin should have pos admin for initial register setup")
	}
	if HasPermission("setup_admin", "product", ActionCreate) {
		t.Error("setup_admin should not have product create (not for onboarding)")
	}
}

func TestPOSPermissions(t *testing.T) {
	rolesWithPOS := []string{"cashier", "manager", "supervisor", "tenant_admin", "company_admin"}
	for _, role := range rolesWithPOS {
		if !HasPermission(role, "pos", ActionView) {
			t.Errorf("%s should have pos view access", role)
		}
	}
}

func TestCompanyAdminHasPosManage(t *testing.T) {
	if !HasPermission("company_admin", "pos", ActionManage) {
		t.Error("company_admin should have pos manage access")
	}
}

func TestManagerHasPosManageViaAdmin(t *testing.T) {
	if !HasPermission("manager", "pos", ActionManage) {
		t.Error("manager should have pos manage via ActionAdmin wildcard")
	}
	if !HasPermission("setup_admin", "pos", ActionManage) {
		t.Error("setup_admin should have pos manage via ActionAdmin wildcard")
	}
	if HasPermission("cashier", "pos", ActionManage) {
		t.Error("cashier must not have pos manage")
	}
	if HasPermission("supervisor", "pos", ActionManage) {
		t.Error("supervisor must not have pos manage")
	}
}

func TestSupervisorApprovesVoidsAndSessionExceptions(t *testing.T) {
	if !HasPermission("supervisor", "sale", ActionVoid) {
		t.Error("supervisor should have sale void")
	}
	if !HasPermission("supervisor", "pos", ActionApprove) {
		t.Error("supervisor should have pos approve")
	}
	if HasPermission("supervisor", "pos", ActionAdmin) {
		t.Error("supervisor must not have pos admin (devices, PINs, POS security)")
	}
	for _, role := range []string{"cashier", "pos_cashier", "sales_rep"} {
		if HasPermission(role, "pos", ActionApprove) || HasPermission(role, "sale", ActionVoid) {
			t.Errorf("%s must not approve POS exceptions or void sales", role)
		}
	}
}

func TestExpenseApprovers(t *testing.T) {
	for _, role := range []string{"accountant", "manager"} {
		for _, resource := range []string{"expense", "expenses", "Expense"} {
			if !HasPermission(role, resource, ActionApprove) || !HasPermission(role, resource, ActionEdit) {
				t.Errorf("%s should have %s edit and approve", role, resource)
			}
		}
	}
	for _, role := range []string{"supervisor", "cashier", "sales_rep", "viewer"} {
		if HasPermission(role, "expense", ActionApprove) {
			t.Errorf("%s must not approve expenses", role)
		}
	}
	if HasPermission("accountant", "timesheets", ActionApprove) {
		t.Error("accountant must not approve timesheets")
	}
}

// ─── Resource Alias Tests ───────────────────────────────────────────────────

func TestResourceAliasResolution(t *testing.T) {
	// Plural → singular aliases
	aliases := map[string]string{
		"products":  "product",
		"package":   "product",
		"packages":  "product",
		"sales":     "sale",
		"customers": "customer",
		"invoices":  "invoice",
		"employees": "employee",
	}
	for plural, singular := range aliases {
		got := resolveResource(plural)
		if got != singular {
			t.Errorf("resolveResource(%q) = %q, want %q", plural, got, singular)
		}
	}
}

func TestPluralResourcePermission(t *testing.T) {
	// Admin should have permission on "products" (plural alias) just as on "product"
	if !HasPermission("admin", "products", ActionCreate) {
		t.Error("admin should have products (plural alias) create")
	}
	if !HasPermission("admin", "sales", ActionDelete) {
		t.Error("admin should have sales (plural alias) delete")
	}
}

func TestSnakeCaseResourcePermission(t *testing.T) {
	// Manager has "salesorder" in the registry; "sales_orders" should resolve
	if !HasPermission("manager", "sales_orders", ActionView) {
		t.Error("manager should have sales_orders (snake_case alias) view")
	}
	if !HasPermission("manager", "stock_movements", ActionView) {
		t.Error("manager should have stock_movements (snake_case alias) view")
	}
}

func TestTaxRulePermission(t *testing.T) {
	for _, resource := range []string{"TaxRule", "taxrule"} {
		if !HasPermission("accountant", resource, ActionView) {
			t.Errorf("accountant should have %s view", resource)
		}
	}
}

func TestPOSTerminalConfigPermissionAlias(t *testing.T) {
	if got := resolveResource("PosTerminalConfig"); got != "posconfiguration" {
		t.Fatalf("resolveResource(%q) = %q, want %q", "PosTerminalConfig", got, "posconfiguration")
	}
	if !HasPermission("manager", "PosTerminalConfig", ActionView) {
		t.Error("manager should have PosTerminalConfig view via posconfiguration alias")
	}
	if HasPermission("manager", "PosTerminalConfig", ActionEdit) {
		t.Error("permission alias must not broaden manager PosTerminalConfig edit access")
	}
	if HasPermission("cashier", "PosTerminalConfig", ActionView) {
		t.Error("permission alias must not grant cashier PosTerminalConfig view access")
	}
}

func TestReceiptTemplatePermissionAlignment(t *testing.T) {
	for _, resource := range []string{"ReceiptTemplate", "receipt_templates"} {
		if !HasPermission("manager", resource, ActionView) {
			t.Errorf("manager should have %s view access", resource)
		}
		if HasPermission("manager", resource, ActionEdit) {
			t.Errorf("manager receipt template access must remain view-only for %s", resource)
		}
		if HasPermission("cashier", resource, ActionView) {
			t.Errorf("cashier must not gain %s view access", resource)
		}
	}
}

func TestEndOfDaySnapshotPermissionAlias(t *testing.T) {
	for _, resource := range []string{"EndOfDaySnapshot", "end_of_day_snapshot", "end_of_day_snapshots"} {
		if got := resolveResource(resource); got != "endofdayreport" {
			t.Fatalf("resolveResource(%q) = %q, want endofdayreport", resource, got)
		}
		for _, role := range []string{"manager", "supervisor", "cashier", "viewer"} {
			if !HasPermission(role, resource, ActionView) {
				t.Errorf("%s should read %s through its end-of-day report grant", role, resource)
			}
			if HasPermission(role, resource, ActionEdit) {
				t.Errorf("%s must not edit %s through a read-only report grant", role, resource)
			}
		}
		if HasPermission("inventory", resource, ActionView) {
			t.Errorf("inventory must not gain %s access", resource)
		}
	}
}

func TestPurchaseOrderItemPermissionAlias(t *testing.T) {
	for _, resource := range []string{"PurchaseOrderItem", "purchase_order_items"} {
		for _, role := range []string{"manager", "inventory_manager", "viewer", "cashier"} {
			for _, action := range []Action{ActionView, ActionCreate, ActionEdit, ActionDelete} {
				if HasPermission(role, resource, action) != HasPermission(role, "purchaseorder", action) {
					t.Errorf("%s %s %s must match its parent purchase-order grant", role, resource, action)
				}
			}
		}
	}
}

func TestAutomationWorkflowResourceAlias(t *testing.T) {
	// Legacy automation.* grants resolve to workflow after automation-core consolidation.
	if !HasPermission("manager", "automation", ActionView) {
		t.Error("manager should have automation (alias → workflow) view")
	}
	if !HasPermission("manager", "automations", ActionView) {
		t.Error("manager should have automations (alias → workflow) view")
	}
	if HasPermission("viewer", "automation", ActionCreate) {
		t.Error("viewer should not inherit workflow create via automation alias")
	}
}

// ─── KB Role Tests ──────────────────────────────────────────────────────────

func TestKBAdminPermissions(t *testing.T) {
	if !HasPermission("kb_admin", "knowledgebase", ActionCreate) {
		t.Error("kb_admin should have knowledgebase create")
	}
	if !HasPermission("kb_admin", "document", ActionDelete) {
		t.Error("kb_admin should have document delete")
	}
}

func TestKBEditorCannotDelete(t *testing.T) {
	if HasPermission("kb_editor", "knowledgebase", ActionDelete) {
		t.Error("kb_editor should not have knowledgebase delete")
	}
	if !HasPermission("kb_editor", "knowledgebase", ActionEdit) {
		t.Error("kb_editor should have knowledgebase edit")
	}
}

func TestKBReviewerLimitedAccess(t *testing.T) {
	if !HasPermission("kb_reviewer", "knowledgebase", ActionView) {
		t.Error("kb_reviewer should have knowledgebase view")
	}
	if !HasPermission("kb_reviewer", "knowledgebase", ActionEdit) {
		t.Error("kb_reviewer should have knowledgebase edit")
	}
	if HasPermission("kb_reviewer", "knowledgebase", ActionCreate) {
		t.Error("kb_reviewer should not have knowledgebase create")
	}
}

func TestOperationalRolesCanAccessSessionInfra(t *testing.T) {
	roles := []string{
		"manager", "supervisor", "cashier", "sales_rep",
		"inventory_staff", "inventory_clerk", "inventory_manager",
		"accountant", "setup_admin",
	}
	resources := []string{"module", "tenantmodule", "notification"}

	for _, role := range roles {
		for _, res := range resources {
			if !HasPermission(role, res, ActionView) {
				t.Errorf("%s should have %s view (session/navigation infra)", role, res)
			}
		}
	}

	// The user directory (emails, last sign-in) is not session infra: a till
	// or warehouse role does not read it.
	for _, role := range []string{"cashier", "sales_rep", "inventory_staff", "inventory_clerk"} {
		if HasPermission(role, "user", ActionView) {
			t.Errorf("%s should not have user view", role)
		}
	}
	for _, role := range []string{"manager", "supervisor", "accountant", "viewer"} {
		if !HasPermission(role, "user", ActionView) {
			t.Errorf("%s should have user view", role)
		}
	}

	if HasPermission("customer", "module", ActionView) {
		t.Error("customer should not have module view (portal-only role)")
	}
}

func TestOperationalRolesCanMarkNotificationsRead(t *testing.T) {
	roles := []string{"manager", "supervisor", "cashier", "sales_rep", "inventory_staff", "accountant"}

	for _, role := range roles {
		if !HasPermission(role, "notification", ActionEdit) {
			t.Errorf("%s should have notification edit (mark-as-read)", role)
		}
	}
}

func TestOperationalRolesHaveCollaborationPermissions(t *testing.T) {
	// Manager should have full task / comment / document / knowledgebase permissions
	managerCollab := []struct {
		res string
		act Action
	}{
		{"task", ActionView}, {"task", ActionCreate}, {"task", ActionEdit}, {"task", ActionDelete}, {"task", ActionAssign},
		{"comment", ActionView}, {"comment", ActionCreate}, {"comment", ActionEdit},
		{"document", ActionView}, {"document", ActionCreate}, {"document", ActionEdit},
		{"knowledgebase", ActionView}, {"knowledgebase", ActionCreate}, {"knowledgebase", ActionEdit},
	}
	for _, tc := range managerCollab {
		if !HasPermission("manager", tc.res, tc.act) {
			t.Errorf("manager should have %s permission on %s", tc.act, tc.res)
		}
	}

	// Supervisor should have tasks, comments, documents, and knowledgebase
	supervisorCollab := []struct {
		res string
		act Action
	}{
		{"task", ActionView}, {"task", ActionCreate}, {"task", ActionEdit}, {"task", ActionAssign},
		{"comment", ActionView}, {"comment", ActionCreate}, {"comment", ActionEdit},
		{"document", ActionView}, {"document", ActionCreate},
		{"knowledgebase", ActionView},
	}
	for _, tc := range supervisorCollab {
		if !HasPermission("supervisor", tc.res, tc.act) {
			t.Errorf("supervisor should have %s permission on %s", tc.act, tc.res)
		}
	}

	// Cashier should have task view, comment view/create
	cashierCollab := []struct {
		res string
		act Action
	}{
		{"task", ActionView},
		{"comment", ActionView}, {"comment", ActionCreate},
	}
	for _, tc := range cashierCollab {
		if !HasPermission("cashier", tc.res, tc.act) {
			t.Errorf("cashier should have %s permission on %s", tc.act, tc.res)
		}
	}
}

func TestPOSOperatorRegistersAreReadOnly(t *testing.T) {
	for _, role := range []string{"cashier", "pos_cashier", "pos_user", "sales_rep"} {
		if !HasPermission(role, "Register", ActionView) {
			t.Errorf("%s cannot load registers", role)
		}
		for _, action := range []Action{ActionCreate, ActionEdit, ActionDelete, ActionAdmin} {
			if HasPermission(role, "Register", action) {
				t.Errorf("%s must not have register %s", role, action)
			}
		}
	}
}

func TestAccountantCanonicalFinanceResources(t *testing.T) {
	for _, resource := range []string{"account", "accounting", "finance", "vendor", "suppliers", "JournalEntry", "journals", "trial_balance", "general_ledger", "balance_sheet", "profit_loss", "cash_flow"} {
		if !HasPermission("accountant", resource, ActionView) {
			t.Errorf("accountant must be able to view %s", resource)
		}
		if HasPermission("accountant", resource, ActionDelete) {
			t.Errorf("accountant must not be able to delete %s", resource)
		}
	}
	if HasPermission("cashier", "accounting", ActionView) {
		t.Error("cashier must not gain accounting access")
	}
}

// A shop buys through purchase orders: the owner and admin, and the stock
// clerk, approve and receive them; the cashier does neither.
func TestShopPurchaseOrderReceiveGrants(t *testing.T) {
	for _, role := range []string{"tenant_admin", "company_admin", "inventory_staff"} {
		for _, action := range []Action{ActionApprove, ActionReceive} {
			if !HasPermission(role, "purchaseorder", action) {
				t.Errorf("%s should hold purchaseorder:%s", role, action)
			}
		}
	}
	for _, action := range []Action{ActionApprove, ActionReceive} {
		if HasPermission("cashier", "purchaseorder", action) {
			t.Errorf("cashier must not hold purchaseorder:%s", action)
		}
	}
}

// The shop's stock clerk works in products, stock and receiving. The HR,
// people, audit, session and chart-of-accounts pages are phase-2 modules the
// shop app does not show, so the role carries none of their view grants.
func TestInventoryStaffHasNoPhaseTwoViewGrants(t *testing.T) {
	for _, resource := range []string{"hr", "employee", "auditlog", "usersession", "account"} {
		if HasPermission("inventory_staff", resource, ActionView) {
			t.Errorf("inventory_staff must not hold %s:view", resource)
		}
	}
	// The client audit logger still records activity, and the shop pages the
	// clerk opens stay reachable.
	if !HasPermission("inventory_staff", "auditlog", ActionCreate) {
		t.Error("inventory_staff should keep auditlog:create for client-side activity logging")
	}
	for _, resource := range []string{"product", "stockadjustment", "goodsreceipt", "purchaseorder", "company", "notification"} {
		if !HasPermission("inventory_staff", resource, ActionView) {
			t.Errorf("inventory_staff should hold %s:view", resource)
		}
	}
}
