package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const reconciliationPageSize int32 = 200

// ReconciliationJob re-checks every POS session closed on the company's last
// reconciliationDaysBack days (in its timezone):
// it recomputes each session's expected drawer cash with the close's formula
// (sessionExpectedCash) and compares it with the expected_balance the close
// stored, so ledger rows that changed after a close are caught. Counted-vs-
// expected variances were settled at the close and are only totalled here.
// It is scheduled once a day at a fixed UTC time on a single replica
// (jobs.RunDailyAt).
type ReconciliationJob struct {
	logger        *slog.Logger
	repo          repository.EntityRepository
	posRepo       types.POSRepository
	systemLookup  plugincaps.SystemLookupPort
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
	authz         plugincaps.AuthorizationPort
	txs           db.TxManager
}

// NewReconciliationJob creates a reconciliation job. pluginEnabled skips
// tenants that do not have the pos plugin enabled.
func NewReconciliationJob(
	repo repository.EntityRepository,
	posRepo types.POSRepository,
	systemLookup plugincaps.SystemLookupPort,
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool,
) *ReconciliationJob {
	return &ReconciliationJob{
		logger:        slog.Default(),
		repo:          repo,
		posRepo:       posRepo,
		systemLookup:  systemLookup,
		pluginEnabled: pluginEnabled,
		now:           time.Now,
	}
}

// reconciliationSummary holds the per-company result computed by RunDaily.
type reconciliationSummary struct {
	TenantID       string
	CompanyID      string
	Day            string
	SessionsClosed int
	// SessionsDrifted are sessions whose recomputed expected cash no longer
	// matches the expected_balance stored at close.
	SessionsDrifted int
	// SessionsUncounted are force-closed sessions whose drawer was never
	// counted: they have no closing balance.
	SessionsUncounted int
	// SessionsFailed could not be recomputed (ledger read error).
	SessionsFailed int
	// Only counted sessions contribute to these comparable totals and variance.
	CountedCashTotal  float64
	ExpectedCashTotal float64
	// Keep expected cash for uncounted drawers visible without treating it as lost.
	UncountedExpectedCashTotal float64
	Variance                   float64
}

// reconciliationDaysBack is how many company days before today each run
// re-checks: yesterday plus two days of cover for runs that were missed.
const reconciliationDaysBack = 3

// reconciliationTolerance is the smallest per-session drift that is reported.
const reconciliationTolerance = 0.005

// RunDaily executes the POS reconciliation pass for each company's last
// reconciliationDaysBack days across all tenant/company scopes and emits a
// structured result per company and day.
func (j *ReconciliationJob) RunDaily(ctx context.Context) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.ReconciliationJob.RunDaily")
	defer span.End()

	now := time.Now()
	if j.now != nil {
		now = j.now()
	}

	var tenantOffset int32
	var failures error
	for {
		tenants, tenantTotal, err := j.systemLookup.ListTenants(ctx, reconciliationPageSize, tenantOffset)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "pos.reconciliation.list_tenants_failed", logging.ErrorAttr(err))
			return errors.Join(failures, err)
		}
		for _, trow := range tenants {
			tid := conv.AsString(trow["id"])
			if tid == "" {
				continue
			}
			if err := j.reconcileTenantDay(ctx, tid, now); err != nil {
				failures = errors.Join(failures, fmt.Errorf("tenant %s: %w", tid, err))
			}
		}
		tenantOffset += reconciliationPageSize
		if int64(tenantOffset) >= tenantTotal || len(tenants) == 0 {
			break
		}
	}
	return failures
}

