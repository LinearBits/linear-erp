package authcore

import (
	"context"
	"slices"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// APIKeyArea is one kind of record an API key can be given on its own, as
// "read:<resource>" and, where Writes says so, "write:<resource>".
type APIKeyArea struct {
	Resource string `json:"resource"`
	// Group is the heading the key form lists it under.
	Group string `json:"group"`
	// Creates and Edits are what write:<resource> allows. Nothing a key writes
	// is approved, posted, voided or deleted by a key.
	Creates bool `json:"creates"`
	Edits   bool `json:"edits"`
	// Receives: writing it is receiving goods against a purchase order.
	Receives bool `json:"receives"`
}

// Writes reports whether the area has a write scope.
func (a APIKeyArea) Writes() bool { return a.Creates || a.Edits || a.Receives }

// Permissions are what read:<resource> or write:<resource> allows, as RBAC
// permissions its creator must hold.
func (a APIKeyArea) Permissions(write bool) [][2]string {
	if !write {
		return [][2]string{{a.Resource, string(ActionView)}}
	}
	var out [][2]string
	if a.Creates {
		out = append(out, [2]string{a.Resource, string(ActionCreate)})
	}
	if a.Edits {
		out = append(out, [2]string{a.Resource, string(ActionEdit)})
	}
	if a.Receives {
		out = append(out, [2]string{"purchaseorder", string(ActionReceive)})
	}
	return out
}

const (
	apiGroupStock     = "Products and stock"
	apiGroupBuying    = "Buying"
	apiGroupSelling   = "Selling"
	apiGroupCustomers = "Customers"
	apiGroupService   = "Bookings and service"
	apiGroupMoney     = "Money"
	apiGroupPeople    = "People"
)

func readsArea(group string, resources ...string) []APIKeyArea {
	out := make([]APIKeyArea, len(resources))
	for i, r := range resources {
		out[i] = APIKeyArea{Resource: r, Group: group}
	}
	return out
}

func writesArea(group string, resources ...string) []APIKeyArea {
	out := readsArea(group, resources...)
	for i := range out {
		out[i].Creates, out[i].Edits = true, true
	}
	return out
}

func addsArea(group string, resources ...string) []APIKeyArea {
	out := readsArea(group, resources...)
	for i := range out {
		out[i].Creates = true
	}
	return out
}

// apiKeyAreas is everything a key can be given. What is not here a key never
// reaches: people's access and sign-ins, settings, apps and automations, other
// keys and webhooks, pay, gift card codes, and what staff write to each other.
// TestAPIKeyAreasDecideOnEveryRecord asks for a decision on each new record.
var apiKeyAreas = slices.Concat(
	writesArea(apiGroupStock, "product", "productvariant", "category", "brand", "productattribute", "unitofmeasure",
		"pricelist", "productwarehousesetting", "stockadjustment", "stocktransfer", "batch"),
	[]APIKeyArea{{Resource: "goodsreceipt", Group: apiGroupStock, Receives: true}},
	readsArea(apiGroupStock, "posmodifiergroup", "posmodifieroption", "stocklevel", "stockmovement",
		"stockcount", "stockcountitem", "stocktransferitem", "stockreservation", "serialnumber",
		"landedcost", "pricehistory", "warehouse"),
	writesArea(apiGroupBuying, "vendor", "vendoritem"),
	addsArea(apiGroupBuying, "purchaseorder", "purchaserequest", "rfq", "vendorquotation"),
	readsArea(apiGroupBuying, "vendorcontracts"),
	addsArea(apiGroupSelling, "sale", "salesorder", "quotation"),
	writesArea(apiGroupSelling, "coupon"),
	readsArea(apiGroupSelling, "saleitem", "return", "receipt", "salesdelivery", "recurringinvoice", "promotion", "couponredemption",
		"rmarequests", "rmaitems", "b2bcontracts", "b2btiers", "register", "cashiersession", "cashmovement", "endofdayreport"),
	writesArea(apiGroupCustomers, "customer", "customergroup", "customerinteraction", "customerenquiry"),
	readsArea(apiGroupCustomers, "customersegment", "customertransaction", "loyaltyaccounts", "loyaltyledgers", "loyaltyprogram",
		"loyaltyreward", "members", "membershiptiers", "customersubscriptions", "subscriptionplan"),
	writesArea(apiGroupService, "appointments", "reservations", "supportcases", "tickets", "task"),
	readsArea(apiGroupService, "bookingservices", "tablelayouts", "events", "eventsessions", "tickettypes",
		"issuedtickets", "ticketcomments", "supportarticles", "project"),
	addsArea(apiGroupMoney, "invoice", "payment", "expense"),
	writesArea(apiGroupMoney, "exchangerate"),
	readsArea(apiGroupMoney, "account", "journalentry", "transactionledger", "budget", "budgetline", "costcenter", "currency",
		"fiscalperiod", "fixedasset", "assetcategories", "depreciationentries", "depreciationschedules", "fundtransfer",
		"openingbalance", "taxentries", "taxpayment", "taxreport", "taxrule", "taxzones", "withholdingtype", "report"),
	addsArea(apiGroupPeople, "jobapplications"),
	readsArea(apiGroupPeople, "employee", "department", "leaverequest", "leavetype", "leavebalance", "companyholiday",
		"schedules", "shifts", "timelog", "timesheets", "timesheetentries", "jobpostings", "trainingcourses", "trainingenrollments"),
)

// APIKeyAreas lists what a key can be given one by one.
func APIKeyAreas() []APIKeyArea { return slices.Clone(apiKeyAreas) }

// APIKeyAreaOf finds an area by its resource.
func APIKeyAreaOf(resource string) (APIKeyArea, bool) {
	i := slices.IndexFunc(apiKeyAreas, func(a APIKeyArea) bool { return a.Resource == resource })
	if i < 0 {
		return APIKeyArea{}, false
	}
	return apiKeyAreas[i], true
}

// keyReads reports whether the caller is an API key given resource on its own.
// It then reads all of them: its creator could (AreaBeyondCreator).
func keyReads(ctx context.Context, scope tenant.Scope, resource string) bool {
	return scope.Role == "api_key" && slices.Contains(apiKeyScopesFromContext(ctx), "read:"+resource)
}

// AreaBeyondCreator says why a key the caller makes may not have an area's
// permissions on its own, "" when it may. A key has no role to hold it to a
// branch, to the caller's own records or away from a field, so it is given only
// to somebody who is held to nothing.
func AreaBeyondCreator(ctx context.Context, permissions [][2]string) string {
	scope := tenant.FromContext(ctx)
	writes := false
	for _, p := range permissions {
		resource, action := p[0], p[1]
		writes = writes || action != string(ActionView)
		rule := callerRowRule(plugincaps.WithRecordAction(ctx, action), scope, scopedEntityFor(resource))
		_, limited := BranchLimit(ctx, resource, NormalizeAction(action))
		if (!rule.every && !rule.company) || limited || plugincaps.PartOfCompany(DataScopeType(ctx, resource)) {
			return "your role covers only some of these records, and a key would cover all of them"
		}
	}
	if len(HiddenFields(ctx)) > 0 {
		return "your role hides some details from you, and a key would show them"
	}
	if writes && len(ReadOnlyFields(ctx)) > 0 {
		return "there are details your role does not let you change, and a key would change them"
	}
	return ""
}

func apiKeyAreaPermissions() map[string]map[Action]bool {
	out := make(map[string]map[Action]bool, len(apiKeyAreas))
	for _, a := range apiKeyAreas {
		for _, p := range slices.Concat(a.Permissions(false), a.Permissions(true)) {
			if out[p[0]] == nil {
				out[p[0]] = map[Action]bool{}
			}
			out[p[0]][Action(p[1])] = true
		}
	}
	return out
}
