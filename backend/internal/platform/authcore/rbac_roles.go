package authcore

// managerEntityGrants grants the manager role the entity resources the generic
// entity API checks directly (see entitypolicy.ParentPermissionResources for the
// few entities that gate on another resource).
//
// Keys are the canonical resource keys resolveResource returns at runtime.
// Admin-only resources (edgefunctions) are intentionally excluded.
func managerEntityGrants() map[string]map[Action]bool {
	crud := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true,
		ActionArchive: true, ActionRestore: true,
	}
	crudNoLifecycle := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true,
	}
	// Managers approve their team's expenses and timesheets; filing one only
	// needs edit, so approval is its own action.
	crudApprove := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true, ActionApprove: true,
	}
	createEdit := map[Action]bool{ActionView: true, ActionCreate: true, ActionEdit: true}
	viewExport := map[Action]bool{ActionView: true, ActionExport: true}
	viewOnly := map[Action]bool{ActionView: true}
	viewEdit := map[Action]bool{ActionView: true, ActionEdit: true, ActionExport: true}
	withDelete := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true,
		ActionExport: true, ActionDelete: true,
	}

	return map[string]map[Action]bool{
		// --- Finance & Accounting ---
		// ChartOfAccounts / GeneralLedger / Currency — read-only; accountant role owns writes.
		"account":               viewExport,
		"journalentry":          crud,
		"fiscalperiod":          viewOnly, // journals check their date against the fiscal calendar
		"budget":                crud,
		"costcenter":            createEdit,
		"taxreport":             viewExport, // TaxRule
		"taxzones":              createEdit, // TaxZone
		"accountsreceivable":    viewEdit,   // CustomerTransaction create/edit beyond sessionInfraView view
		"depreciationschedules": createEdit,
		"depreciationentries":   viewExport,
		"expense":               crudApprove,
		"giftcardledgers":       viewExport,

		// --- Warehousing & Inventory ---
		"warehouse": crud,
		// StockTransfer has no direct manager entry but viewer role has it; manager must too.
		"stocktransfer": crud,
		"reservations":  crudNoLifecycle,
		"rmaitems":      createEdit,
		"rmarequests":   crudNoLifecycle,

		// --- POS ---
		// posconfiguration: test-pinned as view-only for manager (TestPOSTerminalConfigPermissionAlias).
		// viewerRole already grants posconfiguration/endofdayreport view; manager must match.
		"posconfiguration": viewOnly,
		"endofdayreport":   viewExport,

		// --- HR & Payroll ---
		// Managers calculate payroll runs (an admin approves them) and decide
		// their reports' leave.
		"payrollrun":           {ActionView: true, ActionCreate: true, ActionExport: true},
		"payslip":              viewExport,
		"employeecompensation": viewOnly,
		"leaverequest":         {ActionView: true, ActionApprove: true},
		"employeedocument":     {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true, ActionApprove: true},
		"employmentcontract":   withDelete,
		"timesheets":           crudApprove,
		"timesheetentries":     crudNoLifecycle,
		"shifts":               createEdit,
		"schedules":            createEdit,
		"performancegoals":     createEdit,
		"performancereviews":   crudApprove,
		"jobapplications":      crudNoLifecycle,
		"jobpostings":          crud,
		"benefitplans":         createEdit,
		"benefitenrollments":   createEdit,

		// --- Sales ---
		"commissionrules":       createEdit,
		"commissionentries":     crudNoLifecycle,
		"customersubscriptions": createEdit,

		// --- Support & Service ---
		"tickets":         crud,
		"ticketcomments":  createEdit,
		"tickettypes":     createEdit,
		"supportcases":    crudNoLifecycle,
		"supportarticles": viewOnly,
		// Box office: sell (issueTicket), redeem and void issued tickets.
		"issuedtickets": {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},

		// --- Scheduling & Events ---
		"appointments":    createEdit,
		"bookingservices": createEdit,
		"events":          crudNoLifecycle,
		"eventsessions":   createEdit,

		// --- E-commerce ---

		// --- Membership & Loyalty ---
		"members":         crudNoLifecycle,
		"membershiptiers": createEdit,
		"loyaltyaccounts": createEdit,
		"loyaltyledgers":  viewExport,

		// --- B2B ---
		"b2bcontracts": crudNoLifecycle,
		"b2btiers":     createEdit,

		// --- Restaurant / Food Service ---
		// Tip entries are booked by sales; edit is paying them out (payoutTips).
		"tipentries": viewEdit,

		// --- Training ---
		"trainingcourses":     createEdit,
		"trainingenrollments": createEdit,

		// --- Forecasting & Analytics ---
		"forecastmodels":      createEdit,
		"forecastpredictions": viewExport,

		// --- Vendors & Contracts ---
		// vendorcontracts: test-pinned as view-only for manager (scaffold module view policy).
		"vendorcontracts": viewOnly,

		// --- Assets ---
		"assetcategories": createEdit,

		// --- Dashboard & UI Personalization ---
		// Managers build and personalize their own widgets / table views.
		"widgetbuilder": withDelete,
		"widgetcatalog": viewOnly,
		"tablelayouts":  withDelete,
	}
}

