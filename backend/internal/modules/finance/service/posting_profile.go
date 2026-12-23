package service

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A company's posting profile maps each posting symbol (what a posting books
// to: "cash", "accounts_receivable", "sales_revenue", ...) to one account of
// its chart. Loading the standard chart fills it; Finance settings edit it.
// Every posting resolves its symbols through it, or is refused with the
// account to set: nothing is guessed from account types or names, and no
// account is created at posting time.

// postingSymbol is one entry of the profile: the account type the account
// must have and the standard chart account it defaults to.
type postingSymbol struct {
	Symbol, Label, Type, Code string
}

var postingSymbols = []postingSymbol{
	{"cash", "Cash on hand (drawer, petty cash, cash receipts)", "asset", "1000"},
	{"bank", "Bank", "asset", "1010"},
	{"cash_payroll", "Payroll bank", "asset", "1010"},
	{"card_clearing", "Card clearing", "asset", "1030"},
	{"undeposited_funds", "Undeposited funds", "asset", "1030"},
	{"cash_in_transit", "Cash in safe / in transit", "asset", "1040"},
	{"accounts_receivable", "Accounts receivable", "asset", "1100"},
	{"employee_advances_receivable", "Employee advances and loans", "asset", "1150"},
	{"intercompany_receivable", "Owed by sister companies (paid for them)", "asset", "1180"},
	{"inventory", "Inventory", "asset", "1200"},
	{"raw_materials_inventory", "Raw materials inventory", "asset", "1210"},
	{"finished_goods_inventory", "Finished goods inventory", "asset", "1220"},
	{"goods_delivered_not_invoiced", "Goods delivered not invoiced", "asset", "1230"},
	{"input_tax", "Input tax", "asset", "1250"},
	{"withholding_tax_receivable", "Withholding tax customers deducted", "asset", "1260"},
	{"fixed_asset", "Fixed assets", "asset", "1500"},
	{"accumulated_depreciation", "Accumulated depreciation", "asset", "1510"},
	{"accounts_payable", "Accounts payable", "liability", "2000"},
	{"goods_received_not_invoiced", "Goods received not invoiced", "liability", "2010"},
	{"landed_cost_clearing", "Landed cost clearing", "liability", "2050"},
	{"payroll_payable", "Salaries payable", "liability", "2110"},
	{"payroll_tax_payable", "Payroll tax payable", "liability", "2120"},
	{"payroll_deductions_payable", "Payroll deductions payable", "liability", "2130"},
	{"benefits_payable", "Employee benefits payable", "liability", "2140"},
	{"employer_contributions_payable", "Employer contributions payable", "liability", "2145"},
	{"tips_payable", "Tips payable", "liability", "2150"},
	{"commissions_payable", "Commissions payable", "liability", "2160"},
	{"employee_payable", "Employee reimbursements payable", "liability", "2170"},
	{"intercompany_payable", "Owed to sister companies (paid by them)", "liability", "2180"},
	{"sales_tax_payable", "Sales tax payable", "liability", "2200"},
	{"tax_settlement", "Tax due on filed returns", "liability", "2210"},
	{"withholding_tax_payable", "Withholding tax owed for suppliers", "liability", "2220"},
	{"deferred_revenue", "Deferred revenue (billed ahead of the service)", "liability", "2300"},
	{"gift_card_liability", "Gift card liability", "liability", "2350"},
	{"customer_credit_liability", "Customer credit liability", "liability", "2360"},
	{"opening_balance_equity", "Opening balance equity", "equity", "3900"},
	{"sales_revenue", "Sales revenue", "revenue", "4000"},
	{"service_charge_revenue", "Service charge at the till", "revenue", "4000"},
	{"sales_returns", "Sales returns", "revenue", "4300"},
	{"gift_card_breakage", "Gift card breakage (expired balances)", "revenue", "4950"},
	{"cost_of_goods_sold", "Cost of goods sold", "expense", "5000"},
	{"purchase_price_variance", "Purchase price variance", "expense", "5150"},
	{"inventory_adjustment", "Inventory adjustments", "expense", "5200"},
	{"payroll_expense", "Salaries and wages", "expense", "6000"},
	{"benefits_expense", "Employee benefits expense", "expense", "6010"},
	{"employer_contributions_expense", "Employer statutory contributions", "expense", "6020"},
	{"commission_expense", "Sales commission expense", "expense", "6050"},
	{"loyalty_expense", "Loyalty program expense", "expense", "6350"},
	{"customer_goodwill_expense", "Customer goodwill expense", "expense", "6360"},
	{"depreciation_expense", "Depreciation expense", "expense", "6600"},
	{"asset_disposal_gain_loss", "Gain/loss on asset disposal", "expense", "6650"},
	{"bank_charges", "Bank and card fees", "expense", "6700"},
	{"cash_over_short", "Cash over/short", "expense", "6710"},
	{"general_expense", "General expenses (bills and expense claims)", "expense", "6900"},
	{"exchange_gain_loss", "Foreign exchange gain/loss", "expense", "6950"},
}

var postingSymbolIndex = func() map[string]postingSymbol {
	out := make(map[string]postingSymbol, len(postingSymbols))
	for _, p := range postingSymbols {
		out[p.Symbol] = p
	}
	return out
}()

// IsPostingSymbol reports whether ref names a posting profile entry.
func IsPostingSymbol(ref string) bool {
	_, ok := postingSymbolIndex[ref]
	return ok
}

