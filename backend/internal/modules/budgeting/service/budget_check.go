package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// budgetWarningRatio is the share of a line's amount at which a document
// raises budget.warning; going over the line raises budget.exceeded.
const budgetWarningRatio = 0.8

// budgetAlert is a budget event raised by a checked document: a line crossed
// its warning share, or went over.
type budgetAlert struct {
	Type      events.Type
	Line      budgetLine
	Committed float64
	Amount    float64
}

// budgetLine is a budget line in force for an account and date.
type budgetLine struct {
	ID          string
	BudgetID    string
	Name        string
	Amount      float64
	PeriodStart time.Time
	PeriodEnd   time.Time
}

// defaultBudgetAccounts are the accounts documents are charged to when they
// carry no account of their own, from the posting profile finance posts
// with: goods on purchase orders go to inventory; bills for goods or
// services not received into stock, and approved expenses, to general
// expense.
type defaultBudgetAccounts struct {
	Inventory     string
	RawMaterials  string
	FinishedGoods string
	Expense       string
}

// inventorySymbols pairs the inventory accounts of the chart with the
// symbolic account (plugincaps.InventoryAccounts) goods are carried in.
func (d defaultBudgetAccounts) inventorySymbols() map[string]string {
	return map[string]string{
		plugincaps.InventoryAccount:              d.Inventory,
		plugincaps.RawMaterialsInventoryAccount:  d.RawMaterials,
		plugincaps.FinishedGoodsInventoryAccount: d.FinishedGoods,
	}
}

// inventoryClass is the symbolic inventory account accountID is, or "".
func (d defaultBudgetAccounts) inventoryClass(accountID string) string {
	for symbol, id := range d.inventorySymbols() {
		if id != "" && id == accountID {
			return symbol
		}
	}
	return ""
}

type spendScope struct {
	TenantID, CompanyID string
	Start, End          *time.Time
	// ExcludeType/ExcludeID are the document being checked (a
	// plugincaps.BudgetDoc* type): its own journal or order is left out.
	ExcludeType string
	ExcludeID   string
	// InventoryClass limits purchase orders to the lines whose products are
	// carried in this inventory account (see inventoryClassSQL).
	InventoryClass string
}

// excludedJournalRef is the journal reference of the document being checked:
// a bill's journal references its invoice, an expense's accrual the expense.
func (s spendScope) excludedJournalRef() (string, string) {
	switch s.ExcludeType {
	case plugincaps.BudgetDocPurchaseInvoice:
		return "invoice", s.ExcludeID
	case plugincaps.BudgetDocExpense:
		return "expense", s.ExcludeID
	}
	return "", ""
}

type budgetStore interface {
	EnforcementSettings(ctx context.Context, tenantID, companyID string) (mode, currency string, err error)
	DefaultAccounts(ctx context.Context, tenantID, companyID string) (defaultBudgetAccounts, error)
	// LinesInForce returns the approved or locked lines of approved budgets
	// for the account whose period covers date. With lock set, documents checked
	// at the same moment take turns.
	LinesInForce(ctx context.Context, tenantID, companyID, accountID string, date time.Time, lock bool) ([]budgetLine, error)
	// LinesForYear returns the approved or locked lines of the approved or
	// closed budgets of fiscalYear, including their posted ledger spend.
	LinesForYear(ctx context.Context, tenantID, companyID string, fiscalYear int) ([]plugincaps.BudgetLineReport, error)
	// LedgerSpend is the posted ledger on the account in the period.
	LedgerSpend(ctx context.Context, s spendScope, accountID string) (float64, error)
	// OpenPurchaseOrders is the value of approved purchase orders in the
	// period not yet received (so not yet in the ledger).
	OpenPurchaseOrders(ctx context.Context, s spendScope) (float64, error)
}

// CheckBudget implements plugincaps.BudgetingPort. Defaults: enforcement is
// "warn" unless the company set settings.budget_enforcement = "block"; only
// approved or locked lines of an approved budget are enforced; amounts are
// compared in the company base currency. Where the company's rule wants an
// approval, somebody who may approve budgets gives it by carrying on.
func (s *Service) CheckBudget(ctx context.Context, req plugincaps.BudgetCheckRequest) (plugincaps.BudgetCheckResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.CheckBudget")
	defer span.End()
	tenant.BackfillScope(ctx, &req.TenantID, &req.CompanyID)
	var alerts []budgetAlert
	res, err := checkBudget(ctx, s.store, req, func(a budgetAlert) { alerts = append(alerts, a) })
	if err != nil {
		return res, err
	}
	if res.NeedsApproval {
		given, err := s.budgetApprovalGiven(ctx, req)
		if err != nil {
			return res, err
		}
		res.NeedsApproval = !given
	}
	if res.NeedsApproval {
		if req.MayWait {
			return res, nil
		}
		return res, logicinvoke.Refused(ctx, budgetingOveragePolicyLogicKey, apperr.Validation(strings.Join(res.Warnings, "; ")+
			". Somebody who may approve budgets, such as a company administrator, has to do this"))
	}
	for _, a := range alerts {
		s.publishBudgetAlert(ctx, req, a)
	}
	return res, nil
}

