package authcore

import "github.com/LinearBits/linear-erp/internal/platform/rolelevel"

// viewerRole grants ActionView (and export where the frontend viewer role exports)
// on the cross-module read set declared in permissionConstants.ts viewer.
// Broader than readOnlyRole; kept separate so viewer API access matches FE grants.
func viewerRole() *RolePermissions {
	view := map[Action]bool{ActionView: true}
	viewExport := map[Action]bool{ActionView: true, ActionExport: true}
	return &RolePermissions{
		Name: "viewer",
		Permissions: mergePermissions(map[string]map[Action]bool{
			"company":             view,
			"dashboard":           viewExport,
			"product":             viewExport,
			"productvariant":      view,
			"category":            view,
			"brand":               view,
			"stocklevel":          view,
			"stockmovement":       view,
			"stocktransfer":       view,
			"warehouse":           view,
			"pos":                 {ActionView: true, ActionAccess: true},
			"sale":                view,
			"salesorder":          view,
			"salesdelivery":       view,
			"invoice":             view,
			"return":              view,
			"customer":            view,
			"customerenquiry":     view,
			"vendor":              view,
			"purchaseorder":       view,
			"rfq":                 view,
			"vendorquotation":     view,
			"purchaserequest":     view,
			"account":             view,
			"journalentry":        view,
			"fiscalperiod":        view,
			"payment":             view,
			"employee":            view,
			"user":                view,
			"register":            view,
			"cashiersession":      view,
			"report":              viewExport,
			"document":            view,
			"knowledgebase":       view,
			"kbbookmark":          view,
			"task":                view,
			"comment":             view,
			"template":            view,
			"ai":                  view,
			"hr":                  view,
			"project":             view,
			"automation":          view,
			"workflow":            view,
			"importhistory":       view,
			"endofdayreport":      view,
			"posconfiguration":    view,
			"accesscontrol":       view,
			"forecastmodels":      view,
			"forecastpredictions": view,
		}, sessionInfraView()),
	}
}

// The generated catalog carries its own copy of the role ranks.
func init() {
	generatedRoleHierarchy[rolelevel.Employee] = rolelevel.AssignmentLevel(rolelevel.Employee)
}

// employeeRole is a member of staff with nothing to run in the ERP. Their own
// hours, shifts, leave and payslips come from the self-service functions
// (getMy*, createLeaveRequest, clockAttendance), which answer for the caller's
// record alone and ask for no grant. Beside those they get what a leave request
// is filled in from, tasks given to them, and the knowledge base. They never
// read customers, sales, suppliers, money, or anybody else's staff record.
func employeeRole() *RolePermissions {
	view := map[Action]bool{ActionView: true}
	return &RolePermissions{
		Name: "employee",
		Permissions: mergePermissions(ownStaffPapers(), map[string]map[Action]bool{
			"company":         view,
			"companysettings": view,
			"module":          view,
			"tenantmodule":    view,
			"plugins":         view,
			"notification":    {ActionView: true, ActionEdit: true, ActionCreate: true, ActionDelete: true},
			"auditlog":        {ActionCreate: true},
			"task":            view,
			"comment":         {ActionView: true, ActionCreate: true, ActionDelete: true},
			"knowledgebase":   view,
			"kbbookmark":      view,
			"ai":              view,
		}),
	}
}

// readOnlyRole grants ActionView only on the explicit set of resources the
// frontend read_only scope exposes (permissionConstants.ts read_only). It does
// NOT use the cross-entity "*" view grant, so a read_only token cannot enumerate
// arbitrary entities (employees, payments, journals, audit logs) via the API.
// Keys are the canonical resource names used by the role registry; the frontend
// scope keys (products/inventory/accounting/finance/...) resolve to these via
// the generated catalog aliases before lookup in HasPermission.
func readOnlyRole() *RolePermissions {
	view := map[Action]bool{ActionView: true}
	return &RolePermissions{
		Name: "read_only",
		Permissions: mergePermissions(map[string]map[Action]bool{
			"dashboard":      view,
			"company":        view,
			"product":        view,
			"productvariant": view,
			"category":       view,
			"brand":          view,
			"stocklevel":     view, // frontend "inventory"
			"stockmovement":  view,
			"sale":           view,
			"customer":       view,
			"account":        view, // frontend "accounting"/"finance"
			"journalentry":   view,
			"report":         view,
			"document":       view,
			"knowledgebase":  view,
			"kbbookmark":     view,
			"task":           view,
			"comment":        view,
			"hr":             view,
		}, sessionInfraView()),
	}
}

func setupAdminRole() *RolePermissions {
	return &RolePermissions{
		Name: "setup_admin",
		Permissions: mergePermissions(map[string]map[Action]bool{
			"tenant":        {ActionAdmin: true, ActionCreate: true},
			"company":       {ActionView: true, ActionCreate: true, ActionEdit: true},
			"module":        {ActionView: true, ActionConfigure: true},
			"user":          {ActionAdmin: true},
			"account":       {ActionCreate: true},
			"role":          {ActionCreate: true, ActionView: true, ActionEdit: true, ActionDelete: true},
			"systemsetting": {ActionView: true, ActionCreate: true, ActionEdit: true, ActionConfigure: true},
			"tenantmodule":  {ActionCreate: true},
			"warehouse":     {ActionCreate: true},
			"register":      {ActionCreate: true, ActionAdmin: true},
			"pos":           {ActionAdmin: true},
			"userrole":      {ActionCreate: true, ActionView: true, ActionEdit: true},
			"auditlog":      {ActionView: true},
			"usersession":   {ActionView: true},
			"report":        {ActionView: true, ActionEdit: true, ActionAdmin: true},
			"employee":      {ActionView: true, ActionCreate: true, ActionEdit: true},
		}, sessionInfraView()),
	}
}

