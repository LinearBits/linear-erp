package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// InvoiceCreator saves a finance Invoice through its entity service, so the
// finance create hooks run (an issued sales invoice is journaled in the same
// transaction).
type InvoiceCreator interface {
	Create(ctx context.Context, data map[string]any) (map[string]any, error)
}

// RenewalJob invoices due subscription periods and maintains the overdue
// status across all tenants. Schedule it with jobs.RunDailyAt so one replica
// runs it; each subscription is processed in its own transaction with its row
// locked, so a rerun or a concurrent run never bills a period twice.
type RenewalJob struct {
	pool          db.Pool
	txMgr         db.TxManager
	invoices      func() InvoiceCreator
	invoiceReads  func(context.Context) (plugincaps.FinanceDocumentsPort, error)
	invoiceEmails func(context.Context) (plugincaps.InvoiceEmailPort, bool, error)
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
}

// NewRenewalJob builds the job. invoices resolves the finance Invoice entity
// service at run time; pluginEnabled, when set, skips tenants without the
// subscriptions or finance plugin.
func NewRenewalJob(
	pool db.Pool,
	txMgr db.TxManager,
	invoices func() InvoiceCreator,
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool,
) *RenewalJob {
	return &RenewalJob{pool: pool, txMgr: txMgr, invoices: invoices, pluginEnabled: pluginEnabled, now: time.Now}
}

// WithInvoiceReads sets how the job reads the subscriptions' open invoices,
// which finance owns (finance.documents, resolved per call). Without it, or
// while finance is unavailable, no subscription has an open invoice.
func (j *RenewalJob) WithInvoiceReads(resolve func(context.Context) (plugincaps.FinanceDocumentsPort, error)) *RenewalJob {
	j.invoiceReads = resolve
	return j
}

// WithInvoiceEmails sets how the job asks for an invoice to be emailed, which
// sales does (sales.invoice_emails, resolved per call). Without it, or while
// sales is off, invoices are issued and not emailed.
func (j *RenewalJob) WithInvoiceEmails(resolve func(context.Context) (plugincaps.InvoiceEmailPort, bool, error)) *RenewalJob {
	j.invoiceEmails = resolve
	return j
}

// queueInvoiceEmail asks for the invoice to be emailed once this renewal has
// committed.
func (j *RenewalJob) queueInvoiceEmail(ctx context.Context, sub *lockedSubscription, invoiceID string) error {
	if !sub.EmailInvoices || j.invoiceEmails == nil {
		return nil
	}
	emails, ok, err := j.invoiceEmails(ctx)
	if err != nil || !ok {
		return err
	}
	return emails.QueueInvoiceEmail(ctx, plugincaps.InvoiceEmailRequest{InvoiceID: invoiceID, NotifyUserID: sub.CreatedBy})
}

// financeDocuments resolves finance's invoice reads, or nil when finance is
// not available.
func (j *RenewalJob) financeDocuments(ctx context.Context) (plugincaps.FinanceDocumentsPort, error) {
	if j.invoiceReads == nil {
		return nil, nil
	}
	port, err := j.invoiceReads(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, nil
	}
	return port, err
}

type subscriptionRef struct {
	ID        string
	TenantID  string
	CompanyID string
}

const renewalScanPageSize = 200

const activeRenewalScopeSQL = `
FROM customer_subscriptions s
JOIN tenants t ON t.id = s.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true)
JOIN companies c ON c.id = s.company_id AND c.tenant_id = s.tenant_id
  AND c.deleted_at IS NULL AND COALESCE(c.is_active, true)`

// renewalCandidatesSQL over-selects: $1 is tomorrow (UTC) so every
// timezone's today is covered, and $4..$6 (tenant, company, subscription) are
// the subscriptions finance reports an open invoice of due before tomorrow.
// The exact checks run under the row lock.
const renewalCandidatesSQL = `
SELECT s.id, s.tenant_id::text, s.company_id` + activeRenewalScopeSQL + `
WHERE s.status IN ('active', 'overdue')
  AND NOT COALESCE(s.archived, false) AND NOT COALESCE(s.voided, false)
  AND (
    s.status = 'overdue'
    OR s.next_billing_date IS NULL
    OR s.next_billing_date <= $1::date
    OR EXISTS (
      SELECT 1 FROM unnest($4::text[], $5::text[], $6::text[]) AS due(tenant_id, company_id, subscription_id)
      WHERE due.tenant_id = s.tenant_id::text AND due.company_id = s.company_id
        AND due.subscription_id = s.id)
  )
  AND s.id > $2
ORDER BY s.id
LIMIT $3`

