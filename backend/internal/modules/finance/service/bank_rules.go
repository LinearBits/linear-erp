package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// minRuleText keeps a rule from matching nearly every statement line.
const minRuleText = 3

func newBankRuleService(deps pluginkit.ServiceDeps, svc func() *DefaultService) *crud.BaseService[map[string]any] {
	return crud.NewBaseServiceFromDeps[map[string]any](crud.EntityConfig{
		EntityName:     "BankRule",
		Module:         "finance",
		EnableRevision: true,
		Validators:     crud.RequireFields("name", "match_text", "target_account_id"),
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			return svc().checkBankRule(ctx, data)
		},
		BeforeUpdate: func(ctx context.Context, _ string, data map[string]any) error {
			return svc().checkBankRule(ctx, data)
		},
	}, deps)
}

// BankRules is the CRUD service for bank rules.
func (s *DefaultService) BankRules() crud.Service {
	return s.bankRules
}

// checkBankRule normalizes the fields present and checks the accounts they
// name: the one it is limited to takes a statement, the one it posts to takes
// a fee, interest or other cost.
func (s *DefaultService) checkBankRule(ctx context.Context, data map[string]any) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	if v, ok := data["match_text"]; ok {
		text := strings.Join(strings.Fields(crud.Stringify(v)), " ")
		if utf8.RuneCountInString(text) < minRuleText {
			return apperr.Validation("Enter at least three letters of the statement text.")
		}
		data["match_text"] = text
	}
	if v, ok := data["direction"]; ok {
		direction := strings.ToLower(strings.TrimSpace(crud.Stringify(v)))
		if direction == "" {
			direction = types.BankRuleAny
		}
		if direction != types.BankRuleAny && direction != types.BankRuleIn && direction != types.BankRuleOut {
			return apperr.Validation("direction must be any, in or out")
		}
		data["direction"] = direction
	}
	if v, ok := data["account_id"]; ok {
		if id := strings.TrimSpace(crud.Stringify(v)); id == "" {
			data["account_id"] = nil
		} else if err := s.bankAccount(ctx, resolved.CompanyID, id); err != nil {
			return err
		}
	}
	if v, ok := data["target_account_id"]; ok {
		account, err := s.differenceAccount(ctx, resolved.TenantID, resolved.CompanyID, crud.Stringify(v))
		if err != nil {
			return err
		}
		data["target_account_id"] = crud.Stringify(account["id"])
	}
	return nil
}

// matchBankRules pairs the open statement lines with the rule whose text they
// contain; the longest text wins. A line whose amount an unmatched ledger line
// has is left out: it may be in the books already.
func matchBankRules(lines []types.BankStatementLine, ledger []types.BankLedgerLine, rules []types.BankRule, decimals int) []types.BankRuleMatch {
	out := []types.BankRuleMatch{}
	if len(lines) == 0 || len(rules) == 0 {
		return out
	}
	patterns := make([]string, len(rules))
	for i := range rules {
		patterns[i] = strings.ToLower(rules[i].MatchText)
	}
	booked := map[int64]bool{}
	for _, l := range ledger {
		if l.MatchedLineID != "" || l.Offset {
			continue
		}
		if amount, valid := bankMatchAmount(l.Amount, decimals); valid {
			booked[amount] = true
		}
	}
	for _, line := range lines {
		if line.LedgerID != "" {
			continue
		}
		if amount, valid := bankMatchAmount(line.Amount, decimals); !valid || booked[amount] {
			continue
		}
		text := strings.ToLower(strings.Join(strings.Fields(line.Description+" "+line.Reference), " "))
		var best *types.BankRule
		for i, pattern := range patterns {
			rule := &rules[i]
			if best != nil && len(rule.MatchText) <= len(best.MatchText) {
				continue
			}
			if rule.Direction == types.BankRuleIn && line.Amount < 0 || rule.Direction == types.BankRuleOut && line.Amount > 0 {
				continue
			}
			if strings.Contains(text, pattern) {
				best = rule
			}
		}
		if best != nil {
			out = append(out, types.BankRuleMatch{
				StatementLineID: line.ID, RuleID: best.ID, RuleName: best.Name, AccountID: best.TargetAccountID,
				AccountLabel: best.TargetLabel, Note: best.Note,
			})
		}
	}
	return out
}
