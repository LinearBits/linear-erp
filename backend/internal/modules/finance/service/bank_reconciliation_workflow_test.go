package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type reconciliationReviewRepo struct {
	*stubFinanceRepo
	statement []types.BankStatementLine
	ledger    []types.BankLedgerLine
	line      *types.BankStatementLine
	entry     *types.BankLedgerLine
	balance   float64
	asOf      time.Time
	fail      string
	err       error
	queries   [][]string
	writes    [][]string
}

func (r *reconciliationReviewRepo) failure(operation string) error {
	if r.fail == operation {
		return r.err
	}
	return nil
}

func (r *reconciliationReviewRepo) WalkBankReview(
	_ context.Context, tenantID, companyID string, q types.BankReviewQuery,
	visit func(types.BankReviewLine) error,
) error {
	r.queries = append(r.queries, []string{tenantID, companyID, q.AccountID, q.FromDate.Format(time.DateOnly), q.ToDate.Format(time.DateOnly)})
	if err := r.failure("statement"); err != nil {
		return err
	}
	for i, line := range r.statement {
		if err := visit(types.BankReviewLine{
			ID: line.ID, Date: line.StatementDate, Amount: line.Amount, Matched: line.LedgerID != "",
			Position: i + 1, HasLedger: true, HasStatement: true,
		}); err != nil {
			return err
		}
	}
	if err := r.failure("ledger"); err != nil {
		return err
	}
	for i, line := range r.ledger {
		if err := visit(types.BankReviewLine{
			Ledger: true, ID: line.LedgerID, Date: line.Date, Amount: line.Amount, Matched: line.MatchedLineID != "",
			Position: i + 1, HasLedger: true, HasStatement: true,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *reconciliationReviewRepo) BankStatementLinesByID(
	context.Context, string, string, string, []string,
) ([]types.BankStatementLine, error) {
	return r.statement, nil
}

func (r *reconciliationReviewRepo) ControlAccountBalanceAsOf(_ context.Context, tenantID, companyID, accountID string, asOf time.Time) (float64, error) {
	r.queries = append(r.queries, []string{tenantID, companyID, accountID})
	r.asOf = asOf
	return r.balance, r.failure("balance")
}

func (r *reconciliationReviewRepo) LockBankStatementLine(_ context.Context, tenantID, companyID, lineID string) (*types.BankStatementLine, error) {
	r.queries = append(r.queries, []string{tenantID, companyID, lineID})
	return r.line, r.failure("lock")
}

func (r *reconciliationReviewRepo) BankLedgerLinesByID(_ context.Context, tenantID, companyID, accountID string, ledgerIDs []string) ([]types.BankLedgerLine, error) {
	r.queries = append(r.queries, append([]string{tenantID, companyID, accountID}, ledgerIDs...))
	if len(r.ledger) > 0 {
		return r.ledger, r.failure("entry")
	}
	if r.entry == nil {
		return nil, r.failure("entry")
	}
	return []types.BankLedgerLine{*r.entry}, r.failure("entry")
}

func (r *reconciliationReviewRepo) BankStatementMatches(_ context.Context, _, _ string, lineIDs []string) (map[string][]types.BankStatementMatch, error) {
	out := map[string][]types.BankStatementMatch{}
	for _, id := range lineIDs {
		if r.line != nil && r.line.ID == id {
			out[id] = []types.BankStatementMatch{{LedgerID: r.line.LedgerID, JournalID: "journal"}}
		}
	}
	return out, nil
}

func (r *reconciliationReviewRepo) SetBankStatementMatch(_ context.Context, tenantID, companyID, lineID string, ledgerIDs []string, differenceID, userID string) error {
	if err := r.failure("write"); err != nil {
		return err
	}
	r.writes = append(r.writes, []string{tenantID, companyID, lineID, strings.Join(ledgerIDs, "+"), differenceID, userID})
	return nil
}

func (r *reconciliationReviewRepo) ClearBankStatementMatch(_ context.Context, tenantID, companyID, lineID string) error {
	if err := r.failure("write"); err != nil {
		return err
	}
	r.writes = append(r.writes, []string{tenantID, companyID, lineID})
	return nil
}

func newReconciliationReviewService(t *testing.T) (*DefaultService, context.Context, *reconciliationReviewRepo) {
	t.Helper()
	mock := newCompanyMock()
	mock.Seed("Account", map[string]any{"id": "bank", "tenant_id": "t1", "company_id": "c1", "account_type": "asset", "account_subtype": "bank", "is_active": true})
	repo := &reconciliationReviewRepo{
		stubFinanceRepo: &stubFinanceRepo{},
		line:            &types.BankStatementLine{ID: "statement", AccountID: "bank", Amount: 20.004},
		entry:           &types.BankLedgerLine{LedgerID: "ledger", Amount: 20.001},
	}
	svc, ctx := newHookTestService(t, mock, repo.stubFinanceRepo)
	svc.financeRepo = repo
	return svc, ctx, repo
}

func TestGetBankReconciliationSummaryAndScope(t *testing.T) {
	svc, ctx, repo := newReconciliationReviewService(t)
	repo.statement = []types.BankStatementLine{
		{ID: "matched", StatementDate: day("2026-09-10"), Amount: 100, LedgerID: "matched-ledger"},
		{ID: "pending", StatementDate: day("2026-09-11"), Amount: 20.004},
	}
	repo.ledger = []types.BankLedgerLine{
		{LedgerID: "matched-ledger", Date: day("2026-09-10"), Amount: 100, MatchedLineID: "matched"},
		{LedgerID: "pending-ledger", Date: day("2026-09-12"), Amount: 20.001},
		{LedgerID: "fee", Date: day("2026-09-12"), Amount: -5},
	}
	repo.balance = 115.004
	out, err := svc.GetBankReconciliation(ctx, types.BankReconciliationRequest{AccountID: " bank ", From: " 2026-09-01 ", To: "2026-09-30"})
	if err != nil {
		t.Fatal(err)
	}
	if out.AccountID != "bank" || out.From != "2026-09-01" || out.To != "2026-09-30" || out.BookBalance != 115 || out.StatementTotal != 120 || out.UnmatchedStatement != 20 || out.UnmatchedLedger != 15 {
		t.Fatalf("reconciliation summary = %+v", out)
	}
	if len(out.Suggestions) != 1 || out.Suggestions[0].StatementLineID != "pending" || out.Suggestions[0].LedgerID != "pending-ledger" {
		t.Fatalf("suggestions include matched lines or lose minor-unit precision: %+v", out.Suggestions)
	}
	if !repo.asOf.Equal(day("2026-10-01").Add(-time.Nanosecond)) {
		t.Fatalf("balance cutoff = %s; want the end of September 30", repo.asOf)
	}
	if len(repo.queries) != 3 {
		t.Fatalf("queries = %v", repo.queries)
	}
	for _, query := range repo.queries {
		if query[0] != "t1" || query[1] != "c1" || query[2] != "bank" {
			t.Fatalf("query escaped company scope: %v", query)
		}
	}
}

func TestGetBankReconciliationEmptyCollections(t *testing.T) {
	svc, ctx, _ := newReconciliationReviewService(t)
	out, err := svc.GetBankReconciliation(ctx, types.BankReconciliationRequest{AccountID: "bank", From: "2026-09-01", To: "2026-09-30"})
	if err != nil || out == nil || out.StatementLines == nil || out.LedgerLines == nil || out.Suggestions == nil {
		t.Fatalf("empty reconciliation must return usable collections: %+v, %v", out, err)
	}
}

func TestGetBankReconciliationRejectsInvalidDates(t *testing.T) {
	for name, request := range map[string]types.BankReconciliationRequest{
		"invalid start": {AccountID: "bank", From: "09/01/2026", To: "2026-09-30"},
		"invalid end":   {AccountID: "bank", From: "2026-09-01", To: "09/30/2026"},
		"reversed":      {AccountID: "bank", From: "2026-10-01", To: "2026-09-30"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, ctx, repo := newReconciliationReviewService(t)
			if _, err := svc.GetBankReconciliation(ctx, request); err == nil || len(repo.queries) != 0 {
				t.Fatalf("invalid dates reached accounting queries: %v, %v", err, repo.queries)
			}
		})
	}
}

func TestGetBankReconciliationPropagatesRepositoryFailures(t *testing.T) {
	for _, operation := range []string{"statement", "ledger", "balance"} {
		t.Run(operation, func(t *testing.T) {
			svc, ctx, repo := newReconciliationReviewService(t)
			repo.fail, repo.err = operation, errors.New("repository unavailable")
			out, err := svc.GetBankReconciliation(ctx, types.BankReconciliationRequest{AccountID: "bank", From: "2026-09-01", To: "2026-09-30"})
			if out != nil || !errors.Is(err, repo.err) {
				t.Fatalf("partial reconciliation concealed %s failure: %+v, %v", operation, out, err)
			}
		})
	}
}

func TestMatchBankStatementLineUsesCurrencyPrecisionAndActor(t *testing.T) {
	svc, ctx, repo := newReconciliationReviewService(t)
	out, err := svc.MatchBankStatementLine(ctx, types.MatchBankStatementLineRequest{StatementLineID: " statement ", LedgerID: " ledger "})
	if err != nil {
		t.Fatal(err)
	}
	if out.LedgerID != "ledger" || out.MatchedBy != "u1" || out.MatchedAt == nil || out.MatchedAt.IsZero() {
		t.Fatalf("match metadata = %+v", out)
	}
	if len(repo.writes) != 1 || strings.Join(repo.writes[0], ",") != "t1,c1,statement,ledger,,u1" {
		t.Fatalf("match write escaped scope or lost the actor: %v", repo.writes)
	}
	if len(repo.queries) != 2 || strings.Join(repo.queries[0], ",") != "t1,c1,statement" || strings.Join(repo.queries[1], ",") != "t1,c1,bank,ledger" {
		t.Fatalf("match queries escaped the statement's bank account: %v", repo.queries)
	}
}

// Two statement lines matched to one ledger line at the same moment: the
// second write hits the one-match-per-ledger-line index and is a conflict,
// like the check that lost the race.
func TestMatchBankStatementLineConcurrentMatchIsConflict(t *testing.T) {
	svc, ctx, repo := newReconciliationReviewService(t)
	for _, constraint := range []string{"uq_bank_statement_lines_ledger", "bank_statement_matches_ledger_key"} {
		repo.fail, repo.err = "write", &pgconn.PgError{Code: "23505", ConstraintName: constraint}
		if _, err := svc.MatchBankStatementLine(ctx, types.MatchBankStatementLineRequest{StatementLineID: "statement", LedgerID: "ledger"}); !apperr.IsConflict(err) {
			t.Fatalf("concurrent match refused by %s: got %v, want conflict", constraint, err)
		}
	}
}

func TestMatchBankStatementLineRejectsUnsafeMatches(t *testing.T) {
	for _, scenario := range []string{"missing statement id", "missing ledger id", "unknown statement", "statement already matched", "unknown posted ledger", "ledger already matched", "different amount", "saturated amounts", "nonfinite statement", "nonfinite ledger", "lock", "entry", "write"} {
		t.Run(scenario, func(t *testing.T) {
			svc, ctx, repo := newReconciliationReviewService(t)
			request := types.MatchBankStatementLineRequest{StatementLineID: "statement", LedgerID: "ledger"}
			switch scenario {
			case "missing statement id":
				request.StatementLineID = " "
			case "missing ledger id":
				request.LedgerID = " "
			case "unknown statement":
				repo.line = nil
			case "statement already matched":
				repo.line.LedgerID = "other-ledger"
			case "unknown posted ledger":
				repo.entry = nil
			case "ledger already matched":
				repo.entry.MatchedLineID = "other-statement"
			case "different amount":
				repo.entry.Amount = 20.01
			case "saturated amounts":
				repo.line.Amount, repo.entry.Amount = 1e20, 1e21
			case "nonfinite statement":
				repo.line.Amount = math.NaN()
			case "nonfinite ledger":
				repo.entry.Amount = math.Inf(1)
			default:
				repo.fail, repo.err = scenario, errors.New("repository unavailable")
			}
			out, err := svc.MatchBankStatementLine(ctx, request)
			if out != nil || err == nil || len(repo.writes) != 0 {
				t.Fatalf("unsafe match changed accounting state: %+v, %v, %v", out, err, repo.writes)
			}
			if repo.err != nil && !errors.Is(err, repo.err) {
				t.Fatalf("repository failure was lost: %v", err)
			}
		})
	}
}

func TestUnmatchBankStatementLineClearsAuditMetadataOnce(t *testing.T) {
	svc, ctx, repo := newReconciliationReviewService(t)
	matchedAt := day("2026-09-11")
	repo.line.LedgerID, repo.line.MatchedBy, repo.line.MatchedAt = "ledger", "u1", &matchedAt
	for attempt := 0; attempt < 2; attempt++ {
		out, err := svc.UnmatchBankStatementLine(ctx, types.UnmatchBankStatementLineRequest{StatementLineID: " statement "})
		if err != nil || out == nil || out.LedgerID != "" || out.MatchedBy != "" || out.MatchedAt != nil {
			t.Fatalf("unmatch attempt %d = %+v, %v", attempt, out, err)
		}
	}
	if len(repo.writes) != 1 || strings.Join(repo.writes[0], ",") != "t1,c1,statement" {
		t.Fatalf("repeated unmatch added an accounting write: %v", repo.writes)
	}
}

func TestUnmatchBankStatementLinePreservesMatchOnFailure(t *testing.T) {
	for _, operation := range []string{"unknown statement", "lock", "write"} {
		t.Run(operation, func(t *testing.T) {
			svc, ctx, repo := newReconciliationReviewService(t)
			if operation == "unknown statement" {
				repo.line = nil
			} else {
				repo.line.LedgerID = "ledger"
				repo.fail, repo.err = operation, errors.New("repository unavailable")
			}
			out, err := svc.UnmatchBankStatementLine(ctx, types.UnmatchBankStatementLineRequest{StatementLineID: "statement"})
			if out != nil || err == nil || len(repo.writes) != 0 || repo.line != nil && repo.line.LedgerID != "ledger" {
				t.Fatalf("failed unmatch lost the existing match: %+v, %v, %v", out, err, repo.writes)
			}
			if repo.err != nil && !errors.Is(err, repo.err) {
				t.Fatalf("repository failure was lost: %v", err)
			}
		})
	}
}

func TestBankReviewRefusesInvalidPageBeforeReading(t *testing.T) {
	for _, req := range []types.BankReconciliationRequest{
		{PageSize: -1}, {PageSize: maxReviewPage + 1}, {StatementOffset: -1}, {LedgerOffset: -1},
		{StatementFilter: "unknown"}, {StatementSearch: strings.Repeat("a", 1025)},
		{LedgerSearch: strings.Repeat("a", 1025)},
	} {
		svc, ctx, repo := newReconciliationReviewService(t)
		req.AccountID, req.From, req.To = "bank", "2026-09-01", "2026-09-30"
		out, err := svc.GetBankReconciliation(ctx, req)
		if err == nil || out != nil || len(repo.queries) != 0 {
			t.Fatalf("invalid review reached the repository: %+v, %v", out, err)
		}
	}
}

func TestBankReviewBoundsOverlappingOpenLines(t *testing.T) {
	for _, tc := range []struct {
		name      string
		limit     int
		reference string
	}{
		{"lines", maxPairingLines, "a"},
		{"text", maxPairingText / 1024, strings.Repeat("a", 1023)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := bankReview{query: types.BankReviewQuery{Decimals: 2}}
			l := types.BankReviewLine{ID: "a", Date: day("2026-09-01"), Amount: 10, Reference: tc.reference,
				HasLedger: true, HasStatement: true}
			for i := 0; i < tc.limit; i++ {
				if err := b.visit(l); err != nil {
					t.Fatalf("rejected at row %d: %v", i, err)
				}
			}
			if err := b.visit(l); err == nil || !strings.Contains(err.Error(), "shorter period") {
				t.Fatalf("missing limit message: %v", err)
			}
		})
	}
}

func TestBankReviewDistantLedgerSuppressesRuleAcrossPages(t *testing.T) {
	b := bankReview{
		query: types.BankReviewQuery{Decimals: 2, HasRules: true, BankReconciliationRequest: types.BankReconciliationRequest{PageSize: 1}},
		rules: []types.BankRule{{ID: "fee", MatchText: "bank", Direction: types.BankRuleAny}},
	}
	for _, l := range []types.BankReviewLine{
		{ID: "s1", Description: "Bank fee", Amount: -8, Date: day("2026-09-01"), Position: 1, HasStatement: true, HasLedger: true},
		{ID: "l1", Ledger: true, Amount: -8, Date: day("2026-09-30"), Position: 2, HasStatement: true, HasLedger: true},
		{ID: "s2", Description: "Bank fee", Amount: -7, Date: day("2026-09-02"), Position: 2, HasStatement: true},
	} {
		if err := b.visit(l); err != nil {
			t.Fatal(err)
		}
	}
	b.flush()
	if b.out.Page.Rules != 1 || len(b.out.RuleMatches) != 0 || b.out.Page.Suggestions != 0 {
		t.Fatalf("the off-page ledger should suppress only the first rule: %+v", b.out)
	}
}