// openInvoiceRefs are the subscriptions with an open invoice due before
// horizon, as the parallel arrays renewalCandidatesSQL takes.
type openInvoiceRefs struct {
	tenants, companies, subscriptions []string
}

func (j *RenewalJob) openInvoiceRefs(ctx context.Context, horizon time.Time) (openInvoiceRefs, error) {
	out := openInvoiceRefs{tenants: []string{}, companies: []string{}, subscriptions: []string{}}
	finance, err := j.financeDocuments(ctx)
	if err != nil || finance == nil {
		return out, err
	}
	refs, err := finance.SubscriptionsWithOpenInvoicesDueBefore(ctx, horizon)
	if err != nil {
		return out, err
	}
	for _, ref := range refs {
		out.tenants = append(out.tenants, ref.TenantID)
		out.companies = append(out.companies, ref.CompanyID)
		out.subscriptions = append(out.subscriptions, ref.SubscriptionID)
	}
	return out, nil
}

// RunDaily processes every candidate subscription. One subscription's failure
// is logged and does not stop the others.
func (j *RenewalJob) RunDaily(ctx context.Context) error {
	if j == nil || j.pool == nil || j.txMgr == nil {
		return errors.New("subscription renewal requires a database and transaction manager")
	}
	now := j.now()
	// The candidate scan spans tenants by design; every write runs under the
	// subscription's own tenant scope.
	scanCtx := tenant.BypassContext(ctx)
	horizon := calendarDay(now.UTC()).AddDate(0, 0, 1)
	enabled := map[string]bool{}
	var failed, issued int
	after := ""
	dueInvoices, err := j.openInvoiceRefs(scanCtx, horizon)
	if err != nil {
		return fmt.Errorf("list subscriptions with open invoices: %w", err)
	}
	for {
		page, err := j.listCandidates(scanCtx, horizon, after, dueInvoices)
		if err != nil {
			return fmt.Errorf("list subscription renewal candidates: %w", err)
		}
		for _, ref := range page {
			if !j.tenantEnabled(ctx, enabled, ref.TenantID) {
				continue
			}
			n, err := j.ProcessSubscription(ctx, ref.ID, ref.TenantID, ref.CompanyID, now)
			issued += n
			if err != nil {
				failed++
				logging.InfraEvent(ctx, slog.LevelError, "subscriptions.renewal.subscription_failed",
					logging.ErrorAttr(err),
					slog.String("tenant_id", ref.TenantID),
					slog.String("company_id", ref.CompanyID),
					slog.String("subscription_id", ref.ID),
				)
			}
		}
		if len(page) < renewalScanPageSize {
			break
		}
		after = page[len(page)-1].ID
	}
	logging.InfraEvent(ctx, slog.LevelInfo, "subscriptions.renewal.run_completed",
		slog.Int("invoices_issued", issued),
		slog.Int("subscriptions_failed", failed),
	)
	if failed > 0 {
		return fmt.Errorf("%d subscription renewal(s) failed", failed)
	}
	return nil
}

func (j *RenewalJob) tenantEnabled(ctx context.Context, cache map[string]bool, tenantID string) bool {
	if j.pluginEnabled == nil {
		return true
	}
	on, seen := cache[tenantID]
	if !seen {
		on = j.pluginEnabled(ctx, tenantID, subscriptionstypes.PluginSpec().ID) && j.pluginEnabled(ctx, tenantID, "finance")
		cache[tenantID] = on
	}
	return on
}

