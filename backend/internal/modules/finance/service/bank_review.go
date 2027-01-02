package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxReviewPage   = 100
	maxPairingLines = 50000
	maxPairingText  = 8 << 20
)

func bankReviewQuery(req types.BankReconciliationRequest, from, to time.Time) (types.BankReviewQuery, error) {
	var q types.BankReviewQuery
	if req.PageSize == 0 {
		req.PageSize = maxReviewPage
	}
	if req.PageSize < 1 || req.PageSize > maxReviewPage || req.StatementOffset < 0 || req.LedgerOffset < 0 {
		return q, apperr.Validation("Choose up to 100 lines per page and non-negative offsets.")
	}
	switch req.StatementFilter {
	case "", "all", "matched", "unmatched", "suggested", "rules":
	default:
		return q, apperr.Validation("Choose a valid statement filter.")
	}
	req.StatementSearch = strings.ToLower(strings.TrimSpace(req.StatementSearch))
	req.LedgerSearch = strings.ToLower(strings.TrimSpace(req.LedgerSearch))
	if len(req.StatementSearch) > 1024 || len(req.LedgerSearch) > 1024 {
		return q, apperr.Validation("Shorten the bank statement or ledger search.")
	}
	return types.BankReviewQuery{
		BankReconciliationRequest: req, FromDate: from, ToDate: to, EarlierLimit: maxEarlierLines,
	}, nil
}

type bankReview struct {
	query     types.BankReviewQuery
	out       types.BankReconciliation
	rules     []types.BankRule
	ids       []string
	ledgerIDs map[string]ledgerDisplay
	group     bankPairingGroup
}

type ledgerDisplay struct {
	earlier, candidate, offset bool
}

// Different amounts and gaps longer than the match window are independent.
// Each group reserves its reference pairs before the nearest-date pass.
type bankPairingGroup struct {
	amount, day int64
	booked      bool
	text        int
	statement   []types.BankStatementLine
	positions   []int
	ledger      []types.BankLedgerLine
}

