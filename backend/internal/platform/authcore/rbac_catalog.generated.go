// The permission catalog: resource and action aliases, the record types every
// own-records role is held to, and discount limits per role. It is maintained
// by hand: the script and manifest it was first generated from are not in this
// repository. packages/erp-shared mirrors the aliases for the web app, and
// web/apps/erp/kit/permissions.test.ts fails when the two differ.

package authcore

import "strings"

var generatedResourceAliases = map[string]string{
	"access_control":         "accesscontrol",
	"accounting":             "account",
	"accounts":               "account",
	"accounts_payable":       "accountspayable",
	"accounts_receivable":    "accountsreceivable",
	"appointment":            "appointments",
	"approval_chains":        "workflow",
	"approval_workflows":     "approvalworkflow",
	"approvalchain":          "workflow",
	"approvalchains":         "workflow",
	"approvals":              "approvalworkflow",
	"asset_categories":       "assetcategories",
	"assetcategory":          "assetcategories",
	"attendance":             "employee",
	"audit_log":              "auditlog",
	"audit_logs":             "auditlog",
	"automation":             "workflow",
	"automations":            "workflow",
	"b2b_contracts":          "b2bcontracts",
	"b2b_tiers":              "b2btiers",
	"b2bcontract":            "b2bcontracts",
	"b2btier":                "b2btiers",
	"balance_sheet":          "journalentry",
	"balancesheet":           "journalentry",
	"batch_tracking":         "batch",
	"batchtracking":          "batch",
	"benefit_enrollments":    "benefitenrollments",
	"benefit_plans":          "benefitplans",
	"benefitenrollment":      "benefitenrollments",
	"benefitplan":            "benefitplans",
	"booking_services":       "bookingservices",
	"bookingservice":         "bookingservices",
	"brands":                 "brand",
	"budgets":                "budget",
	"cash_flow":              "journalentry",
	"cash_movement":          "cashmovement",
	"cash_movements":         "cashmovement",
	"cashflow":               "journalentry",
	"cashier_session":        "cashiersession",
	"cashier_sessions":       "cashiersession",
	"categories":             "category",
	"chart_of_accounts":      "account",
	"comments":               "comment",
	"commission_entries":     "commissionentries",
	"commission_rules":       "commissionrules",
	"commissionentry":        "commissionentries",
	"commissionrule":         "commissionrules",
	"companies":              "company",
	"cost_center":            "costcenter",
	"cost_centers":           "costcenter",
	"coupons":                "coupon",
	"customer_group":         "customergroup",
	"custom_field":           "customfield",
	"custom_fields":          "customfield",
	"customer_groups":        "customergroup",
	"customer_segment":       "customersegment",
	"customer_segments":      "customersegment",
	"customer_subscriptions": "customersubscriptions",
	"customers":              "customer",
	"customersubscription":   "customersubscriptions",
	"dashboard":              "dashboard",
	"departments":            "department",
	"depreciation_entries":   "depreciationentries",
	"depreciation_schedules": "depreciationschedules",
	"depreciationentry":      "depreciationentries",
	"depreciationschedule":   "depreciationschedules",
	"documents":              "document",
	"employee_compensation":  "employeecompensation",
	"employees":              "employee",
	"end_of_day_reports":     "endofdayreport",
	"end_of_day_snapshot":    "endofdayreport",
	"end_of_day_snapshots":   "endofdayreport",
	"endofdaysnapshot":       "endofdayreport",
	"event":                  "events",
	"event_sessions":         "eventsessions",
	"eventsession":           "eventsessions",
	"exchange_rate":          "exchangerate",
	"exchange_rates":         "exchangerate",
	"expenses":               "expense",
	"finance":                "account",
	"fixed_asset":            "fixedasset",
	"fixed_assets":           "fixedasset",
	"forecast_models":        "forecastmodels",
	"forecast_predictions":   "forecastpredictions",
	"forecastmodel":          "forecastmodels",
	"forecastprediction":     "forecastpredictions",
	"general_ledger":         "account",
	"generalledger":          "account",
	"gift_card":              "giftcard",
	"gift_cards":             "giftcard",
	"goods_receipt":          "goodsreceipt",
	"goods_receipts":         "goodsreceipt",
	"hr":                     "employee",
	"import_history":         "importhistory",
	"integrations":           "integration",
	"inventory":              "stocklevel",
	"invoices":               "invoice",
	"issued_tickets":         "issuedtickets",
	"issuedticket":           "issuedtickets",
	"job_applications":       "jobapplications",
	"job_postings":           "jobpostings",
	"jobapplication":         "jobapplications",
	"jobposting":             "jobpostings",
	"journals":               "journalentry",
	"knowledge_base":         "knowledgebase",
	"landed_cost":            "landedcost",
	"landed_costs":           "landedcost",
	"leave_request":          "leaverequest",
	"leave_requests":         "leaverequest",
	"loyalty_accounts":       "loyaltyaccounts",
	"loyalty_ledgers":        "loyaltyledgers",
	"loyalty_program":        "loyaltyprogram",
	"loyalty_programs":       "loyaltyprogram",
	"loyaltyaccount":         "loyaltyaccounts",
	"loyaltyledger":          "loyaltyledgers",
	"member":                 "members",
	"membership_tiers":       "membershiptiers",
	"membershiptier":         "membershiptiers",
	"modules":                "module",
	"notifications":          "notification",
	"operations":             "operation",
	"package":                "product",
	"packages":               "product",
	"payments":               "payment",
	"payroll_run":            "payrollrun",
	"payroll_runs":           "payrollrun",
	"payslip":                "payslip",
	"payslips":               "payslip",
	"performance_goals":      "performancegoals",
	"performance_reviews":    "performancereviews",
	"performancegoal":        "performancegoals",
	"performancereview":      "performancereviews",
	"po":                     "pos",
	"pos_configuration":      "posconfiguration",
	"posterminalconfig":      "posconfiguration",
	"price_list":             "pricelist",
	"price_lists":            "pricelist",
	"product_attribute":      "productattribute",
	"product_attributes":     "productattribute",
	"product_variant":        "productvariant",
	"product_variants":       "productvariant",
	"products":               "product",
	"productvariant":         "productvariant",
	"profit_loss":            "journalentry",
	"profitloss":             "journalentry",
	"projects":               "project",
	"promotions":             "promotion",
	"purchase_order":         "purchaseorder",
	"purchase_order_items":   "purchaseorder",
	"purchase_orders":        "purchaseorder",
	"purchaseorderitem":      "purchaseorder",
	"purchasing":             "purchaseorder",
	"quotations":             "quotation",
	"receipt_templates":      "receipttemplate",
	"receipts":               "receipt",
	"registers":              "register",
	"reports":                "report",
	"reservation":            "reservations",
	"returns":                "return",
	"rfqs":                   "rfq",
	"rma_items":              "rmaitems",
	"rma_requests":           "rmarequests",
	"rmaitem":                "rmaitems",
	"rmarequest":             "rmarequests",
	"roles":                  "role",
	"sales":                  "sale",
	"sales_deliveries":       "salesdelivery",
	"sales_delivery":         "salesdelivery",
	"sales_order":            "salesorder",
	"sales_orders":           "salesorder",
	"salesorder":             "salesorder",
	"schedule":               "schedules",
	"security_dashboard":     "securitydashboard",
	"serial_numbers":         "serialnumber",
	"settings":               "systemsetting",
	"shift":                  "shifts",
	"stock_adjustment":       "stockadjustment",
	"stock_adjustments":      "stockadjustment",
	"stock_count":            "stockcount",
	"stock_counts":           "stockcount",
	"stock_level":            "stocklevel",
	"stock_levels":           "stocklevel",
	"stock_movement":         "stockmovement",
	"stock_movements":        "stockmovement",
	"stock_transfer":         "stocktransfer",
	"stock_transfers":        "stocktransfer",
	"suppliers":              "vendor",
	"support_articles":       "supportarticles",
	"support_cases":          "supportcases",
	"supportarticle":         "supportarticles",
	"supportcase":            "supportcases",
	"system_settings":        "systemsetting",
	"table_layouts":          "tablelayouts",
	"tablelayout":            "tablelayouts",
	"tasks":                  "task",
	"tax_entries":            "taxentries",
	"tax_report":             "taxreport",
	"tax_reports":            "taxreport",
	"tax_zones":              "taxzones",
	"taxentry":               "taxentries",
	"taxzone":                "taxzones",
	"templates":              "template",
	"tenant_modules":         "tenantmodule",
	"tenants":                "tenant",
	"ticket":                 "tickets",
	"ticket_comments":        "ticketcomments",
	"ticket_types":           "tickettypes",
	"ticketcomment":          "ticketcomments",
	"tickettype":             "tickettypes",
	"timesheet":              "timesheets",
	"timesheet_entries":      "timesheetentries",
	"timesheetentry":         "timesheetentries",
	"tip_entries":            "tipentries",
	"tipentry":               "tipentries",
	"training_courses":       "trainingcourses",
	"training_enrollments":   "trainingenrollments",
	"trainingcourse":         "trainingcourses",
	"trainingenrollment":     "trainingenrollments",
	"trial_balance":          "journalentry",
	"trialbalance":           "journalentry",
	"unit_of_measure":        "unitofmeasure",
	"user_role":              "userrole",
	"user_roles":             "userrole",
	"user_session":           "usersession",
	"user_sessions":          "usersession",
	"users":                  "user",
	"vendor_contracts":       "vendorcontracts",
	"vendor_quotations":      "vendorquotation",
	"vendorcontract":         "vendorcontracts",
	"vendors":                "vendor",
	"warehouses":             "warehouse",
	"widget_builder":         "widgetbuilder",
	"widget_catalog":         "widgetcatalog",
	"workflow_logic":         "workflowlogic",
	"workflowlogic":          "workflowlogic",
	"workflows":              "workflow",
}

