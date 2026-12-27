package catalog

import (
	"encoding/json"
	"slices"
	"sync"
)

// Entry describes a built-in or tenant logic domain.
type Entry struct {
	Key            string `json:"key"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Module         string `json:"module"`
	Kind           string `json:"kind"`
	Representation string `json:"representation"`
	Status         string `json:"status,omitempty"`
	Source         string `json:"source,omitempty"`
	// Published reports, for a rule the company overrides (Source is the
	// company), that a company revision is live; for an inherited rule, that
	// a template exists.
	Published bool `json:"published"`
	// HasUnpublishedChanges is the field of the same name on the rule's
	// bundle: what the editor shows differs from the company revision
	// production runs, or is a company draft that was never published.
	HasUnpublishedChanges bool            `json:"hasUnpublishedChanges,omitempty"`
	Tags                  []string        `json:"tags,omitempty"`
	InputSchema           json.RawMessage `json:"inputSchema,omitempty"`
	OutputSchema          json.RawMessage `json:"outputSchema,omitempty"`
	// TableInputSchema and TableOutputSchema say what the decision table of the
	// rule reads and answers. They are the schemas of the rule itself unless
	// other steps stand around its table (table_schemas.go).
	TableInputSchema  json.RawMessage `json:"tableInputSchema,omitempty"`
	TableOutputSchema json.RawMessage `json:"tableOutputSchema,omitempty"`
	// Hook says when the rule is asked and, for one on a record or an action,
	// where it stands.
	Hook *Hook `json:"hook,omitempty"`
	// Example marks a rule whose standard version decides nothing: the ERP acts
	// on this rule once the company or its workspace has published its own.
	Example bool `json:"example,omitempty"`
	// Switch is the company's switch of the rule, nil for a rule without one.
	Switch *Switch `json:"switch,omitempty"`
	// Records are the inputs that hold the record a decision is about, the first
	// one that is filled in. A rule that is asked for every line of a cart has
	// none: it would bury what else was decided about the record.
	Records []RecordInput `json:"-"`
}

// Switch is a company switch that turns a rule on and off. One nobody set lets
// the company's own rule count and keeps only the standard version out; one
// somebody set decides.
type Switch struct {
	// Flag is the name setWorkflowRuleSwitches takes it by.
	Flag string `json:"flag"`
	On   bool   `json:"on"`
	Set  bool   `json:"set"`
}

// LogicCatalog returns platform logic definitions available to tenants.
func LogicCatalog() []Entry { return slices.Clone(builtInRules()) }

// builtInRules is built once: every evaluation looks its rule up here, and the
// schemas are long.
var builtInRules = sync.OnceValue(func() []Entry {
	base := []Entry{
		{
			Key:            "pricing.resolve",
			Title:          "Pricing resolution",
			Description:    "What one unit costs, by the product, the quantity, who buys and where. The built-in version is an example: only your own sets prices. Without it the product's price, your price lists and the customer's discounts decide.",
			Hook:           &Hook{When: "When an item is priced: at the till, on the online page, and on a quotation, an order or an invoice"},
			Example:        true,
			Module:         "sales",
			Kind:           "logic",
			Representation: "hybrid",
			InputSchema:    pricingResolveInputSchema,
			OutputSchema:   pricingResolveOutputSchema,
		},
		{
			Key:            "promotions.stack_policy",
			Title:          "Promotion stack policy",
			Description:    "Whether a cart gets every promotion it qualifies for, or only the one that takes off the most.",
			Hook:           &Hook{When: "When a cart qualifies for two or more promotions"},
			Module:         "sales",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    promotionsStackPolicyInputSchema,
			OutputSchema:   promotionsStackPolicyOutputSchema,
		},
		{
			Key:            "loyalty.calculate",
			Title:          "Loyalty points calculation",
			Description:    "How many points a purchase earns, and the loyalty tier it puts the customer on: for every sale and every paid invoice. While this rule is off, the rate of your loyalty program and the usual multiplier of the tier decide.",
			Hook:           &Hook{When: "When a customer in your loyalty program completes a purchase or pays an invoice"},
			Module:         "sales",
			Kind:           "logic",
			Representation: "hybrid",
			InputSchema:    loyaltyCalculateInputSchema,
			OutputSchema:   loyaltyCalculateOutputSchema,
		},
		{
			Key:            "loyalty.validate_redemption",
			Title:          "Loyalty redemption validation",
			Description:    "Whether a customer may spend points, by how many, how many they have and their tier. Nobody spends more points than they have, whatever the rule says.",
			Hook:           &Hook{When: "When a customer pays for a sale with points, and when points are taken off their account by hand"},
			Module:         "sales",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    loyaltyValidateRedemptionInputSchema,
			OutputSchema:   loyaltyValidateRedemptionOutputSchema,
		},
		{
			Key:            "sales.credit_check",
			Title:          "Sales credit check",
			Description:    "Whether a customer may owe you more, by their credit limit, what they owe and how late they pay. Without your own version the credit limit decides, and invoices follow Settings, Sales & CRM.",
			Hook:           &Hook{When: "When a sale goes on the customer's account, when an order is confirmed, and with your own version when an invoice is issued that comes from neither an order nor a subscription"},
			Module:         "sales",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    salesCreditCheckInputSchema,
			OutputSchema:   salesCreditCheckOutputSchema,
		},
		{
			Key:            "promotions.apply",
			Title:          "Promotion apply",
			Description:    "How much the promotions of a cart may take off together, and whether they count by themselves or only with their coupon code.",
			Hook:           &Hook{When: "When the promotions of a cart are worked out, at the till and on the online page"},
			Module:         "sales",
			Kind:           "logic",
			Representation: "hybrid",
			InputSchema:    promotionsApplyInputSchema,
			OutputSchema:   promotionsApplyOutputSchema,
		},
		{
			Key:            "pos.checkout.validate",
			Title:          "POS checkout validation",
			Description:    "Whether a sale may be completed, by what is in the cart, how it is paid and who buys. When it cannot run or no row matches, the sale goes through, unless the cash is short or an account sale names no customer.",
			Hook:           &Hook{When: "When a sale is completed at the till, before anything of it is saved, and with your own version already when the cashier picks how it is paid"},
			Module:         "pos",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    posCheckoutValidateInputSchema,
			OutputSchema:   posCheckoutValidateOutputSchema,
		},
		{
			Key:            "pos.return.policy",
			Title:          "POS return policy",
			Description:    "Whether goods of a sale may come back, and the restocking fee, by the age of the sale, the reason and the value. The return window and the fee of Settings → POS are what it goes by, and what counts when it cannot run or no row matches.",
			Hook:           &Hook{When: "When goods of a sale are returned or exchanged, and when the till shows what a return would give back"},
			Module:         "pos",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    posReturnPolicyInputSchema,
			OutputSchema:   posReturnPolicyOutputSchema,
		},
		{
			Key:            "approval.route",
			Title:          "Approval routing",
			Description:    "Who approves a record when no approval chain covers it, by what it is, its amount and who asks. Timesheets, leave, stock counts, journals, budgets, supplier bills, payments and refunds follow it once your own version names them.",
			Hook:           &Hook{When: "When a record is sent for approval and no approval chain covers it"},
			Module:         "system",
			Kind:           "process",
			Representation: "process",
			InputSchema:    approvalRouteInputSchema,
			OutputSchema:   approvalRouteOutputSchema,
		},
		{
			Key:            "pos.session.open",
			Title:          "POS session open policy",
			Description:    "Whether a cashier may open a register, and when a manager has to approve it. The supervisor limit for large opening floats is set in Settings → POS and counts as well. When the rule cannot run or no row matches, only that limit counts.",
			Hook:           &Hook{When: "When a cashier opens a register, and with your own version when they open a closed one again"},
			Module:         "pos",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    posSessionOpenInputSchema,
			OutputSchema:   posSessionOpenOutputSchema,
		},
		{
			Key:            "pos.session.close",
			Title:          "POS session close policy",
			Description:    "What happens when the counted cash of a register differs from what should be there: it closes, is counted again, or somebody else approves it. The limits of Settings → POS count as well. When the rule cannot run or no row matches, only those limits count.",
			Hook:           &Hook{When: "When a register is closed"},
			Module:         "pos",
			Kind:           "logic",
			Representation: "hybrid",
			InputSchema:    posSessionCloseInputSchema,
			OutputSchema:   posSessionCloseOutputSchema,
		},
		{
			Key:            "pos.overring.policy",
			Title:          "POS overring policy",
			Description:    "When somebody else has to approve a voided sale, a price typed at the till or a discount given by hand, by its amount and the cashier's role. Without your own version it is asked about voids, and about new prices once Settings → POS has a limit for them; a discount keeps to the limit of the role. When it cannot run or no row matches, the limits of Settings → POS count.",
			Hook:           &Hook{When: "When a sale is voided or a line removed at the till, when a sale with a lowered price is completed once Settings → POS has a limit for it, and with your own version for every lowered price and discount given by hand"},
			Module:         "pos",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    posOverringPolicyInputSchema,
			OutputSchema:   posOverringPolicyOutputSchema,
		},
		{
			Key:            "sales.discount_approval",
			Title:          "Sales discount approval",
			Description:    "When somebody else has to approve a discount given by hand, by its size, the role of who gives it and the total. Without your own version it is asked only about a discount above that person's limit.",
			Hook:           &Hook{When: "When somebody gives a discount above their own limit on a sale or an order, and with your own version for every discount given by hand, on invoices too"},
			Module:         "sales",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    salesDiscountApprovalInputSchema,
			OutputSchema:   salesDiscountApprovalOutputSchema,
		},
	}
	entries := append(base, ExtendedLogicCatalog()...)
	for i := range entries {
		entries[i].setTableSchemas()
		entries[i].Records = recordInputs[entries[i].Key]
	}
	return entries
})

// EntryByKey returns a catalog entry or nil.
func EntryByKey(key string) *Entry {
	for _, e := range builtInRules() {
		if e.Key == key {
			copy := e
			return &copy
		}
	}
	return nil
}
