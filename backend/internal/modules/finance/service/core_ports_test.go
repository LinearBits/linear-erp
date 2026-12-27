package service

import (
	"context"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// newTestService builds the finance service and registers, for each always-on
// provider finance calls that the test has not registered, a fake that
// changes nothing: budgeting with no budgets, a tax engine with no rules and
// invoice stock with nothing to move.
func newTestService(deps pluginkit.ServiceDeps, repo financerepo.FinanceRepository) Service {
	deps.CRUD = postedJournals{deps.CRUD}
	svc := NewService(deps, repo)
	for capability, port := range map[string]any{
		plugincaps.CapBudgeting:      noBudgets{},
		plugincaps.CapTaxCalculation: noTaxRules{},
		plugincaps.CapInvoiceStock:   noInvoiceStock{},
	} {
		if !deps.Registry.Has(capability) {
			deps.Registry.Register(capability, port)
		}
	}
	return svc
}

// postedJournals finds every journal: the finance repository of a test keeps
// the ones it posts to itself.
type postedJournals struct{ plugincaps.CRUDPort }

func (p postedJournals) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	row, err := p.CRUDPort.Get(ctx, entity, id)
	if entity == "JournalEntry" && apperr.IsNotFound(err) {
		return map[string]any{"id": id}, nil
	}
	return row, err
}

// overridePort replaces the port registered under capability.
func overridePort(reg pluginkit.ServiceRegistry, capability string, port any) {
	reg.Deregister(capability)
	reg.Register(capability, port)
}

// noBudgets is budgeting for a company with no budgets: every check passes.
type noBudgets struct{}

func (noBudgets) CheckBudget(context.Context, plugincaps.BudgetCheckRequest) (plugincaps.BudgetCheckResult, error) {
	return plugincaps.BudgetCheckResult{Mode: plugincaps.BudgetEnforcementWarn}, nil
}

func (noBudgets) BudgetLinesForYear(context.Context, string, string, int) ([]plugincaps.BudgetLineReport, error) {
	return nil, nil
}

// noTaxRules is a tax engine with no rules: no line is taxed and there are no
// tax entries to record or void.
type noTaxRules struct {
	plugincaps.TaxCalculationPort
}

func (noTaxRules) PastLineTaxes(_ context.Context, _ []plugincaps.LineTaxInput, _, _ time.Time) ([]plugincaps.PastLineTaxes, error) {
	return nil, nil
}

func (noTaxRules) LineTaxes(_ context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	return make([]plugincaps.LineTax, len(lines)), nil
}

func (noTaxRules) PersistTaxEntriesForOrder(context.Context, string, string, []map[string]any) error {
	return nil
}

func (noTaxRules) VoidTaxEntriesForEntity(context.Context, string, string, string) error {
	return nil
}

type recordingTaxVoid struct {
	noTaxRules
	voided []string
}

func (r *recordingTaxVoid) VoidTaxEntriesForEntity(_ context.Context, entity, id, _ string) error {
	r.voided = append(r.voided, entity+":"+id)
	return nil
}

// noInvoiceStock moves no stock for an invoice.
type noInvoiceStock struct{}

func (noInvoiceStock) IssueInvoiceStock(context.Context, map[string]any) error    { return nil }
func (noInvoiceStock) RestockVoidedInvoice(context.Context, map[string]any) error { return nil }

func (noInvoiceStock) RestockCreditNote(context.Context, map[string]any) error { return nil }

func (noInvoiceStock) UnstockVoidedCreditNote(context.Context, map[string]any) error { return nil }