// budgetRequests names the approval requests of the documents checked.
var budgetRequests = map[string]string{
	plugincaps.BudgetDocPurchaseOrder:   approvalchain.RecordPurchaseOrder,
	plugincaps.BudgetDocPurchaseInvoice: approvalchain.RecordSupplierBill,
	plugincaps.BudgetDocExpense:         approvalchain.RecordExpense,
}

// budgetApprovalGiven reports whether somebody who may approve budgets lets
// the document go on: the caller, or a company administrator who sent it for
// approval or approved it at an earlier stage. The last approver then needs no
// say over budgets: nobody decides what they sent themselves, so an owner whose
// orders a supervisor approves could otherwise never go past a budget.
func (s *Service) budgetApprovalGiven(ctx context.Context, req plugincaps.BudgetCheckRequest) (bool, error) {
	if req.Approved || s.mayApproveBudgets(ctx) {
		return true, nil
	}
	record := budgetRequests[req.DocumentType]
	if record == "" || req.DocumentID == "" {
		return false, nil
	}
	request, err := route.LatestApprovalWorkflow(ctx, s.deps.CRUD, record, req.DocumentID)
	if err != nil {
		return false, fmt.Errorf("find the approval request: %w", err)
	}
	if request == nil || !strings.EqualFold(conv.AsString(request["status"]), approvalchain.StatusApproved) {
		return false, nil
	}
	people := []string{conv.AsString(request["created_by_id"])}
	for _, step := range approvalchain.History(request) {
		if conv.AsString(step[approvalchain.HistoryDecisionKey]) == approvalchain.StatusApproved {
			people = append(people, conv.AsString(step[approvalchain.HistoryUserKey]))
		}
	}
	for _, person := range people {
		if admin, err := approvalchain.UserSatisfiesRole(ctx, person, approvalchain.RoleCompanyAdmin); err != nil || admin {
			return admin, err
		}
	}
	return false, nil
}

// mayApproveBudgets reports whether the caller holds budget:approve. Work
// without a person behind it (a scheduled bill) does not.
func (s *Service) mayApproveBudgets(ctx context.Context) bool {
	authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	return authz.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "budget", string(plugincaps.ActionApprove)) == nil
}

// publishBudgetAlert records a budget event in the caller's transaction (the
// outbox), so a document that is rolled back raises nothing.
func (s *Service) publishBudgetAlert(ctx context.Context, req plugincaps.BudgetCheckRequest, a budgetAlert) {
	evt := events.Event{
		Type:      a.Type,
		TenantID:  req.TenantID,
		CompanyID: req.CompanyID,
		EntityID:  a.Line.BudgetID,
		Timestamp: time.Now().UTC(),
		DedupKey:  string(a.Type) + ":" + a.Line.ID + ":" + req.DocumentType + ":" + req.DocumentID,
		Payload: map[string]any{
			// The alert is about the budget (its record page lists the
			// workflows on budget.*); the line is named in the payload.
			"entity_type":    "Budget",
			"budget_id":      a.Line.BudgetID,
			"budget_line_id": a.Line.ID,
			"budget_line":    a.Line.Name,
			"budget_amount":  a.Line.Amount,
			"committed":      a.Committed,
			"amount":         a.Amount,
			"period_start":   a.Line.PeriodStart.Format(time.DateOnly),
			"period_end":     a.Line.PeriodEnd.Format(time.DateOnly),
			"document_type":  req.DocumentType,
			"document_id":    req.DocumentID,
		},
	}
	if a.Line.Amount > 0 {
		evt.Payload["utilization"] = (a.Committed + a.Amount) / a.Line.Amount
	}
	if err := s.deps.Outbox.Enqueue(ctx, evt); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "budgeting.alert_enqueue_failed", logging.ErrorAttr(err),
			slog.String("event_type", string(a.Type)), slog.String("budget_line_id", a.Line.ID))
	}
}

