package lifecycle

import "strings"

// stepWords say what a step of a rule does, for the people whose rule it is.
type stepWords struct {
	title, what string
	// without is what happens once a company leaves the step out. A step that
	// has no such words cannot be left out: needed says why.
	without, needed string
}

const (
	stepInput  = "logic-input"
	stepOutput = "logic-output"
	stepTable  = "decision-table"
	stepWait   = "logic-wait-signal"

	tableTitle  = "The table"
	tableNeeded = "without it the rule decides nothing"
	rowsNeeded  = "without it none of your rows count"
	inputNeeded = "without it the rule is told nothing"
	outNeeded   = "without it nobody gets the rule's answer"
	throughRows = "Goes through the rows from the top. The first one that fits "
)

// ruleSteps are the steps the ERP's own version of a rule runs, by rule and
// type of step.
var ruleSteps = map[string]map[string]stepWords{
	"pricing.resolve": {
		stepInput: {title: "What is priced", what: "The product and its variant, the quantity, who buys and where", needed: inputNeeded},
		"pricing-get-product-base": {
			title: "Product price", what: "Takes the price and the cost price of the product",
			needed: "without it there is no price to start from",
		},
		"pricing-resolve-variant": {
			title: "Variant price", what: "Takes the price of the variant instead, when the variant has one of its own",
			without: "A variant costs what its product costs, unless a price list says otherwise",
		},
		"pricing-apply-price-list": {
			title: "Price list", what: "Takes the price of the price list that counts for this sale instead, when that has one for the product",
			without: "Price lists do not count: the table starts from the price of the product or its variant",
		},
		stepTable: {title: tableTitle, what: throughRows + "says what the item costs. When none does, the price so far stays", needed: rowsNeeded},
		"pricing-apply-customer-discount": {
			title:   "Customer's discount",
			what:    "Takes off what the customer always gets: the discount of their trade tier, else of their membership, else of their group. A price the table makes final stays as it is",
			without: "Everybody pays the price of the table, also a customer who always gets a discount",
		},
		"pricing-min-price-guard": {
			title: "Final price", what: "Works out what one unit and the whole line cost, rounded to the company's currency",
			needed: "without it the rule answers no price",
		},
		stepOutput: {title: "The price", what: "The line is sold at it", needed: outNeeded},
	},
	"promotions.apply": {
		stepInput: {title: "The cart", what: "What is in the cart, what it comes to, who buys and the coupon codes", needed: inputNeeded},
		"promotions-evaluate-cart": {
			title: "Promotions that fit", what: "Finds the promotions the cart qualifies for when the rule is tried out. In a sale they are found before the rule is asked",
			needed: "without it there is nothing to hold to a limit when the rule is tried out",
		},
		stepTable: {title: tableTitle, what: throughRows + "says how much the promotions may take off together, and whether they need their code", needed: rowsNeeded},
		"promotions-finalize": {
			title: "Limit on discounts", what: "Holds what the promotions take off to the limit of the table, or to half of the cart when that names none",
			needed: "without it the promotions are not held to the limit",
		},
		stepOutput: {title: "What comes off", what: "The cart gets the promotions within the limit", needed: outNeeded},
	},
	"loyalty.calculate": {
		stepInput: {title: "The purchase", what: "Who bought, for how much and where", needed: inputNeeded},
		"loyalty-resolve-context": {
			title: "Customer's tier", what: "Looks up the loyalty tier of the customer and the points your program gives per unit of money",
			needed: "without it the table does not know the customer's tier, and the points of your program do not count",
		},
		stepTable: {title: tableTitle, what: throughRows + "says what the points are multiplied by, or how many there are", needed: rowsNeeded},
		"loyalty-finalize": {
			title: "Points worked out", what: "Takes the number of points the table gives, or multiplies the amount by the rate of your program and by the multiplier",
			needed: "without it the rule answers no points",
		},
		stepOutput: {title: "The points", what: "The customer's account gets them, and the customer the loyalty tier", needed: outNeeded},
	},
	"pos.session.close": {
		stepInput:  {title: "The count", what: "The cash that was counted, the cash that should be there and who closes the register", needed: inputNeeded},
		stepTable:  {title: tableTitle, what: throughRows + "says whether the register closes, is counted again or needs somebody else", needed: tableNeeded},
		stepOutput: {title: "What happens", what: "The register closes, is counted again, or waits for somebody else to approve it", needed: outNeeded},
	},
	"pricing.min_price_guard": {
		stepInput:  {title: "The line", what: "The product, what one unit sells for and its minimum price", needed: inputNeeded},
		stepTable:  {title: tableTitle, what: throughRows + "says whether the price is allowed, and what the lowest price is", needed: tableNeeded},
		stepOutput: {title: "The lowest price", what: "Below it a sale or an order waits for somebody else to approve it", needed: outNeeded},
	},
	"approval.route": {
		stepInput: {title: "The record", what: "What is sent for approval, what it comes to and who sends it", needed: inputNeeded},
		stepTable: {title: tableTitle, what: throughRows + "says who approves the record, or that nobody has to", needed: tableNeeded},
		stepWait: {
			title: "Wait for the decision", what: "Keeps this run of the rule open until somebody has approved or refused the record. One that nobody has to approve goes on at once",
			without: "The approver is asked all the same. Only the run of the rule ends at once, and does not show what was decided",
		},
		stepOutput: {title: "The approver", what: "Finds the record in the Approvals inbox", needed: outNeeded},
	},
}

// addedSteps are the steps a company may have put into a rule itself.
var addedSteps = map[string]stepWords{
	"cel-expression": {title: "Calculation", what: "Works out a value with a formula of your own"},
	stepWait:         {title: "Wait for a decision", what: "Keeps this run of the rule open until somebody has decided"},
	"pricing-apply-qty-break": {
		title: "Quantity break", what: "Takes the price your price list has for this quantity, when it is lower",
		without: "The quantity breaks of your price lists do not count",
	},
	"conditional-fork": {title: "Two ways", what: "Goes one way or the other, by a condition of your own"},
	"switch-fork":      {title: "Several ways", what: "Goes one of several ways, by a condition of your own"},
	"conditional-join": {title: "Ways meet", what: "Goes on from the way that was taken"},
	"switch-join":      {title: "Ways meet", what: "Goes on from the way that was taken"},
}

// WorksOutItsAnswer reports that the steps after the table of a rule make its
// answer, also when no row of the table fits.
func WorksOutItsAnswer(logicKey string) bool {
	switch logicKey {
	case "pricing.resolve", "promotions.apply", "loyalty.calculate":
		return true
	default:
		return false
	}
}

// StepTitle is what people call a step of a rule.
func StepTitle(logicKey, stepType, name string) string {
	words, _ := wordsFor(logicKey, stepType, name)
	return words.title
}

// wordsFor are the words of a step of a rule. standard tells a step of the
// ERP's own version from one the company added.
func wordsFor(logicKey, stepType, name string) (words stepWords, standard bool) {
	if words, standard = ruleSteps[logicKey][stepType]; standard {
		return words, true
	}
	if words, known := addedSteps[strings.TrimPrefix(stepType, "logic:")]; known {
		return words, false
	}
	if name = strings.TrimSpace(name); name == "" {
		name = "Step"
	}
	return stepWords{title: name, what: "A step of your own"}, false
}
