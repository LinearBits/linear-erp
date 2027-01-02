package entitypolicy

// parentPermissionResources maps an entity to the parent RBAC resources that
// also grant access to it: sub-entities that are managed under a parent
// resource (leave and payroll records under employee and payrollrun, budget
// lines under budget, RFQs under purchaseorder, ...). A permission check on the
// entity itself is always tried first; these are the fallbacks, in order.
var parentPermissionResources = map[string][]string{
	// Access-control entities are granted through the Companies access UI.
	"role":           {"accesscontrol"},
	"roletemplate":   {"accesscontrol"},
	"rolepermission": {"accesscontrol"},
	"userrole":       {"accesscontrol"},

	// Leave, payroll and training sub-entities gate on their parent resource.
	"leaverequest":            {"employee"},
	"leavebalance":            {"employee"},
	"leavebalanceadjustment":  {"employee"},
	"leavetype":               {"employee"},
	"companyholiday":          {"employee"},
	"trainingmodule":          {"employee"},
	"timelog":                 {"employee"},
	"salarycomponent":         {"payrollrun"},
	"employeesalarycomponent": {"payrollrun"},
	"payrolltaxbracket":       {"payrollrun"},
	"payslipline":             {"payrollrun"},
	"payrollleaveday":         {"payrollrun"},
	"payrollpaidday":          {"payrollrun"},
	"payrollpayitem":          {"payrollrun"},
	"payrollliability":        {"payrollrun"},
	"payrollremittance":       {"payrollrun"},
	// Payments of a tax return are recorded and listed with the returns.
	"taxpayment": {"taxreport"},
	// Withholding rates are kept with the returns that declare the tax; every
	// role reads them, to pick a supplier's or customer's.
	"withholdingtype": {"taxreport", "tax"},
	// Opening balances are the books' first entries.
	"openingbalance":      {"journalentry"},
	"payrollpayment":      {"payrollrun"},
	"employeeloan":        {"payrollrun"},
	"employeeloanentry":   {"payrollrun"},
	"finalsettlement":     {"payrollrun"},
	"finalsettlementline": {"payrollrun"},
	// Budget lines are maintained under their budget.
	"budgetline": {"budget"},
	// An article's saved versions are its history, kept under the article.
	"documentversion": {"document"},
	// RFQs and vendor quotations are part of the purchase-order flow.
	"rfq":             {"purchaseorder"},
	"vendorquotation": {"purchaseorder"},
	// Whoever buys sees what was asked for.
	"purchaserequest":  {"purchaseorder"},
	"stockreservation": {"stocklevel"},
	// Where an item lies and when it is reordered is kept with its stock.
	"productwarehousesetting": {"stocklevel"},
	// What a supplier charges is a buyer's figure: seeing the supplier
	// (vendor:view, which every role has) does not open it.
	"vendoritem": {"purchaseorder"},
	// Cash-transaction reasons and hospitality modifiers/KDS tickets are managed within POS.
	"cashtransactionreason": {"pos"},
	"posmodifiergroup":      {"pos"},
	"posmodifieroption":     {"pos"},
	"poskitchenticket":      {"pos"},
	"poskitchenticketitem":  {"pos"},
	// Cashier ledger lines are listed from POS and from transaction reports.
	// Generic writes are rejected; these parents only open list/view.
	"cashierledger": {"pos", "report"},
	// A transfer between own accounts is a journal with a form.
	"fundtransfer": {"journalentry"},
	"banksignoff":  {"journalentry"},
	"bankrule":     {"journalentry"},
	// Journal lines are append-only and listed on the transaction report.
	"transactionledger":      {"report"},
	"workflowexecution":      {"workflow"},
	"workflowtemplate":       {"workflow"},
	"decisiontable":          {"workflowlogic"},
	"tenantworkflowtemplate": {"workflow"},
	"tasktemplate":           {"task"},
	"templatepartial":        {"template"},
	"subscriptionplan":       {"customersubscriptions"},
	"recurringinvoice":       {"invoice"},
	"webhookdeliveryqueue":   {"systemsetting"},
	"webhooklog":             {"systemsetting"},
	"companysettings":        {"systemsetting"},
	"userpreference":         {"systemsetting"},
	// The POS sales ledger uses the POS resource so cashier and inventory
	// roles read it through their POS grant.
	"sale":                {"pos"},
	"saleitem":            {"sale", "pos"},
	"pricehistory":        {"product"},
	"giftcardtransaction": {"giftcard", "giftcardledgers"},
}

// ParentPermissionResources returns the parent RBAC resources that also grant
// access to entity, beyond the entity's own resource key.
func ParentPermissionResources(entity string) []string {
	return parentPermissionResources[NormalizeEntity(entity)]
}