// BudgetLinesForYear implements plugincaps.BudgetingPort: each line with what
// its account used in its period, measured as CheckBudget measures it.
func (s *Service) BudgetLinesForYear(ctx context.Context, tenantID, companyID string, fiscalYear int) ([]plugincaps.BudgetLineReport, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.BudgetLinesForYear")
	defer span.End()
	store := s.store
	if tenantID == "" || companyID == "" {
		return nil, apperr.Validation("tenant and company are required")
	}
	lines, err := store.LinesForYear(ctx, tenantID, companyID, fiscalYear)
	if err != nil || len(lines) == 0 {
		return lines, err
	}
	defaults, err := store.DefaultAccounts(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	type commitmentPeriod struct{ class, start, end string }
	commitments := make(map[commitmentPeriod]float64)
	for i := range lines {
		l := &lines[i]
		class := defaults.inventoryClass(l.AccountID)
		if class == "" {
			continue
		}
		key := commitmentPeriod{class: class, start: l.PeriodStart.Format(time.DateOnly), end: l.PeriodEnd.Format(time.DateOnly)}
		value, found := commitments[key]
		if !found {
			value, err = store.OpenPurchaseOrders(ctx, spendScope{
				TenantID: tenantID, CompanyID: companyID, Start: &l.PeriodStart, End: &l.PeriodEnd, InventoryClass: class,
			})
			if err != nil {
				return nil, err
			}
			commitments[key] = value
		}
		l.Encumbered = value
	}
	return lines, nil
}

// checkBudget checks req against the lines in force, reporting each line the
// document takes past its warning share or over its amount to alert.
func checkBudget(ctx context.Context, store budgetStore, req plugincaps.BudgetCheckRequest, alert func(budgetAlert)) (plugincaps.BudgetCheckResult, error) {
	tenant.BackfillScope(ctx, &req.TenantID, &req.CompanyID)
	result := plugincaps.BudgetCheckResult{Mode: plugincaps.BudgetEnforcementWarn}
	if math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) {
		return result, apperr.Validation("budget amount must be finite")
	}
	if req.TenantID == "" || req.CompanyID == "" || req.Amount <= 0 {
		return result, nil
	}
	if req.Date.IsZero() {
		req.Date = time.Now()
	}
	mode, currency, err := store.EnforcementSettings(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return result, fmt.Errorf("read budget policy: %w", err)
	}
	result.Mode = normalizeEnforcementMode(mode)
	block := result.Mode == plugincaps.BudgetEnforcementBlock
	decimals := money.Decimals(currency)

	// A company that chose "block" fails closed when the check cannot run;
	// in "warn" mode the document goes through with a warning.
	fail := func(err error) (plugincaps.BudgetCheckResult, error) {
		if block {
			return result, fmt.Errorf("budget check: %w", err)
		}
		return budgetUnchecked(ctx, result, err), nil
	}

	defaults, err := store.DefaultAccounts(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return fail(err)
	}
	accountID := strings.TrimSpace(req.AccountID)
	if symbol := strings.TrimSpace(req.AccountSymbol); accountID == "" && symbol != "" {
		// A chart without the account has no budget line for it.
		if accountID = defaults.inventorySymbols()[symbol]; accountID == "" {
			return result, nil
		}
	}
	if accountID == "" {
		switch req.DocumentType {
		case plugincaps.BudgetDocPurchaseOrder:
			accountID = defaults.Inventory
		case plugincaps.BudgetDocExpense:
			accountID = defaults.Expense
		case plugincaps.BudgetDocPurchaseInvoice:
			accountID = defaults.Expense
		}
	}
	if accountID == "" {
		return result, nil
	}
	// A rule of the company's own can hold a document back too, so documents
	// checked at the same moment take turns under it as well.
	takesTurns := block || ownOverageRule(ctx)
	lines, err := store.LinesInForce(ctx, req.TenantID, req.CompanyID, accountID, req.Date, takesTurns)
	if err != nil {
		if takesTurns {
			// One that lost its turn is tried again from the start.
			return result, fmt.Errorf("budget check: %w", err)
		}
		return fail(err)
	}
	shouldBlock, ruledOut := false, false
	for _, line := range lines {
		result.Checked = true
		actual, encumbered, err := lineSpend(ctx, store, defaults, accountID, spendScope{
			TenantID: req.TenantID, CompanyID: req.CompanyID,
			Start: &line.PeriodStart, End: &line.PeriodEnd,
			ExcludeType: req.DocumentType, ExcludeID: req.DocumentID,
		})
		if err != nil {
			return fail(err)
		}
		committed := actual + encumbered
		policy := resolveBudgetOveragePolicy(ctx, req.DocumentType, line.Amount, committed, req.Amount, block)
		ruledOut = ruledOut || policy.own && policy.action == overageBlock
		msg, over := budgetLineOverrun(line, committed, req.Amount, decimals)
		if over {
			result.OverBudget = true
			action := policy.action
			if action == "" {
				action = overageWarn
				if block {
					action = overageBlock
				}
			}
			if action == overageAllow {
				// Policy explicitly waives the overrun, overriding company hard-stop.
				continue
			}
			result.Warnings = append(result.Warnings, policy.explain(msg))
			alert(budgetAlert{Type: events.BudgetExceeded, Line: line, Committed: committed, Amount: req.Amount})
			shouldBlock = shouldBlock || action == overageBlock
			result.NeedsApproval = result.NeedsApproval || action == overageRequireApproval
			continue
		}

		warnMinor := money.ToMinor(money.Round(line.Amount*policy.warningRatio, decimals), decimals)
		if warnMinor > 0 && money.ToMinor(committed, decimals) < warnMinor && money.ToMinor(committed+req.Amount, decimals) >= warnMinor && policy.action != overageAllow {
			alert(budgetAlert{Type: events.BudgetWarning, Line: line, Committed: committed, Amount: req.Amount})
		}
		if line.Amount <= 0 {
			continue
		}
		switch policy.action {
		case overageBlock:
			result.OverBudget = true
			result.Warnings = append(result.Warnings, policy.explain(fmt.Sprintf(
				"Budget %q reached %.0f%% utilization and was blocked by budget policy", line.Name, ((committed+req.Amount)/line.Amount)*100)))
			shouldBlock = true
		case overageRequireApproval:
			result.Warnings = append(result.Warnings, policy.explain(budgetLineUse(line, committed, req.Amount, decimals)))
			result.NeedsApproval = true
		case overageWarn:
			// The platform's example warns from its warning share on: that is
			// the budget.warning event above.
			if policy.own {
				result.Warnings = append(result.Warnings, policy.explain(budgetLineUse(line, committed, req.Amount, decimals)))
			}
		}
	}
	if shouldBlock {
		result.NeedsApproval = false
		var err error = apperr.Validation(strings.Join(result.Warnings, "; "))
		if ruledOut {
			err = logicinvoke.Refused(ctx, budgetingOveragePolicyLogicKey, err)
		}
		return result, err
	}
	return result, nil
}