var generatedActionAliases = map[string]string{
	"destroy": "delete",
	"list":    "view",
	"modify":  "edit",
	"post":    "create",
	"read":    "view",
	"remove":  "delete",
	"show":    "view",
	"submit":  "create",
	"update":  "edit",
	"write":   "edit",
}

var generatedRoleHierarchy = map[string]int{
	"accountant":        5,
	"admin":             2,
	"cashier":           5,
	"company_admin":     2,
	"customer":          8,
	"inventory_clerk":   6,
	"inventory_manager": 4,
	"inventory_staff":   6,
	"kb_admin":          3,
	"kb_author":         5,
	"kb_editor":         4,
	"kb_reviewer":       5,
	"manager":           3,
	"owner":             1,
	"platform_admin":    0,
	"pos_cashier":       5,
	"pos_user":          5,
	"read_only":         7,
	"sales_rep":         5,
	"setup_admin":       0,
	"supervisor":        4,
	"tenant_admin":      1,
	"viewer":            7,
}

var generatedRoleMaxDiscountPercent = map[string]int{
	"cashier":        10,
	"company_admin":  100,
	"manager":        50,
	"platform_admin": 100,
	"pos_cashier":    10,
	"pos_user":       10,
	"sales_rep":      15,
	"supervisor":     25,
	"tenant_admin":   100,
}