// sessionInfraView grants read access to navigation and self-service APIs every
// authenticated business role needs at app startup (module sidebar, notifications,
// session tracking). Intentionally excluded from customer (portal-only). It holds
// no user:view: a caller reads their own account without it, and the user
// directory (emails, last sign-in) is for the roles that manage people.
func sessionInfraView() map[string]map[Action]bool {
	return mergePermissions(ownStaffPapers(), map[string]map[Action]bool{
		"module":              {ActionView: true},
		"tenantmodule":        {ActionView: true},
		"plugins":             {ActionView: true},
		"notification":        {ActionView: true, ActionEdit: true, ActionCreate: true, ActionDelete: true},
		"companysettings":     {ActionView: true}, // FeatureFlagContext loads this on every page
		"customertransaction": {ActionView: true}, // dashboard background services
		"dashboard":           {ActionView: true},
		"tax":                 {ActionView: true},
		"auditlog":            {ActionCreate: true}, // Allow client-side AuditLogger to record activity
		"category":            {ActionView: true},
		"brand":               {ActionView: true},
		"vendor":              {ActionView: true},
		"template":            {ActionView: true},
		"pricelist":           {ActionView: true},
		// ai:view is the assistant chat (POST /ai/chat), open to every business role.
		"ai": {ActionView: true},
	})
}

// mergeActions returns a copy of base with the given extra actions added (set to true).
// Used to layer a single action (e.g. approve, manage, import) onto a shared action-set
// constant without mutating the shared map.
func mergeActions(base map[Action]bool, extra ...Action) map[Action]bool {
	out := make(map[Action]bool, len(base)+len(extra))
	for act, allowed := range base {
		out[act] = allowed
	}
	for _, act := range extra {
		out[act] = true
	}
	return out
}

// ownStaffPapers lets everyone on staff keep their own identity papers and
// read their own contract. ownRecordsOnly holds a role without
// employeedocument:approve to the caller's own.
func ownStaffPapers() map[string]map[Action]bool {
	return map[string]map[Action]bool{
		"employeedocument":   {ActionView: true, ActionCreate: true, ActionEdit: true},
		"employmentcontract": {ActionView: true},
	}
}

// withOwnExpenseClaims adds expense self-service to a staff role: file and
// submit its own claims (list/get are limited to the caller's own claims, see
// ApplyDataScopeToFilters). Deciding and paying them (expense:approve) stays
// with manager, accountant and admins.
func withOwnExpenseClaims(perms map[string]map[Action]bool) map[string]map[Action]bool {
	return mergePermissions(perms, map[string]map[Action]bool{
		"expense": {ActionView: true, ActionCreate: true, ActionEdit: true},
	})
}

func mergePermissions(base, extra map[string]map[Action]bool) map[string]map[Action]bool {
	for res, actions := range extra {
		if base[res] == nil {
			base[res] = map[Action]bool{}
		}
		for act, allowed := range actions {
			if allowed {
				base[res][act] = true
			}
		}
	}
	return base
}

