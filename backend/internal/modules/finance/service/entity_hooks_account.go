package service

import (
	"context"
	"fmt"
	"strings"

	//nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// ── Chart of accounts ──────────────────────────────────────────────────────

// accountHasLedgerLines reports whether any ledger line posts to the account.
func (s *DefaultService) accountHasLedgerLines(ctx context.Context, row map[string]any, id string) (bool, error) {
	lines, _, err := s.Repo().List(ctx, "TransactionLedger", map[string]any{
		"account_id":   id,
		"tenant_id":    crud.Stringify(row["tenant_id"]),
		"company_id":   crud.Stringify(row["company_id"]),
		"__skip_total": true,
	}, 1, 0)
	if err != nil {
		return false, fmt.Errorf("account usage lookup: %w", err)
	}
	return len(lines) > 0, nil
}

// accountSubtypeTypes is the account type each chart subtype belongs to (the
// standard chart's pairs, and the company credit card no standard chart
// opens): an expense account cannot be an "accounts_payable".
var accountSubtypeTypes = func() map[string]string {
	out := make(map[string]string, len(standardChart)+1)
	out["credit_card"] = "liability"
	for _, a := range standardChart {
		out[a.Subtype] = a.Type
	}
	return out
}()

// checkAccountSubtype refuses a subtype the chart does not know or one that
// belongs to another account type.
func checkAccountSubtype(data map[string]any) error {
	subtype := strings.ToLower(strings.TrimSpace(crud.Stringify(data["account_subtype"])))
	if subtype == "" {
		return nil
	}
	want, known := accountSubtypeTypes[subtype]
	if !known {
		return apperr.Validation(fmt.Sprintf("account subtype %q is not a chart subtype", subtype))
	}
	if accountType := strings.ToLower(strings.TrimSpace(crud.Stringify(data["account_type"]))); accountType != want {
		return apperr.Validation(fmt.Sprintf("account subtype %s is for %s accounts, not %s", subtype, want, accountType))
	}
	return nil
}

// accountBeforeUpdate stops an account with posted history from changing its
// code or classification, which would silently move historical balances
// between statements (deactivate it and open a new one instead).
func (s *DefaultService) accountBeforeUpdate(ctx context.Context, id string, merged map[string]any) error {
	old, err := hookRow(s.Repo().Get(ctx, "Account", id))
	if err != nil {
		return err
	}
	if old == nil {
		return checkAccountSubtype(merged)
	}
	// The pairing is checked when the classification changes: an account
	// saved before the check with another pairing can still be renamed or
	// deactivated.
	if crud.Stringify(merged["account_type"]) != crud.Stringify(old["account_type"]) ||
		crud.Stringify(merged["account_subtype"]) != crud.Stringify(old["account_subtype"]) {
		if err := checkAccountSubtype(merged); err != nil {
			return err
		}
	}
	deactivating := merged["is_active"] != nil && !conv.ToBool(merged["is_active"]) && accountActive(old)
	if deactivating || crud.Stringify(merged["account_type"]) != crud.Stringify(old["account_type"]) {
		if err := s.refuseIfPostingAccount(ctx, old, "deactivated or change type"); err != nil {
			return err
		}
	}
	changed := false
	for _, f := range []string{"account_type", "account_code", "account_subtype"} {
		if _, present := merged[f]; present && crud.Stringify(old[f]) != crud.Stringify(merged[f]) {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	used, err := s.accountHasLedgerLines(ctx, old, id)
	if err != nil {
		return err
	}
	if used {
		return apperr.Conflict("an account with posted entries cannot change its code or type; deactivate it and create a new account")
	}
	return nil
}

func (s *DefaultService) accountBeforeDelete(ctx context.Context, id string) error {
	old, err := hookRow(s.Repo().Get(ctx, "Account", id))
	if err != nil {
		return err
	}
	if old == nil {
		return nil
	}
	// The standard chart's system accounts (retained earnings, owner's equity,
	// discounts…) are what statements and closings rely on.
	if conv.ToBool(old["is_system_account"]) {
		return apperr.Conflict("a standard system account cannot be deleted; deactivate it instead")
	}
	if err := s.refuseIfPostingAccount(ctx, old, "deleted"); err != nil {
		return err
	}
	used, err := s.accountHasLedgerLines(ctx, old, id)
	if err != nil {
		return err
	}
	if used {
		return apperr.Conflict("an account with posted entries cannot be deleted; deactivate it instead")
	}
	return nil
}

// refuseIfPostingAccount refuses a change that would leave postings without
// their account: the posting profile has to point elsewhere first.
func (s *DefaultService) refuseIfPostingAccount(ctx context.Context, account map[string]any, what string) error {
	label, err := s.accountInPostingProfile(ctx, account)
	if err != nil || label == "" {
		return err
	}
	return apperr.Conflict(fmt.Sprintf("this is the %s posting account and cannot be %s; choose another account for it in the posting accounts first", label, what))
}

func accountActive(row map[string]any) bool {
	v, ok := row["is_active"]
	return !ok || v == nil || conv.ToBool(v)
}
