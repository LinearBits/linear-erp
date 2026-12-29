package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SeedChartOfAccounts loads the standard chart of accounts into the caller's
// company (see LoadStandardChart).
func (s *DefaultService) SeedChartOfAccounts(ctx context.Context, _ types.SeedChartOfAccountsRequest) (*types.SeedChartOfAccountsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.SeedChartOfAccounts")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("select a company to load its chart of accounts")
	}
	return s.LoadStandardChart(ctx, resolved.TenantID, resolved.CompanyID)
}

// LoadStandardChart loads the company's standard chart of accounts (see
// companyChart) into it in one transaction and fills its posting profile.
// Accounts whose code the chart already has are kept as they are, so loading
// again adds only what is missing. A new company gets it when it is
// provisioned.
func (s *DefaultService) LoadStandardChart(ctx context.Context, tenantID, companyID string) (*types.SeedChartOfAccountsResponse, error) {
	chart, postingCodes, err := s.companyChart(ctx, companyID)
	if err != nil {
		return nil, err
	}
	return s.loadChart(ctx, tenantID, companyID, chart, postingCodes)
}

// loadChart adds the accounts of chart the company lacks, each linked to its
// parent, and maps the posting symbols to postingCodes' accounts.
func (s *DefaultService) loadChart(ctx context.Context, tenantID, companyID string, chart []chartAccount, postingCodes map[string]string) (*types.SeedChartOfAccountsResponse, error) {
	repo := s.Repo()
	out := &types.SeedChartOfAccountsResponse{}
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if tx := db.TxFromContext(txCtx); tx != nil {
			// Serializes concurrent loads of the same company.
			if _, err := tx.Exec(txCtx, "SELECT pg_advisory_xact_lock(hashtextextended('coa-seed:' || $1::text || ':' || $2::text, 0))",
				tenantID, companyID); err != nil {
				return fmt.Errorf("lock chart of accounts: %w", err)
			}
		}
		existing := map[string]string{}
		for offset := int32(0); ; offset += 500 {
			rows, err := repo.ListData(txCtx, "Account", map[string]any{
				"tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
			}, 500, offset)
			if err != nil {
				return fmt.Errorf("list accounts: %w", err)
			}
			for _, r := range rows {
				existing[crud.Stringify(r["account_code"])] = crud.Stringify(r["id"])
			}
			if len(rows) < 500 {
				break
			}
		}
		out.Created, out.Skipped = 0, 0
		for _, a := range parentsFirst(chart) {
			code := a.Code
			if _, ok := existing[code]; ok {
				out.Skipped++
				continue
			}
			id := uuid.NewString()
			row := map[string]any{
				"id":                id,
				"tenant_id":         tenantID,
				"company_id":        companyID,
				"account_code":      code,
				"account_name":      a.Name,
				"account_type":      a.Type,
				"account_subtype":   a.Subtype,
				"is_system_account": a.System,
				"is_active":         true,
				"description":       "Standard " + a.Type + " account",
			}
			if parentID := existing[a.Parent]; a.Parent != "" && parentID != "" {
				row["parent_id"] = parentID
			}
			if _, err := repo.Create(txCtx, "Account", row); err != nil {
				return fmt.Errorf("create account %s: %w", code, err)
			}
			if err := crud.PublishCreated(rulehooks.Settled(txCtx), "Account", id, row); err != nil {
				return fmt.Errorf("announce account %s: %w", code, err)
			}
			existing[code] = id
			out.Created++
		}
		return s.fillPostingProfile(txCtx, tenantID, companyID, postingCodes)
	})
	if err != nil {
		return nil, err
	}
	s.accounts.InvalidateList(context.WithoutCancel(ctx), "Account")
	return out, nil
}

// chartAccount is one account of the chart LoadStandardChart loads.
type chartAccount struct {
	standardAccount
	// Parent is the parent account's code; empty for a top-level account.
	Parent string
}

// parentsFirst orders chart so every account comes after the accounts above
// it (its parent, that parent's parent, ...), keeping the chart's order among
// accounts as deep: an account is created with its parent's id, which a
// parent listed after it would not have yet.
func parentsFirst(chart []chartAccount) []chartAccount {
	parent := make(map[string]string, len(chart))
	for _, a := range chart {
		parent[a.Code] = a.Parent
	}
	depth := make(map[string]int, len(chart))
	for _, a := range chart {
		d := 0
		for p := a.Parent; p != "" && d < len(chart); p = parent[p] {
			d++
		}
		depth[a.Code] = d
	}
	ordered := slices.Clone(chart)
	slices.SortStableFunc(ordered, func(a, b chartAccount) int { return cmp.Compare(depth[a.Code], depth[b.Code]) })
	return ordered
}

// companyChart is the chart a company loads and the account code each
// posting symbol defaults to: its locale pack's (the bilingual Arabic/English
// chart for an Egyptian company, whatever currency it keeps its books in;
// localepack.LoadCompany), else the English standard chart with the posting
// symbols' standard codes.
func (s *DefaultService) companyChart(ctx context.Context, companyID string) ([]chartAccount, map[string]string, error) {
	company, err := localepack.LoadCompany(ctx, s.Repo(), companyID)
	if err != nil {
		return nil, nil, err
	}
	if locale, ok := company.Locale(); ok {
		chart := make([]chartAccount, 0, len(locale.Accounts))
		for _, a := range locale.Accounts {
			chart = append(chart, chartAccount{
				standardAccount: standardAccount{Code: a.Code, Name: a.Name(), Type: a.Type, Subtype: a.Subtype, System: a.System},
				Parent:          a.Parent,
			})
		}
		codes := make(map[string]string, len(locale.PostingAccounts))
		for _, p := range locale.PostingAccounts {
			codes[p.Symbol] = p.Code
		}
		return chart, codes, nil
	}
	chart := make([]chartAccount, 0, len(standardChart))
	for _, a := range standardChart {
		chart = append(chart, chartAccount{standardAccount: a})
	}
	codes := make(map[string]string, len(postingSymbols))
	for _, p := range postingSymbols {
		codes[p.Symbol] = p.Code
	}
	return chart, codes, nil
}