func superAdminRole() *RolePermissions {
	return &RolePermissions{
		Name: "platform_admin",
		Permissions: map[string]map[Action]bool{
			"*": {"*": true},
		},
	}
}

func tenantAdminRole() *RolePermissions {
	allActions := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true,
		ActionDelete: true, ActionExport: true,
		ActionArchive: true, ActionRestore: true, ActionVoid: true,
		ActionAdmin: true, ActionManage: true, ActionPublish: true,
		ActionConfigure: true, ActionApprove: true, ActionAssign: true,
		ActionAccess: true, ActionImport: true, ActionReceive: true,
	}
	return &RolePermissions{
		Name: "tenant_admin",
		Permissions: map[string]map[Action]bool{
			"*": allActions,
		},
	}
}

func companyAdminRole() *RolePermissions {
	// Company admin has full control over most things but restricted on system-wide settings/archiving.
	// NOTE: specific resource entries with fewer permissions OVERRIDE the wildcard ("*"),
	// so only list resources here when you intentionally want to restrict them.
	allActions := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true,
		ActionDelete: true, ActionExport: true,
		ActionArchive: true, ActionRestore: true, ActionVoid: true,
		ActionAdmin: true, ActionManage: true, ActionPublish: true,
		ActionConfigure: true, ActionApprove: true, ActionAssign: true,
		ActionAccess: true, ActionImport: true, ActionReceive: true,
	}
	return &RolePermissions{
		Name: "company_admin",
		Permissions: map[string]map[Action]bool{
			"*":             allActions,
			"systemsetting": {ActionView: true, ActionConfigure: true, ActionEdit: true, ActionCreate: true},
		},
	}
}

