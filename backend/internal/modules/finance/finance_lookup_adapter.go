package finance

import (
	"context"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type CompanyAccessChecker interface {
	CheckUserCompanyAccess(ctx context.Context, userID, companyID, tenantID string) (bool, error)
}

type financeLookupPort struct {
	svc           financeservice.Service
	financeRepo   financerepo.FinanceRepository
	crud          plugincaps.CRUDPort
	companyAccess CompanyAccessChecker
}

// NewFinanceLookupPort adapts the finance module to plugincaps.FinanceLookupPort.
func NewFinanceLookupPort(
	svc financeservice.Service,
	financeRepo financerepo.FinanceRepository,
	crud plugincaps.CRUDPort,
	companyAccess CompanyAccessChecker,
) plugincaps.FinanceLookupPort {
	return &financeLookupPort{svc: svc, financeRepo: financeRepo, crud: crud, companyAccess: companyAccess}
}

func (p *financeLookupPort) GetCurrency(ctx context.Context, currencyID string) (map[string]any, error) {
	return p.crud.Get(ctx, "Currency", currencyID)
}

func (p *financeLookupPort) GetBaseCurrency(ctx context.Context, companyID string) (string, error) {
	scope, err := tenant.ResolveScope(ctx, "", companyID)
	if err != nil {
		return "", err
	}

	allowed, err := p.companyAccess.CheckUserCompanyAccess(ctx, scope.UserID, scope.CompanyID, scope.TenantID)
	if err != nil {
		return "", err
	}
	if !allowed {
		return "", apperr.Forbidden("unauthorized")
	}
	return plugincaps.CompanyCurrency(ctx, p.crud, scope.CompanyID)
}

func (p *financeLookupPort) GetInvoice(ctx context.Context, invoiceID string) (*plugincaps.FinanceInvoiceInfo, error) {
	row, err := p.svc.Invoices().Get(ctx, invoiceID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, nil
	}

	scope := tenant.FromContext(ctx)
	allowed, err := p.companyAccess.CheckUserCompanyAccess(ctx, scope.UserID, crud.Stringify(row["company_id"]), crud.Stringify(row["tenant_id"]))
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, apperr.Forbidden("unauthorized")
	}

	return &plugincaps.FinanceInvoiceInfo{
		InvoiceID:  crud.Stringify(row["id"]),
		Total:      conv.ToFloat64(row["total"]),
		SupplierID: crud.Stringify(row["supplier_id"]),
		CustomerID: crud.Stringify(row["customer_id"]),
		Status:     crud.Stringify(row["status"]),
	}, nil
}

func (p *financeLookupPort) CountInvoices(ctx context.Context, tenantID, companyID string) (int64, error) {
	filters := map[string]any{"tenant_id": tenantID}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	return p.svc.Invoices().Count(ctx, filters)
}

func (p *financeLookupPort) ListCurrencies(ctx context.Context, filters map[string]any, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 200
	}
	return p.crud.ListData(ctx, "Currency", filters, int32(limit), 0)
}

func (p *financeLookupPort) PostingAccounts(ctx context.Context, tenantID, companyID string) (map[string]string, error) {
	return p.financeRepo.PostingAccounts(ctx, tenantID, companyID)
}

func (p *financeLookupPort) AggregateLedgers(
	ctx context.Context,
	tenantID, companyID, dateFrom, dateTo string,
) ([]plugincaps.FinanceLedgerAggregateRow, error) {
	rows, err := p.financeRepo.AggregateLedgers(ctx, tenantID, companyID, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.FinanceLedgerAggregateRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, plugincaps.FinanceLedgerAggregateRow{
			AccountID: row.AccountID, AccountCode: row.AccountCode, AccountName: row.AccountName,
			AccountType: row.AccountType, AccountSubtype: row.AccountSubtype, Debit: row.Debit, Credit: row.Credit,
		})
	}
	return out, nil
}

func (p *financeLookupPort) AggregateLedgersByCostCenter(
	ctx context.Context,
	tenantID, companyID, dateFrom, dateTo string,
) ([]plugincaps.FinanceCostCenterLedgerRow, error) {
	rows, err := p.financeRepo.AggregateLedgersByCostCenter(ctx, tenantID, companyID, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.FinanceCostCenterLedgerRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, plugincaps.FinanceCostCenterLedgerRow{
			CostCenterID: row.CostCenterID,
			FinanceLedgerAggregateRow: plugincaps.FinanceLedgerAggregateRow{
				AccountID: row.AccountID, AccountCode: row.AccountCode, AccountName: row.AccountName,
				AccountType: row.AccountType, AccountSubtype: row.AccountSubtype, Debit: row.Debit, Credit: row.Credit,
			},
		})
	}
	return out, nil
}

func (p *financeLookupPort) CostCenters(ctx context.Context, tenantID, companyID string) ([]plugincaps.FinanceCostCenter, error) {
	centers, err := p.financeRepo.CostCenters(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.FinanceCostCenter, len(centers))
	for i, c := range centers {
		out[i] = plugincaps.FinanceCostCenter(c)
	}
	return out, nil
}

func (p *financeLookupPort) AggregateLedgerSources(
	ctx context.Context,
	tenantID, companyID, dateFrom, dateTo string,
	accountIDs []string,
) ([]plugincaps.FinanceLedgerSourceRow, error) {
	rows, err := p.financeRepo.AggregateLedgerSources(ctx, tenantID, companyID, dateFrom, dateTo, accountIDs)
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.FinanceLedgerSourceRow, len(rows))
	for i, row := range rows {
		out[i] = plugincaps.FinanceLedgerSourceRow(row)
	}
	return out, nil
}

func (p *financeLookupPort) ExchangeRateOn(ctx context.Context, tenantID, companyID, from, to string, day time.Time) (float64, time.Time, bool, error) {
	return p.financeRepo.LatestExchangeRate(ctx, tenantID, companyID, from, to, day)
}

func (p *financeLookupPort) CollectionActivity(ctx context.Context, tenantID, companyID string, customerIDs []string) (map[string]plugincaps.CollectionActivity, error) {
	return p.svc.CollectionActivity(ctx, tenantID, companyID, customerIDs)
}

func (p *financeLookupPort) OpenItems(ctx context.Context, tenantID, companyID, side string, asOf time.Time) ([]plugincaps.FinanceOpenItem, error) {
	items, err := p.financeRepo.OpenItems(ctx, tenantID, companyID, side, asOf)
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.FinanceOpenItem, len(items))
	for i, it := range items {
		out[i] = plugincaps.FinanceOpenItem(it)
	}
	return out, nil
}

var _ plugincaps.FinanceLookupPort = (*financeLookupPort)(nil)

func (p *financeLookupPort) IntercompanyLedger(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]plugincaps.FinanceIntercompanyRow, error) {
	rows, err := financeservice.IntercompanyLedger(ctx, p.financeRepo, p.crud, tenantID, companyID, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.FinanceIntercompanyRow, len(rows))
	for i, row := range rows {
		out[i] = plugincaps.FinanceIntercompanyRow{
			PartnerCompanyID: row.PartnerCompanyID, Class: row.Class, Currency: row.Currency,
			Account: plugincaps.FinanceLedgerAggregateRow{
				AccountID: row.AccountID, AccountCode: row.AccountCode, AccountName: row.AccountName,
				AccountType: row.AccountType, AccountSubtype: row.AccountSubtype,
			},
			Amount: row.Amount, DocumentAmount: row.DocumentAmount,
		}
	}
	return out, nil
}
