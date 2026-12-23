package plugincaps

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// CRUDFinanceLookup adapts platform.crud for finance-domain reads without importing feature modules.
type CRUDFinanceLookup struct {
	crud CRUDPort
}

// NewCRUDFinanceLookup returns a FinanceLookupPort backed by CRUDPort.
func NewCRUDFinanceLookup(crud CRUDPort) FinanceLookupPort {
	return &CRUDFinanceLookup{crud: crud}
}

func (p *CRUDFinanceLookup) GetCurrency(ctx context.Context, currencyID string) (map[string]any, error) {
	row, err := p.crud.Get(ctx, "Currency", currencyID)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.finance.get_currency_failed", "plugincaps.CRUDFinanceLookup.GetCurrency", "crud_get", err)
		return nil, err
	}
	return row, nil
}

func (p *CRUDFinanceLookup) GetBaseCurrency(ctx context.Context, companyID string) (string, error) {
	return CompanyCurrency(ctx, p.crud, companyID)
}

// CompanyCurrency reads a company's base currency: companies.currency, its
// only source.
func CompanyCurrency(ctx context.Context, crud CRUDPort, companyID string) (string, error) {
	row, err := crudGetRecord(ctx, crud, "Company", companyID, "company_id is required",
		"plugincaps.finance.get_base_currency_failed", "plugincaps.CompanyCurrency")
	if err != nil {
		return "", err
	}
	return crudStringify(row["currency"]), nil
}

// CompanyDecimals is the number of decimals of a company's base currency:
// the minor units every amount the company books in it is rounded to.
func CompanyDecimals(ctx context.Context, crud CRUDPort, companyID string) (int, error) {
	currency, err := CompanyCurrency(ctx, crud, companyID)
	if err != nil {
		return 0, err
	}
	return money.Decimals(currency), nil
}

func (p *CRUDFinanceLookup) GetInvoice(ctx context.Context, invoiceID string) (*FinanceInvoiceInfo, error) {
	row, err := p.crud.Get(ctx, "Invoice", invoiceID)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.finance.get_invoice_failed", "plugincaps.CRUDFinanceLookup.GetInvoice", "crud_get", err)
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFound("Invoice", invoiceID)
	}
	return &FinanceInvoiceInfo{
		InvoiceID:  crudStringify(row["id"]),
		Total:      crudToFloat64(row["total"]),
		SupplierID: crudStringify(row["supplier_id"]),
		CustomerID: crudStringify(row["customer_id"]),
		Status:     crudStringify(row["status"]),
	}, nil
}

func (p *CRUDFinanceLookup) CountInvoices(ctx context.Context, tenantID, companyID string) (int64, error) {
	return crudCountScoped(ctx, p.crud, "Invoice", "plugincaps.finance.count_invoices_failed", "plugincaps.CRUDFinanceLookup.CountInvoices", tenantID, companyID)
}

func (p *CRUDFinanceLookup) ListCurrencies(ctx context.Context, filters map[string]any, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 200
	}
	items, _, err := p.crud.List(ctx, "Currency", filters, int32(limit), 0)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.finance.list_currencies_failed", "plugincaps.CRUDFinanceLookup.ListCurrencies", "crud_list", err)
		return nil, err
	}
	return items, nil
}

func (p *CRUDFinanceLookup) AggregateLedgers(context.Context, string, string, string, string) ([]FinanceLedgerAggregateRow, error) {
	return nil, errNotSupportedByCRUDLookup
}

func (p *CRUDFinanceLookup) AggregateLedgersByCostCenter(context.Context, string, string, string, string) ([]FinanceCostCenterLedgerRow, error) {
	return nil, errNotSupportedByCRUDLookup
}

func (p *CRUDFinanceLookup) IntercompanyLedger(context.Context, string, string, string, string) ([]FinanceIntercompanyRow, error) {
	return nil, errNotSupportedByCRUDLookup
}

func (p *CRUDFinanceLookup) CostCenters(context.Context, string, string) ([]FinanceCostCenter, error) {
	return nil, errNotSupportedByCRUDLookup
}

func (p *CRUDFinanceLookup) AggregateLedgerSources(context.Context, string, string, string, string, []string) ([]FinanceLedgerSourceRow, error) {
	return nil, errNotSupportedByCRUDLookup
}

func (p *CRUDFinanceLookup) PostingAccounts(context.Context, string, string) (map[string]string, error) {
	return nil, ErrCapabilityUnavailable
}

func (p *CRUDFinanceLookup) OpenItems(context.Context, string, string, string, time.Time) ([]FinanceOpenItem, error) {
	return nil, errNotSupportedByCRUDLookup
}

func (p *CRUDFinanceLookup) ExchangeRateOn(context.Context, string, string, string, string, time.Time) (float64, time.Time, bool, error) {
	return 0, time.Time{}, false, errNotSupportedByCRUDLookup
}

func (p *CRUDFinanceLookup) CollectionActivity(context.Context, string, string, []string) (map[string]CollectionActivity, error) {
	return nil, errNotSupportedByCRUDLookup
}

var _ FinanceLookupPort = (*CRUDFinanceLookup)(nil)
