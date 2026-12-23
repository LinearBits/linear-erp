package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// moneyAccounts is a set of chart subtypes that hold the company's own money,
// each with its account type. Every use has its own set: what a transfer may
// touch says nothing about what an expense may be paid from.
type moneyAccounts map[string]string

func (m moneyAccounts) has(account map[string]any) bool {
	accountType, ok := m[accountSubtype(account)]
	return ok && strings.EqualFold(strings.TrimSpace(crud.Stringify(account["account_type"])), accountType)
}

var (
	// receiptAccounts are where a customer's payment can go: cash, a bank,
	// the safe, or a card processor that pays it out later.
	receiptAccounts = moneyAccounts{"cash": "asset", "bank": "asset", "card_clearing": "asset", "cash_in_transit": "asset"}
	// disbursementAccounts are what a supplier can be paid from.
	disbursementAccounts = moneyAccounts{"cash": "asset", "bank": "asset", "card_clearing": "asset", "cash_in_transit": "asset", "credit_card": "liability"}
	// transferAccounts are the accounts money moves between: paying a company
	// credit card off is a transfer into it.
	transferAccounts = moneyAccounts{"cash": "asset", "bank": "asset", "card_clearing": "asset", "cash_in_transit": "asset", "credit_card": "liability"}
	// reconciledAccounts are the ones a bank or card company sends a
	// statement of.
	reconciledAccounts = moneyAccounts{"cash": "asset", "bank": "asset", "credit_card": "liability"}
)

func accountSubtype(account map[string]any) string {
	return strings.ToLower(strings.TrimSpace(crud.Stringify(account["account_subtype"])))
}

// activeChartAccount resolves an account reference (id or code) to an active
// account of the company; what names the account in the refusals.
func (s *DefaultService) activeChartAccount(ctx context.Context, tenantID, companyID, ref, what string) (map[string]any, error) {
	var account map[string]any
	row, err := s.Repo().Get(ctx, "Account", ref)
	switch {
	case err == nil:
		if row != nil && rowInScope(row, tenantID, companyID) {
			account = row
		}
	case !apperr.IsNotFound(err) && !apperr.IsBadRequest(err):
		return nil, err
	}
	if account == nil {
		rows, err := s.Repo().ListData(ctx, "Account", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "account_code": ref, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			account = rows[0]
		}
	}
	if account == nil {
		return nil, apperr.Validation(fmt.Sprintf("%s %q is not in the chart of accounts", what, ref))
	}
	if v, ok := account["is_active"]; ok && v != nil && !conv.ToBool(v) {
		return nil, apperr.Validation(fmt.Sprintf("%s %q is inactive", what, ref))
	}
	return account, nil
}

// paymentMoneyAccount resolves the account a payment names to one its money
// can go into (a receipt) or come out of (a disbursement).
func (s *DefaultService) paymentMoneyAccount(ctx context.Context, tenantID, companyID, ref string, isDisbursement bool) (map[string]any, error) {
	account, err := s.activeChartAccount(ctx, tenantID, companyID, ref, "payment account")
	if err != nil {
		return nil, err
	}
	allowed, wrongKind := receiptAccounts, "A payment is paid into a cash, bank or card clearing account."
	if isDisbursement {
		allowed, wrongKind = disbursementAccounts, "A supplier is paid from a cash, bank, card clearing or credit card account."
	}
	if !allowed.has(account) && !paysThroughSister(ctx, account) {
		return nil, apperr.Validation(wrongKind).WithDetails(map[string]any{"field": "payment_account_id", "reason": "invalid"})
	}
	return account, nil
}

// normalizePaymentAccount checks the money account a payment names and keeps
// its id, whatever reference (id or code) it was sent with.
func (s *DefaultService) normalizePaymentAccount(ctx context.Context, data map[string]any) error {
	ref := strings.TrimSpace(crud.Stringify(data["payment_account_id"]))
	if ref == "" {
		if _, sent := data["payment_account_id"]; sent {
			data["payment_account_id"] = nil
		}
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(data["tenant_id"]), crud.Stringify(data["company_id"]))
	if err != nil {
		return err
	}
	account, err := s.paymentMoneyAccount(ctx, resolved.TenantID, resolved.CompanyID, ref, crud.Stringify(data["direction"]) == paymentflow.Out)
	if err != nil {
		return err
	}
	data["payment_account_id"] = crud.Stringify(account["id"])
	return nil
}

// namesAccount reports whether a request that is sent again names the account
// its first attempt was recorded on: by id or code, or not at all.
func namesAccount(ctx context.Context, repo accountReader, ref, accountID string) (bool, error) {
	if ref = strings.TrimSpace(ref); ref == "" || ref == accountID {
		return true, nil
	}
	if accountID == "" {
		return false, nil
	}
	account, err := repo.Get(ctx, "Account", accountID)
	if err != nil {
		return false, fmt.Errorf("load account: %w", err)
	}
	return crud.Stringify(account["account_code"]) == ref, nil
}

type accountReader interface {
	Get(ctx context.Context, entity, id string) (map[string]any, error)
}