func customerRole() *RolePermissions {
	return &RolePermissions{
		Name: "customer",
		Permissions: map[string]map[Action]bool{
			"plugins":        {ActionView: true},
			"customer":       {ActionView: true},
			"loyaltyprogram": {ActionView: true},
			"sale":           {ActionView: true},
			"loyalty":        {ActionView: true},
			"portal":         {ActionView: true},
			// Frontend customer matrix parity (permissionConstants.ts customer): background
			// createNotification/mark-read calls hit entities.create/update on Notification for
			// every shell user, but the customer portal must stay view-only (no create/edit).
			"notification": {ActionView: true},
		},
	}
}

func kbAdminRole() *RolePermissions {
	return &RolePermissions{
		Name: "kb_admin",
		Permissions: map[string]map[Action]bool{
			"company":       {ActionView: true}, // navigation surface: CompanyHub
			"knowledgebase": {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"kbbookmark":    {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"document":      {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"comment":       {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			// Frontend kb_admin matrix parity (permissionConstants.ts kb_admin) plus notification
			// create/edit so the shared app-shell notification calls (createNotification, mark-read)
			// succeed — KB roles do not merge sessionInfraView, so this must be explicit. KB roles
			// never decide approval requests: a chain stage or a rule names approver roles only.
			"dashboard":        {ActionView: true},
			"approvalworkflow": {ActionView: true, ActionCreate: true},
			"notification":     {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
		},
	}
}

func kbEditorRole() *RolePermissions {
	return &RolePermissions{
		Name: "kb_editor",
		Permissions: map[string]map[Action]bool{
			"company":       {ActionView: true}, // navigation surface: CompanyHub
			"knowledgebase": {ActionView: true, ActionCreate: true, ActionEdit: true},
			"kbbookmark":    {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"document":      {ActionView: true, ActionCreate: true, ActionEdit: true},
			"comment":       {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			// Frontend kb_editor matrix parity — see kb_admin comment above.
			"dashboard":        {ActionView: true},
			"approvalworkflow": {ActionView: true, ActionCreate: true},
			"notification":     {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
		},
	}
}

func kbAuthorRole() *RolePermissions {
	return &RolePermissions{
		Name: "kb_author",
		Permissions: map[string]map[Action]bool{
			"company":       {ActionView: true}, // navigation surface: CompanyHub
			"knowledgebase": {ActionView: true, ActionCreate: true, ActionEdit: true},
			"kbbookmark":    {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"document":      {ActionView: true, ActionCreate: true},
			"comment":       {ActionView: true, ActionCreate: true, ActionDelete: true},
			// Frontend kb_author matrix parity — see kb_admin comment above.
			"dashboard":        {ActionView: true},
			"approvalworkflow": {ActionView: true, ActionCreate: true},
			"notification":     {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
		},
	}
}

func kbReviewerRole() *RolePermissions {
	return &RolePermissions{
		Name: "kb_reviewer",
		Permissions: map[string]map[Action]bool{
			"company":       {ActionView: true}, // navigation surface: CompanyHub
			"knowledgebase": {ActionView: true, ActionEdit: true},
			"kbbookmark":    {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"document":      {ActionView: true},
			"comment":       {ActionView: true, ActionCreate: true, ActionDelete: true},
			// Frontend kb_reviewer matrix parity — see kb_admin comment above.
			"dashboard":        {ActionView: true},
			"approvalworkflow": {ActionView: true},
			"notification":     {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
		},
	}
}

// apiKeyRole defines the restricted permissions for programmatic API key access.
// API keys get business-data CRUD but no admin, manage, delete, or system access.
func apiKeyRole() *RolePermissions {
	return &RolePermissions{
		Name: "api_key",
		Permissions: mergePermissions(map[string]map[Action]bool{
			"product":         {ActionView: true, ActionCreate: true, ActionEdit: true},
			"productvariant":  {ActionView: true, ActionCreate: true, ActionEdit: true},
			"customer":        {ActionView: true, ActionCreate: true, ActionEdit: true},
			"customerenquiry": {ActionView: true, ActionCreate: true, ActionEdit: true},
			"sale":            {ActionView: true, ActionCreate: true},
			"invoice":         {ActionView: true, ActionCreate: true},
			"payment":         {ActionView: true, ActionCreate: true},
			"return":          {ActionView: true},
			"salesorder":      {ActionView: true, ActionCreate: true},
			"purchaseorder":   {ActionView: true, ActionCreate: true},
			"rfq":             {ActionView: true, ActionCreate: true},
			"vendorquotation": {ActionView: true, ActionCreate: true},
			"stocklevel":      {ActionView: true},
			"stockmovement":   {ActionView: true},
			"report":          {ActionView: true},
		}, sessionInfraView()),
	}
}