func (s *DefaultService) reviewBankPeriod(
	ctx context.Context, scope tenant.ResolvedScope, req types.BankReconciliationRequest, from, to time.Time,
) (*types.BankReconciliation, error) {
	q, err := bankReviewQuery(req, from, to)
	if err != nil {
		return nil, err
	}
	q.Decimals, err = s.ledgerDecimals(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	b := bankReview{query: q, ledgerIDs: make(map[string]ledgerDisplay)}
	b.out = types.BankReconciliation{
		AccountID: q.AccountID, From: from.Format(time.DateOnly), To: to.Format(time.DateOnly),
		Page:           types.BankReviewPage{Size: q.PageSize},
		StatementLines: []types.BankStatementLine{}, LedgerLines: []types.BankLedgerLine{},
		EarlierLines: []types.BankLedgerLine{}, Suggestions: []types.BankMatchSuggestion{},
		RuleMatches: []types.BankRuleMatch{},
	}
	if !q.OpenOnly {
		if err := b.loadPeriod(ctx, s, scope); err != nil {
			return nil, err
		}
	}
	if err := s.financeRepo.WalkBankReview(ctx, scope.TenantID, scope.CompanyID, b.query, b.visit); err != nil {
		return nil, fmt.Errorf("read bank reconciliation: %w", err)
	}
	b.flush()
	b.out.StatementTotal = money.Round(b.out.StatementTotal, q.Decimals)
	b.out.UnmatchedStatement = money.Round(b.out.UnmatchedStatement, q.Decimals)
	b.out.UnmatchedLedger = money.Round(b.out.UnmatchedLedger, q.Decimals)
	if err := b.loadDetails(ctx, s, scope); err != nil {
		return nil, err
	}
	return &b.out, nil
}

func (b *bankReview) loadPeriod(ctx context.Context, s *DefaultService, scope tenant.ResolvedScope) error {
	q := b.query
	book, err := s.financeRepo.ControlAccountBalanceAsOf(ctx, scope.TenantID, scope.CompanyID,
		q.AccountID, q.ToDate.Add(24*time.Hour-time.Nanosecond))
	if err != nil {
		return fmt.Errorf("account balance: %w", err)
	}
	b.out.BookBalance = money.Round(book, q.Decimals)
	_, signedOff, err := s.financeRepo.CompletedBankSignOffs(ctx, scope.TenantID, scope.CompanyID, q.AccountID)
	if err != nil {
		return fmt.Errorf("load sign-offs: %w", err)
	}
	if signedOff != nil {
		b.out.SignedOffTo = signedOff.StatementDate.Format(time.DateOnly)
	}
	b.rules, err = s.financeRepo.ActiveBankRules(ctx, scope.TenantID, scope.CompanyID, q.AccountID)
	if err != nil {
		return fmt.Errorf("list bank rules: %w", err)
	}
	b.query.HasRules = len(b.rules) > 0
	return nil
}

func (b *bankReview) visit(l types.BankReviewLine) error {
	if l.Ledger {
		b.visitLedger(l)
		if l.Matched || l.Offset || !l.HasStatement {
			return nil
		}
	} else {
		b.out.Page.Statements++
		b.out.StatementTotal += l.Amount
		if l.Matched {
			b.out.Page.Matched++
			b.showStatement(l.ID, l.Position, "", nil)
			return nil
		}
		b.out.UnmatchedStatement += l.Amount
		if !l.HasLedger && !b.query.HasRules {
			b.showStatement(l.ID, l.Position, "", nil)
			return nil
		}
	}
	g := &b.group
	amount, day := money.ToMinor(l.Amount, b.query.Decimals), bankMatchDay(l.Date)
	if amount != g.amount || day-g.day > bankMatchDays || (!l.HasLedger && len(g.statement) == maxReviewPage) {
		b.flush()
	}
	g.amount, g.day, g.booked = amount, day, l.HasLedger
	g.text += len(l.Reference) + len(l.Description) + len(l.ID)
	if len(g.statement)+len(g.ledger) >= maxPairingLines || g.text > maxPairingText {
		return apperr.Validation("Too many open lines of the same amount to pair safely. Choose a shorter period.")
	}
	if l.Ledger {
		g.ledger = append(g.ledger, types.BankLedgerLine{
			LedgerID: l.ID, Amount: l.Amount, Date: l.Date, Reference: l.Reference,
		})
	} else {
		g.statement = append(g.statement, types.BankStatementLine{
			ID: l.ID, Amount: l.Amount, StatementDate: l.Date, Reference: l.Reference, Description: l.Description,
		})
		g.positions = append(g.positions, l.Position)
	}
	return nil
}

func (b *bankReview) visitLedger(l types.BankReviewLine) {
	if !l.Earlier {
		b.out.Page.Ledger++
		if !l.Matched && !l.Offset {
			b.out.Page.UnmatchedLedger++
			b.out.UnmatchedLedger += l.Amount
		}
	}
	if l.Earlier && !b.query.OpenOnly {
		b.ledgerIDs[l.ID] = ledgerDisplay{earlier: true, offset: l.Offset}
		return
	}
	if l.Position == 0 {
		return
	}
	b.out.Page.FilteredLedger++
	if index := l.Position - b.query.LedgerOffset; index > 0 && index <= b.query.PageSize {
		b.ledgerIDs[l.ID] = ledgerDisplay{offset: l.Offset}
	}
}

func (b *bankReview) flush() {
	g := b.group
	b.group = bankPairingGroup{}
	if len(g.statement) == 0 {
		return
	}
	suggested := make(map[string]string)
	for _, pair := range suggestBankMatches(g.statement, g.ledger, b.query.Decimals) {
		suggested[pair.StatementLineID] = pair.LedgerID
	}
	rules := make(map[string]*types.BankRuleMatch)
	if !g.booked {
		for _, rule := range matchBankRules(g.statement, nil, b.rules, b.query.Decimals) {
			rules[rule.StatementLineID] = &rule
		}
	}
	for i, line := range g.statement {
		if b.out.SignedOffTo != "" && line.StatementDate.Format(time.DateOnly) <= b.out.SignedOffTo {
			b.showStatement(line.ID, g.positions[i], "", nil)
			continue
		}
		b.showStatement(line.ID, g.positions[i], suggested[line.ID], rules[line.ID])
	}
}

func (b *bankReview) showStatement(id string, position int, ledgerID string, rule *types.BankRuleMatch) {
	page := &b.out.Page
	if ledgerID != "" {
		page.Suggestions++
	}
	if rule != nil {
		page.Rules++
	}
	filter := b.query.StatementFilter
	if position == 0 || filter == "suggested" && ledgerID == "" || filter == "rules" && rule == nil {
		return
	}
	page.FilteredStatements++
	if filter == "suggested" || filter == "rules" {
		position = page.FilteredStatements
	}
	if index := position - b.query.StatementOffset; index <= 0 || index > b.query.PageSize {
		return
	}
	b.ids = append(b.ids, id)
	if ledgerID != "" {
		b.out.Suggestions = append(b.out.Suggestions, types.BankMatchSuggestion{StatementLineID: id, LedgerID: ledgerID})
		if _, visible := b.ledgerIDs[ledgerID]; !visible {
			b.ledgerIDs[ledgerID] = ledgerDisplay{candidate: true}
		}
	}
	if rule != nil {
		b.out.RuleMatches = append(b.out.RuleMatches, *rule)
	}
}

func (b *bankReview) loadDetails(ctx context.Context, s *DefaultService, scope tenant.ResolvedScope) error {
	if len(b.ids) > 0 {
		lines, err := s.financeRepo.BankStatementLinesByID(ctx, scope.TenantID, scope.CompanyID, b.query.AccountID, b.ids)
		if err != nil {
			return fmt.Errorf("load statement page: %w", err)
		}
		if err := s.loadStatementMatches(ctx, scope.TenantID, scope.CompanyID, lines); err != nil {
			return err
		}
		b.out.StatementLines = lines
	}
	if len(b.ledgerIDs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(b.ledgerIDs))
	for id := range b.ledgerIDs {
		ids = append(ids, id)
	}
	lines, err := s.financeRepo.BankLedgerLinesByID(ctx, scope.TenantID, scope.CompanyID, b.query.AccountID, ids)
	if err != nil {
		return fmt.Errorf("load ledger page: %w", err)
	}
	for _, line := range lines {
		display := b.ledgerIDs[line.LedgerID]
		line.Offset = display.offset
		switch {
		case display.earlier:
			b.out.EarlierLines = append(b.out.EarlierLines, line)
		case display.candidate:
			b.out.CandidateLines = append(b.out.CandidateLines, line)
		default:
			b.out.LedgerLines = append(b.out.LedgerLines, line)
		}
	}
	return nil
}
