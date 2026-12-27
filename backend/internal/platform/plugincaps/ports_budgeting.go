package plugincaps

import (
	"context"
	"time"
)

const CapBudgeting = "finance.budgeting"

// Budget enforcement modes (companies.settings.budget_enforcement).
const (
	// BudgetEnforcementWarn lets an over-budget document through with warnings.
	BudgetEnforcementWarn = "warn"
	// BudgetEnforcementBlock rejects an over-budget document.
	BudgetEnforcementBlock = "block"
)

// Budget check document types.
const (
	BudgetDocPurchaseOrder   = "purchase_order"
	BudgetDocPurchaseInvoice = "purchase_invoice"
	BudgetDocExpense         = "expense"
)

// BudgetCheckRequest describes a document about to commit spend.
type BudgetCheckRequest struct {
	TenantID     string
	CompanyID    string
	DocumentType string
	// DocumentID is left out of the committed spend: its Amount is the spend
	// being checked.
	DocumentID string
	// AccountID is the account the spend is charged to. Empty: the account
	// AccountSymbol names, else the account the document type is booked to by
	// default.
	AccountID string
	// AccountSymbol is the symbolic inventory account the spend is booked to
	// (InventoryAccount, RawMaterialsInventoryAccount,
	// FinishedGoodsInventoryAccount), resolved against the company chart.
	AccountSymbol string
	// Date selects the budget lines whose period covers the document.
	Date time.Time
	// Amount is the document's net amount in the company base currency.
	Amount float64
	// MayWait says that the caller can leave the document waiting: when the
	// company's rule wants an approval the caller of ctx may not give, the
	// result says so (NeedsApproval) and the check does not refuse.
	MayWait bool
	// Approved says that the approval the company's rule may want was given
	// already, by somebody who was asked for it.
	Approved bool
}

// BudgetCheckResult is the outcome of a budget check. Checked is false when no
// budget line covers the account and date.
type BudgetCheckResult struct {
	Mode       string   `json:"mode"`
	Checked    bool     `json:"checked"`
	OverBudget bool     `json:"over_budget"`
	Warnings   []string `json:"warnings,omitempty"`
	// NeedsApproval is set when somebody who may approve budgets
	// (budget:approve) has to let the document go on, and the caller may not.
	NeedsApproval bool `json:"needs_approval,omitempty"`
}

// BudgetLineReport is a budget line reported in budget vs actual: an approved
// or locked line of an approved or closed budget.
type BudgetLineReport struct {
	ID           string
	Name         string
	Status       string
	BudgetID     string
	BudgetName   string
	BudgetStatus string
	AccountID    string
	AccountCode  string
	AccountName  string
	AccountType  string
	// Amount is in the company base currency.
	Amount      float64
	PeriodStart time.Time
	PeriodEnd   time.Time
	// Actual is the posted ledger on the account over the line's period, in
	// the account's natural direction; Encumbered the approved purchase
	// orders not yet received (inventory accounts). CheckBudget enforces
	// Actual + Encumbered + the document against Amount.
	Actual     float64
	Encumbered float64
}

// BudgetingPort defines the contract for budget enforcement and reporting.
type BudgetingPort interface {
	// CheckBudget compares the spend on each budget line covering the
	// document (the posted ledger on the line's account within its period,
	// plus approved purchase orders not yet received for an inventory
	// account) plus the document's amount against the line. Over budget returns
	// warnings, or a validation error when the company enforces "block". The
	// company's budgeting.overage_policy rule decides instead when it has one
	// of its own: it may also want an approval. A caller who may approve budgets
	// gives it by going on, and a company administrator by having sent the
	// document for approval or approved it at an earlier stage. Must run inside
	// the caller's transaction for a refusal to be race-free.
	CheckBudget(ctx context.Context, req BudgetCheckRequest) (BudgetCheckResult, error)
	// BudgetLinesForYear lists the lines budget vs actual reports for the
	// budgets of fiscalYear: the lines CheckBudget enforces (approved or
	// locked, of an approved budget) plus those of closed budgets.
	BudgetLinesForYear(ctx context.Context, tenantID, companyID string, fiscalYear int) ([]BudgetLineReport, error)
}