func managerRole() *RolePermissions {
	crud := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true,
		ActionArchive: true, ActionRestore: true,
	}
	crudWithVoid := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true,
		ActionArchive: true, ActionRestore: true, ActionVoid: true,
	}
	return &RolePermissions{
		Name: "manager",
		Permissions: mergePermissions(map[string]map[Action]bool{
			"product":          {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true, ActionArchive: true, ActionRestore: true, ActionDelete: true, ActionImport: true},
			"productattribute": {ActionView: true, ActionCreate: true, ActionEdit: true},
			"productvariant":   crud,
			"customer":         crud,
			"customersegment":  crud,
			"customerenquiry":  crud,
			"customercampaign": {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true, ActionPublish: true},
			// CRM/pricing resources granted to manager on the frontend (CRM_MANAGE / PRICING_MANAGE);
			// entity CRUD uses entity-name-lowercased keys. gift_cards/promotions = CRUD-no-delete,
			// loyalty_programs = view-only, mirroring the frontend grant.
			"giftcard":        {ActionView: true, ActionCreate: true, ActionEdit: true},
			"loyaltyprogram":  {ActionView: true},
			"promotion":       {ActionView: true, ActionCreate: true, ActionEdit: true},
			"sale":            crudWithVoid,
			"invoice":         crudWithVoid,
			"payment":         crudWithVoid,
			"return":          crudWithVoid,
			"salesorder":      crud,
			"salesdelivery":   {ActionView: true, ActionCreate: true, ActionEdit: true},
			"receipttemplate": {ActionView: true},
			"purchaseorder":   crud,
			// Managers keep the suppliers they buy from, as they raise the POs.
			"vendor":          crud,
			"vendorbank":      {ActionView: true, ActionEdit: true},
			"quotation":       {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"rfq":             crud,
			"vendorquotation": crud,
			"purchaserequest": mergeActions(crud, ActionApprove),
			"operation":       {ActionView: true},
			"serialnumber":    {ActionView: true},
			"stocklevel":      {ActionView: true, ActionEdit: true, ActionExport: true},
			"stockmovement":   crud,
			"stockcount":      mergeActions(crud, ActionApprove),
			"employee":        {ActionView: true, ActionCreate: true, ActionEdit: true},
			// The user directory: task assignees, approvers' names, staffing.
			"user": {ActionView: true},
			// Entity CRUD uses resource name "UserRole" (→ userrole); align with employee for staffing UIs.
			"userrole":         {ActionView: true, ActionEdit: true},
			"report":           {ActionView: true, ActionExport: true, ActionEdit: true, ActionAdmin: true},
			"webhook":          {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"stockadjustment":  crud,
			"goodsreceipt":     crud,
			"pos":              {ActionAdmin: true, ActionAccess: true},
			"register":         {ActionAdmin: true},
			"cashiersession":   {ActionView: true, ActionCreate: true, ActionEdit: true},
			"cashmovement":     {ActionView: true, ActionCreate: true},
			"integration":      {ActionView: true, ActionCreate: true, ActionEdit: true},
			"invitation":       {ActionView: true},
			"auditlog":         {ActionView: true},
			"usersession":      {ActionView: true},
			"billing":          {ActionView: true},
			"batch":            crud,
			"workflow":         {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"workflowlogic":    {ActionView: true},
			"config_revision":  {ActionView: true},
			"systemsetting":    {ActionView: true},
			"accountspayable":  {ActionView: true, ActionEdit: true},
			"approvalworkflow": {ActionView: true, ActionCreate: true, ActionEdit: true, ActionApprove: true},
			"task":             {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true, ActionAssign: true},
			"comment":          {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"document":         {ActionView: true, ActionCreate: true, ActionEdit: true},
			"knowledgebase":    {ActionView: true, ActionCreate: true, ActionEdit: true},
			"kbbookmark":       {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			// B3-18: tax rules and tax entries CRUD for manager role.
			"taxrule":       {ActionView: true, ActionCreate: true, ActionEdit: true},
			"taxentries":    {ActionView: true, ActionCreate: true, ActionEdit: true},
			"accesscontrol": {ActionView: true, ActionManage: true},
			// Equipment maps to fixedasset permission key (see entity_handler_permission_fallbacks.go).
			// Managers need view+CRUD access for Equipment lifecycle and filter endpoints.
			"fixedasset": {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true, ActionArchive: true, ActionRestore: true},
			// Whitelist route parity (inventory_reports, catalog/pricing nav).
			"unitofmeasure":     {ActionView: true},
			"customergroup":     {ActionView: true},
			"coupon":            {ActionView: true},
			"inventory_reports": {ActionView: true, ActionExport: true},
			"company":           {ActionView: true},
			"department":        {ActionView: true},
			"importhistory":     {ActionView: true},
			"project":           {ActionView: true},
			// POS pages read cashier sessions and tips; these are their page grants.
			"pos_reconciliation": {ActionView: true},
			"tips_reports":       {ActionView: true},
			// Hold and recall orders while selling, as cashiers do.
			"parkedorder": {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
		}, mergePermissions(managerEntityGrants(), sessionInfraView())),
	}
}

// posSessionSupervisorRole is the till JWT for a manager/supervisor PIN: the
// supervisor grant under the session's role marker.
func posSessionSupervisorRole() *RolePermissions {
	role := supervisorRole()
	role.Name = "pos_supervisor"
	return role
}

func supervisorRole() *RolePermissions {
	return &RolePermissions{
		Name: "supervisor",
		Permissions: mergePermissions(map[string]map[Action]bool{
			// Navigation surfaces — the route permissions of the pages this role
			// opens, so bootstrap effectivePermissions passes the route gate.
			"company":         {ActionView: true},
			"hr":              {ActionView: true},
			"product":         {ActionView: true, ActionExport: true},
			"productvariant":  {ActionView: true},
			"customer":        {ActionView: true, ActionCreate: true, ActionEdit: true},
			"customersegment": {ActionView: true, ActionCreate: true, ActionEdit: true},
			// Writes a campaign; a manager sends it.
			"customercampaign": {ActionView: true, ActionCreate: true, ActionEdit: true},
			"customerenquiry":  {ActionView: true, ActionCreate: true, ActionEdit: true},
			// sale:void lets supervisors void sales and approve cashiers' voids;
			// pos:approve lets them approve POS session exceptions (open/close
			// with variance). pos:admin is withheld: it also covers device
			// binding, PIN setting and tenant POS security (pos:manage).
			"sale":             {ActionView: true, ActionCreate: true, ActionEdit: true, ActionVoid: true},
			"invoice":          {ActionView: true, ActionCreate: true, ActionEdit: true},
			"payment":          {ActionView: true, ActionCreate: true},
			"return":           {ActionView: true, ActionCreate: true, ActionEdit: true},
			"salesorder":       {ActionView: true, ActionCreate: true, ActionEdit: true},
			"salesdelivery":    {ActionView: true, ActionCreate: true, ActionEdit: true},
			"stocklevel":       {ActionView: true},
			"stockmovement":    {ActionView: true},
			"employee":         {ActionView: true},
			"user":             {ActionView: true},
			"userrole":         {ActionView: true},
			"report":           {ActionView: true, ActionExport: true},
			"pos":              {ActionView: true, ActionEdit: true, ActionAccess: true, ActionConfigure: true, ActionApprove: true},
			"cashiersession":   {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"cashmovement":     {ActionView: true, ActionCreate: true},
			"integration":      {ActionView: true, ActionCreate: true},
			"auditlog":         {ActionView: true},
			"usersession":      {ActionView: true},
			"workflow":         {ActionView: true},
			"approvalworkflow": {ActionView: true, ActionCreate: true, ActionApprove: true},
			"task":             {ActionView: true, ActionCreate: true, ActionEdit: true, ActionAssign: true},
			"comment":          {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"document":         {ActionView: true, ActionCreate: true},
			"knowledgebase":    {ActionView: true},
			"kbbookmark":       {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			// Cash In/Out reason chips on the till.
			"cashtransactionreason": {ActionView: true},
			// Hold and recall orders while selling; the terminal lists them as
			// soon as the session opens.
			"parkedorder": {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			// Gaps vs viewerRole: supervisor (level 4) outranks viewer (level 7) so must have
			// at least what viewer grants.
			"account":            {ActionView: true}, // ChartOfAccounts/GeneralLedger
			"journalentry":       {ActionView: true},
			"warehouse":          {ActionView: true},
			"stocktransfer":      {ActionView: true},
			"posconfiguration":   {ActionView: true, ActionConfigure: true},
			"endofdayreport":     {ActionView: true, ActionExport: true},
			"pos_reconciliation": {ActionView: true},
			"tips_reports":       {ActionView: true},
			// The entities those pages list: the Tips report reads tip entries,
			// POS configuration (pos:configure) reads the receipt templates.
			"tipentries":      {ActionView: true},
			"receipttemplate": {ActionView: true},
			// Operational view grants for common supervisor needs. Payroll is
			// not among them: supervisors see only their own payslips and no
			// colleague's pay.
			"tickets": {ActionView: true},
			// Box office: sell, redeem and void issued tickets; read the ticket
			// types and events they are sold for.
			"issuedtickets": {ActionView: true, ActionCreate: true, ActionEdit: true},
			"tickettypes":   {ActionView: true},
			"events":        {ActionView: true},
			// Frontend supervisor matrix parity (permissionConstants.ts composePermissions):
			// INVENTORY_VIEW batch/serial_numbers, POS_SUPERVISOR registers, Sales receipts/quotations,
			// pricing coupons, loyalty/gift_cards — previously missing, causing 403s.
			"batch":        {ActionView: true},
			"serialnumber": {ActionView: true},
			// Variant picker reads attribute definitions. Supervisors sell; they do not edit the catalog.
			"productattribute":  {ActionView: true},
			"register":          {ActionView: true},
			"receipt":           {ActionView: true},
			"quotation":         {ActionView: true},
			"coupon":            {ActionView: true},
			"loyaltyprogram":    {ActionView: true},
			"giftcard":          {ActionView: true},
			"promotion":         {ActionView: true},
			"inventory_reports": {ActionView: true},
		}, withOwnExpenseClaims(sessionInfraView())),
	}
}