func (j *RenewalJob) listCandidates(ctx context.Context, horizon time.Time, after string, due openInvoiceRefs) ([]subscriptionRef, error) {
	rows, err := j.pool.Query(ctx, renewalCandidatesSQL, horizon.Format(time.DateOnly), after, renewalScanPageSize,
		due.tenants, due.companies, due.subscriptions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []subscriptionRef
	for rows.Next() {
		var ref subscriptionRef
		if err := rows.Scan(&ref.ID, &ref.TenantID, &ref.CompanyID); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

type lockedSubscription struct {
	Status             string
	BillingCycle       string
	Amount             float64
	Currency           string
	CustomerID         string
	CustomerName       string
	PlanName           string
	Name               string
	SubscriptionNumber string
	NextBilling        *time.Time
	BillingAnchor      *time.Time
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	Timezone           string
	GraceDays          string
	// RevenueRecognition is the plan's: "deferred" spreads each renewal's
	// revenue over the period it bills, anything else books it on the
	// invoice date.
	RevenueRecognition string
	// PaymentTerms are the terms its invoices fall due by; blank means on the
	// day they are issued.
	PaymentTerms string
	// EmailInvoices is the subscription's own choice, or else the company's.
	EmailInvoices bool
	CreatedBy     string
}

// lockSubscriptionSQL locks the subscription row and reads the company
// settings the run depends on.
const lockSubscriptionSQL = `
SELECT s.status, s.billing_cycle, s.amount::float8,
	s.currency,
	COALESCE(s.customer_id, ''), COALESCE(s.customer_name, ''), COALESCE(s.plan_name, ''),
	COALESCE(s.name, ''), COALESCE(s.subscription_number, ''), s.next_billing_date,
	s.billing_anchor, s.current_period_start, s.current_period_end,
	COALESCE(c.timezone, ''), COALESCE(c.settings ->> 'subscription_grace_days', ''),
	COALESCE(p.revenue_recognition, ''), COALESCE(s.payment_terms, ''),
	CASE s.email_invoices WHEN 'yes' THEN true WHEN 'no' THEN false
		ELSE COALESCE(c.settings ->> 'subscription_email_invoices', '') = 'true' END,
	COALESCE(s.created_by_id, '')` + activeRenewalScopeSQL + `
LEFT JOIN subscription_plans p ON p.id = s.plan_id AND p.tenant_id = s.tenant_id
  AND (p.company_id IS NULL OR p.company_id = s.company_id)
WHERE s.id = $1 AND s.tenant_id = $2::uuid AND s.company_id = $3
  AND NOT COALESCE(s.archived, false) AND NOT COALESCE(s.voided, false)
FOR UPDATE OF s`

const saveRenewalSQL = `
UPDATE customer_subscriptions
SET status = $4, next_billing_date = COALESCE($5::date, next_billing_date),
	current_period_start = COALESCE($6::date, current_period_start),
	current_period_end = COALESCE($7::date, current_period_end),
	last_invoice_id = COALESCE($8, last_invoice_id),
	billing_anchor = COALESCE($9::date, billing_anchor),
	updated_at = NOW()
WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3`

var errInvoicesUnavailable = errors.New("finance invoice service is not available")

// ProcessSubscription runs one subscription's renewal in its own transaction
// and returns the number of invoices issued.
func (j *RenewalJob) ProcessSubscription(ctx context.Context, id, tenantID, companyID string, now time.Time) (int, error) {
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	var issued int
	err := j.txMgr.WithTx(scoped, func(txCtx context.Context, _ db.Tx) error {
		issued = 0
		tx := db.TxFromContext(txCtx)
		if tx == nil {
			return errors.New("subscription renewal requires a database transaction")
		}
		var sub lockedSubscription
		rows, err := tx.Query(txCtx, lockSubscriptionSQL, id, tenantID, companyID)
		if err != nil {
			return fmt.Errorf("lock subscription: %w", err)
		}
		found := rows.Next()
		if found {
			err = rows.Scan(&sub.Status, &sub.BillingCycle, &sub.Amount, &sub.Currency, &sub.CustomerID,
				&sub.CustomerName, &sub.PlanName, &sub.Name, &sub.SubscriptionNumber, &sub.NextBilling,
				&sub.BillingAnchor, &sub.CurrentPeriodStart, &sub.CurrentPeriodEnd,
				&sub.Timezone, &sub.GraceDays, &sub.RevenueRecognition, &sub.PaymentTerms, &sub.EmailInvoices, &sub.CreatedBy)
		}
		rows.Close()
		if err == nil {
			err = rows.Err()
		}
		if err != nil {
			return fmt.Errorf("lock subscription: %w", err)
		}
		if !found {
			return nil
		}

		today := companyToday(now, sub.Timezone)
		// Is an open invoice of the subscription due on a calendar day before
		// the oldest due date still in grace? Finance reads its due dates by
		// the company's whole-day rule.
		var overdue plugincaps.SubscriptionOverdueSummary
		finance, err := j.financeDocuments(txCtx)
		if err != nil {
			return fmt.Errorf("check overdue invoices: %w", err)
		}
		if finance != nil {
			cutoff := overdueCutoff(today, graceDays(sub.GraceDays))
			tz := validitywindow.Location(sub.Timezone).String()
			if summaryPort, ok := finance.(plugincaps.SubscriptionOverdueSummaryPort); ok {
				if overdue, err = summaryPort.SubscriptionOverdueSummary(txCtx, tenantID, companyID, id, cutoff, tz); err != nil {
					return fmt.Errorf("check overdue invoices: %w", err)
				}
			} else {
				has, checkErr := finance.SubscriptionHasOverdueInvoice(txCtx, tenantID, companyID, id, cutoff, tz)
				if checkErr != nil {
					return fmt.Errorf("check overdue invoices: %w", checkErr)
				}
				overdue.HasOverdue = has
			}
		}
		hasOverdue := overdue.HasOverdue
		next := today
		if sub.NextBilling != nil {
			next = calendarDay(*sub.NextBilling)
		}
		anchor := renewalAnchor(sub.BillingAnchor, sub.CurrentPeriodStart, sub.CurrentPeriodEnd, next)
		plan, err := planRenewal(sub.Status, sub.NextBilling, anchor, sub.BillingCycle, today, hasOverdue, maxRenewalPeriodsPerRun)
		if err != nil {
			return err
		}
		var dunning dunningPolicyResult
		var dunningDecisions []byte
		if hasOverdue {
			failedAttempts, daysOverdue := resolveDunningInputs(overdue, next, today)
			dunningCtx, decisions := logicinvoke.WithDecisions(txCtx)
			dunning = evaluateSubscriptionDunningPolicy(dunningCtx, failedAttempts, daysOverdue, sub.Amount, sub.BillingCycle)
			applyDunningPolicyToPlan(&plan, dunning, daysOverdue)
			if list := decisions.List(); len(list) > 0 {
				if raw, ok := logicinvoke.PayloadWithDecisions(nil, list); ok {
					dunningDecisions, _ = json.Marshal(raw)
				}
			}
		}
		var nextBilling any
		if !plan.NextBilling.IsZero() {
			nextBilling = plan.NextBilling
		}
		sameNext := nextBilling == nil || (sub.NextBilling != nil && plan.NextBilling.Equal(calendarDay(*sub.NextBilling)))
		if plan.Status == sub.Status && len(plan.Periods) == 0 && sameNext {
			return nil
		}

		var lastInvoiceID any
		var periodStart, periodEnd, savedAnchor any
		if len(plan.Periods) > 0 {
			if _, valid := conv.AsFloat64(sub.Amount); !valid || sub.Amount <= 0 {
				return fmt.Errorf("subscription amount must be positive to invoice")
			}
			creator := j.invoiceCreator()
			if creator == nil {
				return errInvoicesUnavailable
			}
			for _, period := range plan.Periods {
				invoiceID, err := issueRenewalInvoice(txCtx, creator, id, &sub, period, today)
				if err != nil {
					return err
				}
				if err := j.queueInvoiceEmail(txCtx, &sub, invoiceID); err != nil {
					return err
				}
				lastInvoiceID = invoiceID
				issued++
			}
			last := plan.Periods[len(plan.Periods)-1]
			periodStart, periodEnd = last.Start, last.End
			savedAnchor = anchor
		}
		if _, err := tx.Exec(txCtx, saveRenewalSQL, id, tenantID, companyID, plan.Status, nextBilling,
			periodStart, periodEnd, lastInvoiceID, savedAnchor); err != nil {
			return fmt.Errorf("save subscription renewal: %w", err)
		}
		if dunning.usedLogic && (plan.Status == "cancelled" || plan.Status == "paused" || len(dunningDecisions) > 0) {
			reason := dunning.reason
			if reason == "" {
				reason = "dunning_policy_" + dunning.action
			}
			if _, err := tx.Exec(txCtx, `
UPDATE customer_subscriptions
SET raw_payload = COALESCE(raw_payload, '{}'::jsonb) || COALESCE($4::jsonb, '{}'::jsonb),
	cancelled_at = CASE WHEN $5 = 'cancelled' THEN COALESCE(cancelled_at, NOW()) ELSE cancelled_at END,
	cancel_reason = CASE WHEN $5 = 'cancelled' THEN COALESCE(NULLIF(cancel_reason, ''), $6) ELSE cancel_reason END
WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3`,
				id, tenantID, companyID, nullableJSONBytes(dunningDecisions), plan.Status, reason); err != nil {
				return fmt.Errorf("save subscription dunning details: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return issued, nil
}

func resolveDunningInputs(overdue plugincaps.SubscriptionOverdueSummary, next, today time.Time) (failedAttempts, daysOverdue int) {
	dueAnchor := next
	if overdue.OldestDueDate != nil && !overdue.OldestDueDate.IsZero() {
		dueAnchor = calendarDay(*overdue.OldestDueDate)
	}
	daysOverdue = max(int(today.Sub(dueAnchor).Hours()/24), 1)
	failedAttempts = max(overdue.OverdueCount, 1)
	return failedAttempts, daysOverdue
}

func nullableJSONBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

func (j *RenewalJob) invoiceCreator() InvoiceCreator {
	if j.invoices == nil {
		return nil
	}
	return j.invoices()
}

// issueRenewalInvoice saves one issued invoice for a period and returns its
// id. Finance prices, taxes and numbers it (the company's sales invoice
// series).
func issueRenewalInvoice(
	ctx context.Context,
	creator InvoiceCreator,
	subscriptionID string,
	sub *lockedSubscription,
	period billingPeriod,
	issued time.Time,
) (string, error) {
	created, err := creator.Create(ctx, renewalInvoicePayload(subscriptionID, sub, period, issued))
	if err != nil {
		return "", fmt.Errorf("create renewal invoice for %s: %w", period.Label(), err)
	}
	invoiceID := crud.Stringify(created["id"])
	if invoiceID == "" {
		return "", errors.New("renewal invoice saved without an id")
	}
	return invoiceID, nil
}

// renewalInvoicePayload is an issued sales invoice for one period, dated on the
// day it is issued (a caught-up period is billed today, not on its past start
// date). It is due the same day, unless the subscription has payment terms:
// finance then sets the due date from them.
func renewalInvoicePayload(subscriptionID string, sub *lockedSubscription, period billingPeriod, issued time.Time) map[string]any {
	label := sub.PlanName
	if label == "" {
		label = sub.Name
	}
	if label == "" {
		label = "Subscription"
	}
	if sub.SubscriptionNumber != "" {
		label += " " + sub.SubscriptionNumber
	}
	description := label + " (" + period.Label() + ")"
	payload := map[string]any{
		"invoice_type":    "sales",
		"status":          "sent",
		"customer_id":     sub.CustomerID,
		"subscription_id": subscriptionID,
		"invoice_date":    issued,
		"issued_at":       issued,
		"due_at":          issued,
		"reference":       sub.SubscriptionNumber,
		"notes":           description,
		"items": []map[string]any{{
			"description":  description,
			"product_name": description,
			"quantity":     1,
			"unit_price":   sub.Amount,
		}},
	}
	if sub.PaymentTerms != "" {
		delete(payload, "due_at")
		payload["payment_terms"] = sub.PaymentTerms
	}
	if sub.CustomerName != "" {
		payload["customer_name"] = sub.CustomerName
	}
	if sub.Currency != "" {
		payload["currency"] = sub.Currency
	}
	if strings.EqualFold(strings.TrimSpace(sub.RevenueRecognition), PlanRevenueDeferred) {
		// Finance books it to deferred revenue and recognises it month by
		// month over the period.
		payload["revenue_recognition"] = PlanRevenueDeferred
		payload["service_period_start"] = period.Start.Format(time.DateOnly)
		payload["service_period_end"] = period.End.Format(time.DateOnly)
	}
	return payload
}