func (j *ReconciliationJob) reconcileTenantDay(ctx context.Context, tid string, now time.Time) error {
	tctx := tenant.WithScope(ctx, tenant.Scope{TenantID: tid})
	var companyOffset int32
	var failures error
	for {
		companies, companyTotal, err := j.systemLookup.ListCompanies(tctx, tid, reconciliationPageSize, companyOffset)
		if err != nil {
			// One tenant's lookup failure must not be silent, nor stop the others.
			logging.InfraEvent(ctx, slog.LevelWarn, "pos.reconciliation.list_companies_failed",
				logging.ErrorAttr(err),
				slog.String("tenant_id", tid),
			)
			return errors.Join(failures, fmt.Errorf("list companies: %w", err))
		}
		for _, crow := range companies {
			cid := conv.AsString(crow["id"])
			if cid == "" || !pluginkit.CompanyHasApps(ctx, j.pluginEnabled, tid, cid, "pos") {
				continue
			}
			scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tid, CompanyID: cid})
			loc := companyday.LocationNamed(conv.AsString(crow["timezone"]))
			// The job fires once a day; a server that was down or deploying at
			// that moment skips the run. Each run therefore covers the last few
			// company days, oldest first. Re-checking a day is harmless: the
			// pass only reads and reports, and tells people once.
			today := companyday.Date(now, loc)
			for back := reconciliationDaysBack; back >= 1; back-- {
				day := today.AddDate(0, 0, -back).Format(time.DateOnly)
				summary, err := j.reconcileCompanyDay(scoped, tid, cid, day, loc)
				if err != nil {
					failures = errors.Join(failures, fmt.Errorf("company %s %s: %w", cid, day, err))
					continue
				}
				j.emitSummary(ctx, summary)
			}
		}
		companyOffset += reconciliationPageSize
		if int64(companyOffset) >= companyTotal || len(companies) == 0 {
			return failures
		}
	}
}

// reconcileCompanyDay computes the reconciliation summary for a single company
// and day from its closed sessions, their sales/payments and cash movements.
func (j *ReconciliationJob) reconcileCompanyDay(ctx context.Context, tenantID, companyID, day string, loc *time.Location) (reconciliationSummary, error) {
	summary := reconciliationSummary{
		TenantID:  tenantID,
		CompanyID: companyID,
		Day:       day,
	}

	// Prefer a closed_at range so we do not page every historical closed session.
	var sessionOffset int32
	sessionFilter := map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
		"status":     map[string]any{"$in": []any{"closed", sessionStatusForceClosed}},
	}
	if gte, lt, ok := closedAtDayRange(day, loc); ok {
		sessionFilter["closed_at"] = map[string]any{
			"$gte": gte,
			"$lt":  lt,
		}
	}
	var failures error
	for {
		sessions, _, err := j.repo.List(ctx, "CashierSession", pagination.SkipTotal(sessionFilter), reconciliationPageSize, sessionOffset)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "pos.reconciliation.list_sessions_failed",
				logging.ErrorAttr(err),
				slog.String("tenant_id", tenantID),
				slog.String("company_id", companyID),
				slog.String("reconciliation_date", day),
			)
			failures = errors.Join(failures, fmt.Errorf("list sessions: %w", err))
			break
		}
		page := make([]map[string]any, 0, len(sessions))
		for _, sess := range sessions {
			if sessionClosedOnDay(sess, day, loc) && conv.AsString(sess["id"]) != "" {
				page = append(page, sess)
			}
		}
		failures = errors.Join(failures, j.reconcileSessions(ctx, tenantID, companyID, page, &summary))
		sessionOffset += reconciliationPageSize
		if len(sessions) < int(reconciliationPageSize) {
			break
		}
	}

	summary.CountedCashTotal = roundSnapshotMoney(summary.CountedCashTotal)
	summary.ExpectedCashTotal = roundSnapshotMoney(summary.ExpectedCashTotal)
	summary.UncountedExpectedCashTotal = roundSnapshotMoney(summary.UncountedExpectedCashTotal)
	summary.Variance = roundSnapshotMoney(summary.CountedCashTotal - summary.ExpectedCashTotal)
	return summary, failures
}