// lineSpend is what a budget line's account has used in the line's period,
// the one measure the check enforces and budget vs actual reports: the posted
// ledger on the account (every posting: bills, expenses, payroll,
// depreciation, manual journals) and, for an inventory account, the approved
// purchase orders not yet received.
func lineSpend(ctx context.Context, store budgetStore, defaults defaultBudgetAccounts, accountID string, scope spendScope) (actual, encumbered float64, err error) {
	if actual, err = store.LedgerSpend(ctx, scope, accountID); err != nil {
		return 0, 0, err
	}
	if class := defaults.inventoryClass(accountID); class != "" {
		scope.InventoryClass = class
		if encumbered, err = store.OpenPurchaseOrders(ctx, scope); err != nil {
			return 0, 0, err
		}
	}
	return actual, encumbered, nil
}

func budgetLineOverrun(line budgetLine, committed, amount float64, decimals int) (string, bool) {
	after := committed + amount
	if money.ToMinor(after, decimals) <= money.ToMinor(line.Amount, decimals) {
		return "", false
	}
	return fmt.Sprintf("%s: committed %.*f + this document %.*f = %.*f exceeds the budget of %.*f by %.*f",
		budgetLineLabel(line),
		decimals, committed, decimals, amount, decimals, after, decimals, line.Amount, decimals, after-line.Amount), true
}

// budgetLineUse says how much of a line a document within it leaves used.
func budgetLineUse(line budgetLine, committed, amount float64, decimals int) string {
	after := committed + amount
	return fmt.Sprintf("%s: this document takes it to %.*f of %.*f (%.0f%%)",
		budgetLineLabel(line), decimals, after, decimals, line.Amount, after/line.Amount*100)
}

func budgetLineLabel(line budgetLine) string {
	name := strings.TrimSpace(line.Name)
	if name == "" {
		name = line.ID
	}
	return fmt.Sprintf("Budget %q (%s to %s)", name, line.PeriodStart.Format("2006-01-02"), line.PeriodEnd.Format("2006-01-02"))
}

func normalizeEnforcementMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), plugincaps.BudgetEnforcementBlock) {
		return plugincaps.BudgetEnforcementBlock
	}
	return plugincaps.BudgetEnforcementWarn
}

// budgetUncheckedWarning is surfaced when the check itself failed.
const budgetUncheckedWarning = "The budget could not be checked for this document"

func budgetUnchecked(ctx context.Context, result plugincaps.BudgetCheckResult, err error) plugincaps.BudgetCheckResult {
	logging.InfraEvent(ctx, slog.LevelWarn, "budgeting.check_failed", logging.ErrorAttr(err))
	result.Warnings = append(result.Warnings, budgetUncheckedWarning)
	return result
}