var generatedRoleResolverOverrides = map[string]int{
	"setup_admin": 20,
}

// generatedDataScopeEntities lists entity keys with server-side data_scope enforcement.
var generatedDataScopeEntities = map[string]bool{

	"employee": true,

	"salesorder": true,

	"invoice": true,

	"recurringinvoice": true,
}

// NormalizeAction maps legacy/admin action names to canonical registry actions.
func NormalizeAction(action string) Action {
	if action == "" {
		return Action("")
	}
	key := strings.ToLower(strings.TrimSpace(action))
	if canon, ok := generatedActionAliases[key]; ok {
		return Action(canon)
	}
	return Action(key)
}

// NormalizeResource resolves alias → canonical resource key (lowercase).
func NormalizeResource(resource string) string {
	return resolveResource(resource)
}

// AssignmentLevel returns role assignment rank (lower = higher privilege). Unknown → 999.
func AssignmentLevel(roleType string) int {
	if roleType == "" {
		return 999
	}
	key := strings.ToLower(strings.TrimSpace(roleType))
	if lvl, ok := generatedRoleHierarchy[key]; ok {
		return lvl
	}
	return 999
}

// ResolverLevel returns rank for picking highest-privilege active role (setup_admin deprioritized).
func ResolverLevel(roleType string) int {
	key := strings.ToLower(strings.TrimSpace(roleType))
	if lvl, ok := generatedRoleResolverOverrides[key]; ok {
		return lvl
	}
	return AssignmentLevel(roleType)
}

// DataScopeEntityEnabled reports whether entityKey has server-side data_scope policy.
func DataScopeEntityEnabled(entityKey string) bool {
	return generatedDataScopeEntities[strings.ToLower(strings.TrimSpace(entityKey))]
}