// reconcileSessions recomputes expected cash for one page of sessions and
// compares it with the expected_balance each close stored.
func (j *ReconciliationJob) reconcileSessions(
	ctx context.Context,
	tenantID, companyID string,
	sessions []map[string]any,
	summary *reconciliationSummary,
) error {
	if len(sessions) == 0 {
		return nil
	}
	ids := make([]string, len(sessions))
	for i, sess := range sessions {
		ids[i] = conv.AsString(sess["id"])
	}
	cash, batchErr := j.posRepo.SumSessionsCashSales(ctx, tenantID, companyID, ids)
	var cashIn, cashOut map[string]float64
	if batchErr == nil {
		cashIn, cashOut, batchErr = j.posRepo.SumSessionsCashMovements(ctx, tenantID, companyID, ids)
	}
	if batchErr != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "pos.reconciliation.batch_failed",
			logging.ErrorAttr(batchErr),
			slog.String("tenant_id", tenantID),
			slog.String("company_id", companyID),
		)
	}
	var failures error
	for _, sess := range sessions {
		sessionID := conv.AsString(sess["id"])
		opening, openingValid := conv.AsFloat64(sess["opening_balance"])
		stored, storedValid := conv.AsFloat64(sess["expected_balance"])
		counted, countedValid := 0.0, true
		if sess["closing_balance"] != nil {
			counted, countedValid = conv.AsFloat64(sess["closing_balance"])
		}
		var expected float64
		var err error
		switch {
		case !openingValid:
			err = fmt.Errorf("invalid opening_balance")
		case !storedValid:
			err = fmt.Errorf("invalid expected_balance")
		case !countedValid:
			err = fmt.Errorf("invalid closing_balance")
		default:
			if batchErr == nil {
				expected = expectedCashFromLedger(opening, cash[sessionID], cashIn[sessionID], cashOut[sessionID])
			} else {
				expected, err = sessionExpectedCash(ctx, j.posRepo, tenantID, companyID, sessionID, opening)
			}
		}
		if err != nil {
			summary.SessionsFailed++
			failures = errors.Join(failures, fmt.Errorf("session %s: %w", sessionID, err))
			logging.InfraEvent(ctx, slog.LevelWarn, "pos.reconciliation.session_failed",
				logging.ErrorAttr(err),
				slog.String("tenant_id", tenantID),
				slog.String("company_id", companyID),
				slog.String("session_id", sessionID),
			)
			continue
		}
		summary.SessionsClosed++
		if sess["closing_balance"] == nil {
			summary.SessionsUncounted++
			summary.UncountedExpectedCashTotal += stored
		} else {
			summary.ExpectedCashTotal += stored
			summary.CountedCashTotal += counted
		}
		if drift := roundSnapshotMoney(expected - stored); drift >= reconciliationTolerance || drift <= -reconciliationTolerance {
			summary.SessionsDrifted++
			logging.InfraEvent(ctx, slog.LevelWarn, "pos.reconciliation.expected_cash_drift",
				slog.String("tenant_id", tenantID),
				slog.String("company_id", companyID),
				slog.String("session_id", sessionID),
				slog.Float64("stored_expected_cash", stored),
				slog.Float64("recomputed_expected_cash", expected),
				slog.Float64("drift", drift),
			)
			if err := j.tellDrift(ctx, sess, stored, expected); err != nil {
				failures = errors.Join(failures, fmt.Errorf("session %s: %w", sessionID, err))
			}
		}
	}
	return failures
}

// sessionClosedOnDay reports whether the session closed on day (YYYY-MM-DD)
// in the company's timezone loc.
func sessionClosedOnDay(sess map[string]any, day string, loc *time.Location) bool {
	closedAt := conv.ToTime(sess["closed_at"])
	if closedAt.IsZero() {
		return false
	}
	return companyday.Date(closedAt, loc).Format(time.DateOnly) == day
}

// closedAtDayRange is the [start, next start) instant range of day in loc.
func closedAtDayRange(day string, loc *time.Location) (gte string, lt string, ok bool) {
	parsed, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return "", "", false
	}
	if loc == nil {
		loc = time.UTC
	}
	start := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, loc)
	end := time.Date(parsed.Year(), parsed.Month(), parsed.Day()+1, 0, 0, 0, 0, loc)
	return start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339), true
}

// emitSummary writes a structured reconciliation result log entry. Per-session
// rows already live on EndOfDaySnapshot, and each counted variance was
// journaled by its close.
func (j *ReconciliationJob) emitSummary(ctx context.Context, s reconciliationSummary) {
	if s.SessionsClosed == 0 && s.SessionsFailed == 0 {
		return
	}
	level := slog.LevelInfo
	status := "ok"
	if s.SessionsUncounted > 0 {
		level = slog.LevelWarn
		status = "uncounted_sessions"
	}
	if s.SessionsDrifted > 0 || s.SessionsFailed > 0 {
		level = slog.LevelWarn
		status = "expected_cash_drift"
	}
	logging.InfraEvent(
		ctx, level, "pos.reconciliation.daily_result",
		slog.String("day", s.Day),
		slog.String("tenant_id", s.TenantID),
		slog.String("company_id", s.CompanyID),
		slog.String("status", status),
		slog.Int("sessions_closed", s.SessionsClosed),
		slog.Int("sessions_drifted", s.SessionsDrifted),
		slog.Int("sessions_uncounted", s.SessionsUncounted),
		slog.Int("sessions_failed", s.SessionsFailed),
		slog.Float64("counted_cash_total", s.CountedCashTotal),
		slog.Float64("expected_cash_total", s.ExpectedCashTotal),
		slog.Float64("uncounted_expected_cash_total", s.UncountedExpectedCashTotal),
		slog.Float64("variance", s.Variance),
	)
}
