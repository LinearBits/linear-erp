package catalog

import "encoding/json"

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
	// Hook is set for a rule on a record or an action.
	Hook *Hook `json:"hook,omitempty"`
}

// LogicCatalog returns platform logic definitions available to tenants.
func LogicCatalog() []Entry {
	base := []Entry{
		{
			Key:            "pricing.resolve",
			Title:          "Pricing resolution",
			Description:    "Resolve unit price from the catalog, price lists, and quantity breaks, at the till and on quotations, orders and invoices.",
			Module:         "sales",
			Kind:           "logic",
			Representation: "hybrid",
			InputSchema:    pricingResolveInputSchema,
			OutputSchema:   pricingResolveOutputSchema,
		},
		{
			Key:            "promotions.stack_policy",
			Title:          "Promotion stack policy",
			Description:    "Decide whether multiple promotions may stack on a cart.",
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
			Module:         "sales",
			Kind:           "logic",
			Representation: "hybrid",
			InputSchema:    loyaltyCalculateInputSchema,
			OutputSchema:   loyaltyCalculateOutputSchema,
		},
		{
			Key:            "loyalty.validate_redemption",
			Title:          "Loyalty redemption validation",
			Description:    "Validate loyalty point redemption against balance, minimums, and tier rules.",
			Module:         "sales",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    loyaltyValidateRedemptionInputSchema,
			OutputSchema:   loyaltyValidateRedemptionOutputSchema,
		},
		{
			Key:            "sales.credit_check",
			Title:          "Sales credit check",
			Description:    "Approve or reject on-account orders against customer credit limits.",
			Module:         "sales",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    salesCreditCheckInputSchema,
			OutputSchema:   salesCreditCheckOutputSchema,
		},
		{
			Key:            "promotions.apply",
			Title:          "Promotion apply",
			Description:    "Match cart promotions, apply stack policy, and cap discounts by channel and customer group.",
			Module:         "sales",
			Kind:           "logic",
			Representation: "hybrid",
			InputSchema:    promotionsApplyInputSchema,
			OutputSchema:   promotionsApplyOutputSchema,
		},
		{
			Key:            "pos.checkout.validate",
			Title:          "POS checkout validation",
			Description:    "Validate cart, payment, and customer requirements before completing a POS sale.",
			Module:         "pos",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    posCheckoutValidateInputSchema,
			OutputSchema:   posCheckoutValidateOutputSchema,
		},
		{
			Key:            "pos.return.policy",
			Title:          "POS return policy",
			Description:    "Allow or block returns and resolve restocking fees by sale age and reason.",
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
			Module:         "system",
			Kind:           "process",
			Representation: "process",
			InputSchema:    approvalRouteInputSchema,
			OutputSchema:   approvalRouteOutputSchema,
		},
		{
			Key:            "pos.session.open",
			Title:          "POS session open policy",
			Description:    "Allow or block register session opens. The supervisor limit for large opening floats is set in Settings → POS.",
			Module:         "pos",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    posSessionOpenInputSchema,
			OutputSchema:   posSessionOpenOutputSchema,
		},
		{
			Key:            "pos.session.close",
			Title:          "POS session close policy",
			Description:    "Resolve recount requirements when closing a register session, against the till-close limits set in Settings → POS.",
			Module:         "pos",
			Kind:           "logic",
			Representation: "hybrid",
			InputSchema:    posSessionCloseInputSchema,
			OutputSchema:   posSessionCloseOutputSchema,
		},
		{
			Key:            "pos.overring.policy",
			Title:          "POS overring policy",
			Description:    "Require manager PIN for high-value voids, price overrides, and discounts by cashier role.",
			Module:         "pos",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    posOverringPolicyInputSchema,
			OutputSchema:   posOverringPolicyOutputSchema,
		},
		{
			Key:            "sales.discount_approval",
			Title:          "Sales discount approval",
			Description:    "Require manager approval for discounts at the till and on orders by role, discount percent, and sale total.",
			Module:         "sales",
			Kind:           "logic",
			Representation: "table",
			InputSchema:    salesDiscountApprovalInputSchema,
			OutputSchema:   salesDiscountApprovalOutputSchema,
		},
	}
	return append(base, ExtendedLogicCatalog()...)
}

// EntryByKey returns a catalog entry or nil.
func EntryByKey(key string) *Entry {
	for _, e := range LogicCatalog() {
		if e.Key == key {
			copy := e
			return &copy
		}
	}
	return nil
}
