package pluginkit

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// BudgetingFromRegistry returns a BudgetingPort that resolves CapBudgeting through registry
// on every call.
func BudgetingFromRegistry(registry ServiceRegistry) plugincaps.BudgetingPort {
	return &budgetingProxy{resolve: NewPort(registry, BudgetingCapability).Resolve}
}

type budgetingProxy struct {
	resolve func(context.Context) (plugincaps.BudgetingPort, error)
}

func (p *budgetingProxy) CheckBudget(ctx context.Context, req plugincaps.BudgetCheckRequest) (plugincaps.BudgetCheckResult, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.BudgetCheckResult{}, err
	}
	return port.CheckBudget(ctx, req)
}

func (p *budgetingProxy) BudgetLinesForYear(ctx context.Context, tenantID string, companyID string, fiscalYear int) ([]plugincaps.BudgetLineReport, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.BudgetLinesForYear(ctx, tenantID, companyID, fiscalYear)
}

var _ plugincaps.BudgetingPort = (*budgetingProxy)(nil)

// FinancePostFromRegistry returns a FinancePostPort that resolves CapFinancePost through registry
// on every call.
func FinancePostFromRegistry(registry ServiceRegistry) plugincaps.FinancePostPort {
	return &financePostProxy{resolve: NewPort(registry, FinancePostCapability).Resolve}
}

type financePostProxy struct {
	resolve func(context.Context) (plugincaps.FinancePostPort, error)
}

func (p *financePostProxy) PostJournalEntry(ctx context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.JournalPostResult{}, err
	}
	return port.PostJournalEntry(ctx, req)
}

func (p *financePostProxy) GetAccount(ctx context.Context, companyID string, code string) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetAccount(ctx, companyID, code)
}

func (p *financePostProxy) BaseCurrencyRate(ctx context.Context, req plugincaps.BaseCurrencyRateRequest) (plugincaps.BaseCurrencyRate, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.BaseCurrencyRate{}, err
	}
	return port.BaseCurrencyRate(ctx, req)
}

var _ plugincaps.FinancePostPort = (*financePostProxy)(nil)

// FinanceReceivablesFromRegistry returns a FinanceReceivablesPort that resolves CapFinanceReceivables through registry
// on every call.
func FinanceReceivablesFromRegistry(registry ServiceRegistry) plugincaps.FinanceReceivablesPort {
	return &financeReceivablesProxy{resolve: NewPort(registry, FinanceReceivablesCapability).Resolve}
}

type financeReceivablesProxy struct {
	resolve func(context.Context) (plugincaps.FinanceReceivablesPort, error)
}

func (p *financeReceivablesProxy) AllocatePaymentToOpenInvoices(ctx context.Context, paymentID string) ([]plugincaps.FinanceInvoiceAllocation, float64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.AllocatePaymentToOpenInvoices(ctx, paymentID)
}

func (p *financeReceivablesProxy) CreditReturnToAccount(ctx context.Context, customerID string, invoiceID string, returnID string, currency string, amount float64) (float64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, err
	}
	return port.CreditReturnToAccount(ctx, customerID, invoiceID, returnID, currency, amount)
}

func (p *financeReceivablesProxy) RefreshCustomerBalance(ctx context.Context, customerID string, enforceCreditLimit bool) (float64, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, err
	}
	return port.RefreshCustomerBalance(ctx, customerID, enforceCreditLimit)
}

func (p *financeReceivablesProxy) CustomerStatement(ctx context.Context, customerID, from, to string) (*plugincaps.FinanceCustomerStatement, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.CustomerStatement(ctx, customerID, from, to)
}

var _ plugincaps.FinanceReceivablesPort = (*financeReceivablesProxy)(nil)

// CustomerRefundFromRegistry returns a CustomerRefundPort served by the
// CapFinanceReceivables provider, resolved through registry on every call.
func CustomerRefundFromRegistry(registry ServiceRegistry) plugincaps.CustomerRefundPort {
	return &financeReceivablesProxy{resolve: NewPort(registry, FinanceReceivablesCapability).Resolve}
}

func (p *financeReceivablesProxy) RefundCustomerCredit(ctx context.Context, req plugincaps.CustomerRefundRequest) (*plugincaps.CustomerRefundResult, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	refunds, ok := port.(plugincaps.CustomerRefundPort)
	if !ok {
		return nil, fmt.Errorf("%s provider does not refund customers", plugincaps.CapFinanceReceivables)
	}
	return refunds.RefundCustomerCredit(ctx, req)
}

