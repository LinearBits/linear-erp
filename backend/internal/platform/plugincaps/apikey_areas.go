package plugincaps

import (
	"context"
	"slices"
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
		return [][2]string{{a.Resource, ActionView}}
	}
	var out [][2]string
	if a.Creates {
		out = append(out, [2]string{a.Resource, ActionCreate})
	}
	if a.Edits {
		out = append(out, [2]string{a.Resource, ActionEdit})
	}
	if a.Receives {
		out = append(out, [2]string{"purchaseorder", ActionReceive})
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

// APIKeyAreaChecker is an optional extension of AuthorizationPort that checks
// whether the caller's role reaches every record and field an API key area
// would open.
type APIKeyAreaChecker interface {
	AreaBeyondCreator(ctx context.Context, permissions [][2]string) string
}

// AreaBeyondCreator reports why a key the caller creates may not hold
// permissions on its own, "" when it may. Fails closed when port is nil or
// does not implement APIKeyAreaChecker.
func AreaBeyondCreator(ctx context.Context, port AuthorizationPort, permissions [][2]string) string {
	checker, ok := port.(APIKeyAreaChecker)
	if !ok || checker == nil {
		return "your role scope cannot be verified for a company-wide key"
	}
	return checker.AreaBeyondCreator(ctx, permissions)
}
