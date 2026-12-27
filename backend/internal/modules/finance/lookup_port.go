package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// exchangePort exposes today's rates from the dated exchange-rate table (the
// same rates the ledger posts at) as plugincaps.CurrencyExchangePort, so the
// POS plugin converts without importing this package.
type exchangePort struct {
	svc financeservice.Service
}

// NewCurrencyExchangePort creates the finance.exchange capability adapter.
func NewCurrencyExchangePort(svc financeservice.Service) plugincaps.CurrencyExchangePort {
	return &exchangePort{svc: svc}
}

func (p *exchangePort) Convert(ctx context.Context, amount float64, from, to string) (float64, error) {
	converted, _, err := p.svc.ConvertCurrency(ctx, amount, from, to)
	return converted, err
}

func (p *exchangePort) GetRate(ctx context.Context, from, to string) (float64, error) {
	return p.svc.ExchangeRate(ctx, from, to, time.Now())
}

var _ plugincaps.CurrencyExchangePort = (*exchangePort)(nil)

// postPort adapts the FinanceModule to plugincaps.FinancePostPort so
// other plugins (sales, POS) can post journal entries without importing this package.
type postPort struct {
	svc  financeservice.Service
	repo plugincaps.CRUDPort
}

// NewFinancePostPort creates the finance.post capability adapter.
func NewFinancePostPort(svc financeservice.Service, repo plugincaps.CRUDPort) plugincaps.FinancePostPort {
	return &postPort{svc: svc, repo: repo}
}

// BaseCurrencyRate implements plugincaps.BaseCurrencyRater.
func (p *postPort) BaseCurrencyRate(ctx context.Context, req plugincaps.BaseCurrencyRateRequest) (plugincaps.BaseCurrencyRate, error) {
	return p.svc.BaseCurrencyRate(ctx, req)
}

var _ plugincaps.BaseCurrencyRater = (*postPort)(nil)