var _ plugincaps.CustomerRefundPort = (*financeReceivablesProxy)(nil)

// ReportsGenerationFromRegistry returns a ReportsGenerationPort that resolves CapReportsGeneration through registry
// on every call.
func ReportsGenerationFromRegistry(registry ServiceRegistry) plugincaps.ReportsGenerationPort {
	return &reportsGenerationProxy{resolve: NewPort(registry, ReportsGenerationCapability).Resolve}
}

type reportsGenerationProxy struct {
	resolve func(context.Context) (plugincaps.ReportsGenerationPort, error)
}

func (p *reportsGenerationProxy) GenerateStatement(ctx context.Context, req plugincaps.FinancialStatementRequest) (*plugincaps.FinancialStatementResponse, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GenerateStatement(ctx, req)
}

func (p *reportsGenerationProxy) GenerateAgingReport(ctx context.Context, req plugincaps.AgingReportRequest) (*plugincaps.AgingReportResponse, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GenerateAgingReport(ctx, req)
}

func (p *reportsGenerationProxy) GenerateInventoryValuation(ctx context.Context, req plugincaps.InventoryValuationRequest) (*plugincaps.InventoryValuationResponse, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GenerateInventoryValuation(ctx, req)
}

func (p *reportsGenerationProxy) GenerateTransactionReport(ctx context.Context, req plugincaps.TransactionReportRequest) (*plugincaps.TransactionReportResponse, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GenerateTransactionReport(ctx, req)
}

var _ plugincaps.ReportsGenerationPort = (*reportsGenerationProxy)(nil)

// InvoiceUnitsFromRegistry returns an InvoiceUnitsPort that resolves CapInvoiceUnits through registry
// on every call.
func InvoiceUnitsFromRegistry(registry ServiceRegistry) plugincaps.InvoiceUnitsPort {
	return &invoiceUnitsProxy{resolve: NewPort(registry, InvoiceUnitsCapability).Resolve}
}

type invoiceUnitsProxy struct {
	resolve func(context.Context) (plugincaps.InvoiceUnitsPort, error)
}

func (p *invoiceUnitsProxy) NameInvoiceUnits(ctx context.Context, tenantID, companyID, invoiceID string, lines []plugincaps.InvoiceLineUnits) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.NameInvoiceUnits(ctx, tenantID, companyID, invoiceID, lines)
}

// TaxCalculationFromRegistry returns a TaxCalculationPort that resolves CapTaxCalculation through registry
// on every call.
func TaxCalculationFromRegistry(registry ServiceRegistry) plugincaps.TaxCalculationPort {
	return &taxCalculationProxy{resolve: NewPort(registry, TaxCalculationCapability).Resolve}
}

type taxCalculationProxy struct {
	resolve func(context.Context) (plugincaps.TaxCalculationPort, error)
}

func (p *taxCalculationProxy) LineTaxes(ctx context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.LineTaxes(ctx, lines)
}

func (p *taxCalculationProxy) PastLineTaxes(ctx context.Context, lines []plugincaps.LineTaxInput, since, until time.Time) ([]plugincaps.PastLineTaxes, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.PastLineTaxes(ctx, lines, since, until)
}

func (p *taxCalculationProxy) TaxRates(ctx context.Context) (plugincaps.TaxRateTable, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.TaxRateTable{}, err
	}
	return port.TaxRates(ctx)
}

func (p *taxCalculationProxy) EvaluateDocumentLines(ctx context.Context, input map[string]any) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.EvaluateDocumentLines(ctx, input)
}

func (p *taxCalculationProxy) FinalizeDocumentTax(ctx context.Context, input map[string]any) (map[string]any, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.FinalizeDocumentTax(ctx, input)
}

func (p *taxCalculationProxy) PersistTaxEntriesForOrder(ctx context.Context, entityType string, entityID string, lines []map[string]any) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.PersistTaxEntriesForOrder(ctx, entityType, entityID, lines)
}

func (p *taxCalculationProxy) VoidTaxEntriesForEntity(ctx context.Context, entityType string, entityID string, reason string) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.VoidTaxEntriesForEntity(ctx, entityType, entityID, reason)
}

var _ plugincaps.TaxCalculationPort = (*taxCalculationProxy)(nil)