// PostingAccount resolves a posting symbol to the company's account.
func (s *DefaultService) PostingAccount(ctx context.Context, tenantID, companyID, symbol string) (string, error) {
	return s.postingAccount(ctx, tenantID, companyID, symbol)
}

// PostingAccounts resolves the posting symbols among refs to the company's
// accounts. A symbol without an account is left out: PostingAccount says why.
func (s *DefaultService) PostingAccounts(ctx context.Context, tenantID, companyID string, refs []string) (map[string]string, error) {
	symbols := make(map[string]struct{}, len(refs))
	for _, ref := range refs {
		if ref = strings.TrimSpace(ref); IsPostingSymbol(ref) {
			symbols[ref] = struct{}{}
		}
	}
	if len(symbols) == 0 {
		return nil, nil
	}
	accounts, err := s.financeRepo.ActivePostingAccounts(ctx, tenantID, companyID, slices.Sorted(maps.Keys(symbols)))
	if err != nil {
		return nil, fmt.Errorf("posting accounts: %w", err)
	}
	return accounts, nil
}

func (s *DefaultService) postingAccount(ctx context.Context, tenantID, companyID, symbol string) (string, error) {
	entry, ok := postingSymbolIndex[symbol]
	if !ok {
		return "", fmt.Errorf("unknown posting symbol %q", symbol)
	}
	id, err := s.financeRepo.PostingAccount(ctx, tenantID, companyID, symbol)
	if err != nil {
		return "", fmt.Errorf("posting account %s: %w", symbol, err)
	}
	if id == "" {
		return "", apperr.Validation(fmt.Sprintf("set the %q posting account (Settings, Finance, Default accounts)", entry.Label))
	}
	return id, nil
}

// GetPostingAccounts lists the company's posting profile, one row per symbol.
func (s *DefaultService) GetPostingAccounts(ctx context.Context, _ map[string]any) (map[string]any, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	profile, err := s.financeRepo.PostingAccounts(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(postingSymbols))
	for _, p := range postingSymbols {
		rows = append(rows, map[string]any{
			"symbol": p.Symbol, "label": p.Label, "account_type": p.Type, "account_id": profile[p.Symbol],
		})
	}
	return map[string]any{"items": rows}, nil
}

// SetPostingAccount maps a symbol to an active account of the company of the
// symbol's account type.
func (s *DefaultService) SetPostingAccount(ctx context.Context, req types.SetPostingAccountRequest) (map[string]any, error) {
	entry, ok := postingSymbolIndex[strings.TrimSpace(req.Symbol)]
	if !ok {
		return nil, apperr.Validation(fmt.Sprintf("unknown posting symbol %q", req.Symbol))
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	account, err := s.Repo().Get(ctx, "Account", strings.TrimSpace(req.AccountID))
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if account == nil || !rowInScope(account, resolved.TenantID, resolved.CompanyID) {
		return nil, apperr.NotFound("Account", req.AccountID)
	}
	if v, ok := account["is_active"]; ok && v != nil && !conv.ToBool(v) {
		return nil, apperr.Validation("choose an active account")
	}
	if got := strings.ToLower(crud.Stringify(account["account_type"])); got != entry.Type {
		return nil, apperr.Validation(fmt.Sprintf("the %s account must be a %s account, not %s", entry.Label, entry.Type, got))
	}
	accountID := crud.Stringify(account["id"])
	if err := s.financeRepo.SetPostingAccount(ctx, resolved.TenantID, resolved.CompanyID, entry.Symbol, accountID, resolved.UserID); err != nil {
		return nil, err
	}
	logging.LogAuditTrail(ctx, "finance.posting_account.set", "Account", accountID, "set_posting_account",
		slog.String("symbol", entry.Symbol))
	return map[string]any{"symbol": entry.Symbol, "account_id": accountID}, nil
}

// fillPostingProfile maps every symbol the profile lacks to the company's
// account of the symbol's code in codes (its chart's posting accounts), when
// it has one of the right type.
func (s *DefaultService) fillPostingProfile(ctx context.Context, tenantID, companyID string, codes map[string]string) error {
	profile, err := s.financeRepo.PostingAccounts(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	for _, p := range postingSymbols {
		code := codes[p.Symbol]
		if profile[p.Symbol] != "" || code == "" {
			continue
		}
		rows, err := s.Repo().ListData(ctx, "Account", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "account_code": code, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 || strings.ToLower(crud.Stringify(rows[0]["account_type"])) != p.Type {
			continue
		}
		if err := s.financeRepo.SetPostingAccount(ctx, tenantID, companyID, p.Symbol, crud.Stringify(rows[0]["id"]), ""); err != nil {
			return err
		}
	}
	return nil
}

// accountInPostingProfile reports whether the company's posting profile maps
// a symbol to the account.
func (s *DefaultService) accountInPostingProfile(ctx context.Context, account map[string]any) (string, error) {
	profile, err := s.financeRepo.PostingAccounts(ctx, crud.Stringify(account["tenant_id"]), crud.Stringify(account["company_id"]))
	if err != nil {
		return "", err
	}
	id := crud.Stringify(account["id"])
	for _, p := range postingSymbols {
		if profile[p.Symbol] == id {
			return p.Label, nil
		}
	}
	return "", nil
}