func (p *postPort) PostJournalEntry(ctx context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	if len(req.Lines) == 0 {
		return plugincaps.JournalPostResult{
			Posted:           false,
			ValidationErrors: []string{"journal entry requires at least one line"},
		}, nil
	}
	if strings.TrimSpace(req.DedupeKey) == "" {
		return plugincaps.JournalPostResult{
			Posted:           false,
			ValidationErrors: []string{"journal entry requires a dedupe key"},
		}, nil
	}

	scope := tenant.FromContext(ctx)
	companyID := strings.TrimSpace(req.CompanyID)
	if companyID == "" {
		companyID = scope.CompanyID
	}

	type entryLine struct {
		AccountID  string  `json:"account_id"`
		AccountRef string  `json:"account_ref"`
		Debit      float64 `json:"debit"`
		Credit     float64 `json:"credit"`
		Notes      string  `json:"notes"`

		CostSource plugincaps.CostSource `json:"cost_source,omitzero"`
	}
	lines := make([]entryLine, len(req.Lines))
	var unresolved []string
	refs := make([]string, len(req.Lines))
	for i, line := range req.Lines {
		refs[i] = line.AccountID
	}
	postingAccounts, err := p.svc.PostingAccounts(ctx, scope.TenantID, companyID, refs)
	if err != nil {
		return plugincaps.JournalPostResult{Posted: false}, err
	}
	for i, line := range req.Lines {
		if !(line.Debit >= 0) || !(line.Credit >= 0) || math.IsInf(line.Debit, 0) || math.IsInf(line.Credit, 0) ||
			(line.Debit > 0 && line.Credit > 0) || (line.Debit == 0 && line.Credit == 0) {
			return plugincaps.JournalPostResult{Posted: false, ValidationErrors: []string{"each journal line needs one finite, non-negative debit or credit"}}, nil
		}
		if !validate.NumericFitsScale(line.Debit, 10, money.MaxDecimals) || !validate.NumericFitsScale(line.Credit, 10, money.MaxDecimals) {
			return plugincaps.JournalPostResult{Posted: false, ValidationErrors: []string{"journal amounts exceed the supported precision or range"}}, nil
		}
		accountID := postingAccounts[strings.TrimSpace(line.AccountID)]
		if accountID == "" {
			if accountID, err = p.resolveAccountID(ctx, scope.TenantID, companyID, line.AccountID); err != nil {
				return plugincaps.JournalPostResult{Posted: false}, err
			}
		}
		if accountID == "" {
			unresolved = append(unresolved, fmt.Sprintf("account %q is not in the chart of accounts", line.AccountID))
		}
		lines[i] = entryLine{
			AccountID:  accountID,
			AccountRef: line.AccountID,
			Debit:      money.Round(line.Debit, money.MaxDecimals),
			Credit:     money.Round(line.Credit, money.MaxDecimals),
			Notes:      line.Description,
			CostSource: line.CostSource,
		}
	}
	if len(unresolved) > 0 {
		return plugincaps.JournalPostResult{Posted: false, ValidationErrors: unresolved}, nil
	}
	// Lines that net to zero on every account (goods moved between two
	// products carried in the same inventory account) post nothing.
	net := map[string]float64{}
	for _, l := range lines {
		net[l.AccountID] += l.Debit - l.Credit
	}
	zeroNet := true
	for _, v := range net {
		if money.Round(v, money.MaxDecimals) != 0 {
			zeroNet = false
			break
		}
	}
	if zeroNet {
		if _, err := tenant.ResolveScope(ctx, "", companyID); err != nil {
			return plugincaps.JournalPostResult{Posted: false, ValidationErrors: []string{apperr.ClientMessage(err)}}, nil
		}
		decimals, err := plugincaps.CompanyDecimals(ctx, p.repo, companyID)
		if err != nil {
			return plugincaps.JournalPostResult{Posted: false}, err
		}
		validAmounts := true
		var totalDebit, totalCredit float64
		for _, line := range lines {
			if !validate.NumericFitsScale(line.Debit, 10, decimals) || !validate.NumericFitsScale(line.Credit, 10, decimals) {
				validAmounts = false
				break
			}
			totalDebit += line.Debit
			totalCredit += line.Credit
		}
		if validAmounts && validate.NumericFitsScale(totalDebit, 10, money.MaxDecimals) &&
			validate.NumericFitsScale(totalCredit, 10, money.MaxDecimals) {
			return plugincaps.JournalPostResult{Posted: true}, nil
		}
	}
	entriesJSON, err := json.Marshal(lines)
	if err != nil {
		return plugincaps.JournalPostResult{Posted: false}, fmt.Errorf("marshal journal lines: %w", err)
	}

	// Every journal has a type: a poster that names none files it under what
	// it posts for (goods_receipt, stock_adjustment, ...), else general.
	journalType := strings.TrimSpace(req.JournalType)
	if journalType == "" {
		journalType = strings.TrimSpace(req.ReferenceType)
	}
	if journalType == "" {
		journalType = "general"
	}

	createReq := financetypes.CreateJournalEntryRequest{
		TenantID:        scope.TenantID,
		CompanyID:       companyID,
		Description:     req.Description,
		Entries:         string(entriesJSON),
		ReferenceType:   req.ReferenceType,
		ReferenceID:     req.ReferenceID,
		ReferenceNumber: req.ReferenceNumber,
		DedupeKey:       req.DedupeKey,
		JournalType:     journalType,
		CostSource:      req.CostSource,
	}
	if !req.Date.IsZero() {
		createReq.JournalDate = req.Date.Format(time.RFC3339)
	}

	res, err := p.svc.CreateJournalEntry(ctx, createReq)
	if err != nil {
		// Validation failures (unbalanced lines, closed period, inactive
		// account) are reported in the result per the port contract; only
		// infrastructure failures are errors.
		if apperr.IsBadRequest(err) || apperr.IsForbidden(err) || apperr.IsNotFound(err) || apperr.IsConflict(err) {
			return plugincaps.JournalPostResult{
				Posted:           false,
				ValidationErrors: []string{apperr.ClientMessage(err)},
			}, nil
		}
		return plugincaps.JournalPostResult{Posted: false}, err
	}
	return plugincaps.JournalPostResult{
		EntryID: res.JournalID,
		Posted:  res.Success,
	}, nil
}

// resolveAccountID maps a caller's account reference to an account of the
// company: a posting symbol ("cash", "sales_revenue") through the company's
// posting profile, otherwise an active account id of the company. Empty when
// the reference is neither.
func (p *postPort) resolveAccountID(ctx context.Context, tenantID, companyID, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", nil
	}
	if financeservice.IsPostingSymbol(ref) {
		return p.svc.PostingAccount(ctx, tenantID, companyID, ref)
	}
	row, err := p.repo.Get(ctx, "Account", ref)
	if err != nil {
		if apperr.IsNotFound(err) || apperr.IsBadRequest(err) {
			return "", nil
		}
		return "", err
	}
	if row == nil || crud.Stringify(row["tenant_id"]) != tenantID || crud.Stringify(row["company_id"]) != companyID {
		return "", nil
	}
	if v, ok := row["is_active"]; ok && v != nil && !conv.ToBool(v) {
		return "", nil
	}
	return crud.Stringify(row["id"]), nil
}

func (p *postPort) GetAccount(ctx context.Context, companyID, code string) (map[string]any, error) {
	items, err := p.repo.ListData(ctx, "Account", map[string]any{
		"company_id":   companyID,
		"account_code": code,
	}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil // account not found
	}
	return items[0], nil
}

var _ plugincaps.FinancePostPort = (*postPort)(nil)
