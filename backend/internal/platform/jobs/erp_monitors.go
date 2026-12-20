package jobs

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ERPMonitorPluginEnabledFn reports whether a plugin is enabled for a tenant.
// Matches the events.PluginEnabledFn signature for easy composition with
// subscriber gates; nil means "always enabled" (safe for tests).
type ERPMonitorPluginEnabledFn func(ctx context.Context, tenantID, pluginID string) bool

const erpMonitorsPageSize int32 = 200

// DomainEventPublisher emits ERP domain events from background jobs.
type DomainEventPublisher struct {
	Bus    *events.Bus
	Outbox events.OutboxWriter
}

func (p *DomainEventPublisher) publish(
	ctx context.Context,
	eventType events.Type,
	tenantID, companyID, entityID, entityType, dedupKey string,
	payload map[string]any,
) error {
	if p == nil || (p.Bus == nil && p.Outbox == nil) {
		return nil
	}
	if payload == nil {
		payload = make(map[string]any)
	}
	if entityType != "" {
		payload["entity_type"] = entityType
	}
	event := events.Event{
		Type:      eventType,
		TenantID:  tenantID,
		CompanyID: companyID,
		EntityID:  entityID,
		Payload:   payload,
		Timestamp: time.Now().UTC(),
		DedupKey:  dedupKey,
	}
	if p.Outbox != nil {
		// Surface a dropped alert instead of swallowing it silently — otherwise the
		// monitor reports healthy while the overdue/budget event never reaches the
		// outbox.
		if err := p.Outbox.Enqueue(ctx, event); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "job.erp_monitors.enqueue_failed",
				logging.ErrorAttr(err),
				slog.String("event_type", string(eventType)),
				slog.String("entity_id", entityID))
			return err
		}
		return nil
	}
	p.Bus.Publish(ctx, event)
	return nil
}

// expireRecord commits a record's expiry together with its event. The scan
// lists only active records, so an expiry saved without its event would never
// be announced.
func expireRecord(ctx context.Context, repo entitystore.EntityRepository, txs dbpkg.TxManager, entity, id, status string, publish func(context.Context) error) error {
	write := func(ctx context.Context, _ dbpkg.Tx) error {
		if _, err := repo.Update(ctx, entity, id, map[string]any{"status": status}); err != nil {
			return err
		}
		return publish(ctx)
	}
	if txs == nil {
		return write(ctx, nil)
	}
	return txs.WithTx(ctx, write)
}

// overdueDedupKey limits an overdue event to one per record and day (the
// company's calendar day, passed as the UTC midnight companyday.Date returns):
// the outbox drops a second enqueue of the same key, whichever replica or run
// sends it.
func overdueDedupKey(eventType events.Type, companyID, entityID string, now time.Time) string {
	return string(eventType) + "|" + companyID + "|" + entityID + "|" + now.UTC().Format(time.DateOnly)
}

// unpaidInvoiceStatuses are the posted invoice statuses that still await payment.
var unpaidInvoiceStatuses = []string{"sent", "partially_paid", "overdue"}

// RunERPMonitors scans overdue invoices and tasks, emitting domain events. Budget
// warnings are raised by the budget check of the document that spends.
// pluginEnabled, when non-nil, is called before each domain-specific scan to skip it when the
// owning plugin is disabled for that tenant. Pass nil to run all scans unconditionally (tests).
// txs, when non-nil, commits an escalation or a reminder together with its event.
func RunERPMonitors(ctx context.Context, repo entitystore.EntityRepository, txs dbpkg.TxManager, pub *DomainEventPublisher, pluginEnabled ERPMonitorPluginEnabledFn) bool {
	if repo == nil || pub == nil {
		return false
	}
	hadFailures := false
	listFilters := pagination.IncludeTotal(map[string]any{"include_archived": true})

	isPluginEnabled := func(tctx context.Context, tenantID, pluginID string) bool {
		if pluginEnabled == nil {
			return true
		}
		return pluginEnabled(tctx, tenantID, pluginID)
	}

	var tenantOffset int32
	for {
		tenants, tenantTotal, err := repo.List(ctx, "Tenant", listFilters, erpMonitorsPageSize, tenantOffset)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "job.erp_monitors.list_tenants_failed", logging.ErrorAttr(err))
			return true
		}
		for _, row := range tenants {
			tid := conv.AsString(row["id"])
			if tid == "" {
				continue
			}
			tctx := tenant.WithScope(ctx, tenant.Scope{TenantID: tid})
			var companyOffset int32
			for {
				companies, companyTotal, err := repo.List(tctx, "Company", listFilters, erpMonitorsPageSize, companyOffset)
				if err != nil {
					logging.InfraEvent(
						tctx, slog.LevelWarn, "job.erp_monitors.list_companies_failed",
						slog.String("job_key", "erp-domain-monitors"),
						slog.String("tenant_id", tid),
						logging.ErrorAttr(err),
					)
					hadFailures = true
					break
				}
				for _, crow := range companies {
					cid := conv.AsString(crow["id"])
					if cid == "" {
						continue
					}
					scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tid, CompanyID: cid})
					// Gate each domain scan by plugin enablement so a tenant without the
					// owning plugin enabled never receives spurious overdue events.
					// "Overdue" is a statement about the company's calendar: its
					// day, not the server's, decides it.
					loc := companyday.LocationNamed(conv.AsString(crow["timezone"]))
					if isPluginEnabled(scoped, tid, "finance") {
						hadFailures = scanOverdueInvoices(scoped, repo, pub, loc) || hadFailures
					}
					if isPluginEnabled(scoped, tid, "promotions") {
						hadFailures = scanExpiredPromotions(scoped, repo, txs, pub, loc) || hadFailures
					}
					if isPluginEnabled(scoped, tid, "memberships") {
						hadFailures = scanExpiredMemberships(scoped, repo, txs, pub, loc) || hadFailures
					}
					// The task/tasks entity is owned by the "system" plugin (see
					// modules/system/plugin.go). Gate on "system", not "tasks" (not a
					// plugin id — using it makes the host log "unknown plugin" and
					// silently skips the scan for every tenant).
					if isPluginEnabled(scoped, tid, "system") {
						hadFailures = scanOverdueTasks(scoped, repo, pub, loc) || hadFailures
						hadFailures = scanApprovalEscalations(scoped, repo, txs, time.Now()) || hadFailures
						hadFailures = scanApprovalReminders(scoped, repo, txs, time.Now()) || hadFailures
					}
				}
				companyOffset += erpMonitorsPageSize
				if int64(companyOffset) >= companyTotal || len(companies) == 0 {
					break
				}
			}
		}
		tenantOffset += erpMonitorsPageSize
		if int64(tenantOffset) >= tenantTotal || len(tenants) == 0 {
			break
		}
	}
	return hadFailures
}

// dueDayPassed reports whether the calendar day of due, read in the company's
// time zone, is before the company's today. An invoice due today is not
// overdue until the day is over where the company is.
func dueDayPassed(due, now time.Time, loc *time.Location) bool {
	return companyday.Date(due, loc).Before(companyday.Date(now, loc))
}

// taskPastDue reports whether a task's due time has passed. A due value with no
// time of day (midnight, in UTC or in the company's zone) names a day: the task
// is overdue once that day is over for the company. Any other value is an instant.
func taskPastDue(due, now time.Time, loc *time.Location) bool {
	if loc == nil {
		loc = time.UTC
	}
	atMidnight := func(t time.Time) bool {
		h, m, sec := t.Clock()
		return h == 0 && m == 0 && sec == 0
	}
	if atMidnight(due.UTC()) || atMidnight(due.In(loc)) {
		return dueDayPassed(due, now, loc)
	}
	return due.Before(now)
}

// scanOverdueInvoices emits invoice.overdue for every unpaid invoice whose due
// day has passed on the company's calendar (loc), once per record and company day.
func scanOverdueInvoices(ctx context.Context, repo entitystore.EntityRepository, pub *DomainEventPublisher, loc *time.Location) bool {
	sc := tenant.FromContext(ctx)
	now := time.Now()
	today := companyday.Date(now, loc)
	filters := pagination.IncludeTotal(map[string]any{"status": map[string]any{"$in": unpaidInvoiceStatuses}})
	hadFailures := false
	var offset int32
	for {
		rows, total, err := repo.List(ctx, "Invoice", filters, erpMonitorsPageSize, offset)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.erp_monitors.list_invoices_failed",
				slog.String("job_key", "erp-domain-monitors"),
				slog.String("tenant_id", sc.TenantID),
				slog.String("company_id", sc.CompanyID),
				logging.ErrorAttr(err),
			)
			return true
		}
		for _, row := range rows {
			due := parseDateField(row["due_at"])
			if due.IsZero() || !dueDayPassed(due, now, loc) {
				continue
			}
			id := conv.AsString(row["id"])
			if id == "" || strings.HasSuffix(conv.AsString(row["invoice_type"]), "credit_note") {
				// A credit note is owed to the customer (or by the supplier): nothing to collect.
				continue
			}
			if err := pub.publish(ctx, events.InvoiceOverdue, sc.TenantID, sc.CompanyID, id, "Invoice",
				overdueDedupKey(events.InvoiceOverdue, sc.CompanyID, id, today), map[string]any{
					"due_date": due.Format(time.RFC3339),
					"amount":   conv.ToFloat64(row["total"]),
					// A supplier bill (purchase) is overdue to pay, an invoice
					// to collect.
					"invoice_type":   conv.AsString(row["invoice_type"]),
					"invoice_number": conv.AsString(row["invoice_number"]),
					"customer_name":  conv.AsString(row["customer_name"]),
					"balance_due":    conv.ToFloat64(row["balance_due"]),
					"customer_id":    conv.AsString(row["customer_id"]),
					"supplier_id":    conv.AsString(row["supplier_id"]),
				}); err != nil {
				hadFailures = true
			}
		}
		offset += erpMonitorsPageSize
		if int64(offset) >= total || len(rows) == 0 {
			break
		}
	}
	return hadFailures
}

// scanOverdueTasks emits task.overdue for every open task past its due time
// (taskPastDue), once per record and company day.
func scanOverdueTasks(ctx context.Context, repo entitystore.EntityRepository, pub *DomainEventPublisher, loc *time.Location) bool {
	sc := tenant.FromContext(ctx)
	now := time.Now()
	today := companyday.Date(now, loc)
	hadFailures := false
	var offset int32
	for {
		rows, total, err := repo.List(ctx, "Task", pagination.IncludeTotal(nil), erpMonitorsPageSize, offset)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.erp_monitors.list_tasks_failed",
				slog.String("job_key", "erp-domain-monitors"),
				slog.String("tenant_id", sc.TenantID),
				slog.String("company_id", sc.CompanyID),
				logging.ErrorAttr(err),
			)
			return true
		}
		for _, row := range rows {
			status := strings.ToLower(conv.AsString(row["status"]))
			if status == "completed" || status == "cancelled" || status == "done" {
				continue
			}
			due := parseDateField(row["due_at"])
			if due.IsZero() || !taskPastDue(due, now, loc) {
				continue
			}
			id := conv.AsString(row["id"])
			if id == "" {
				continue
			}
			if err := pub.publish(ctx, events.TaskOverdue, sc.TenantID, sc.CompanyID, id, "Task",
				overdueDedupKey(events.TaskOverdue, sc.CompanyID, id, today), map[string]any{
					"due_date": due.Format(time.RFC3339),
					"title":    conv.AsString(row["title"]),
				}); err != nil {
				hadFailures = true
			}
		}
		offset += erpMonitorsPageSize
		if int64(offset) >= total || len(rows) == 0 {
			break
		}
	}
	return hadFailures
}

// scanExpiredPromotions transitions active promotions whose ends_at has passed
// (using the same company-calendar rule as taskPastDue) to expired and emits
// promotion.expired once per promotion and company day. Candidates are
// collected before mutating status so offset pagination never skips rows.
func scanExpiredPromotions(ctx context.Context, repo entitystore.EntityRepository, txs dbpkg.TxManager, pub *DomainEventPublisher, loc *time.Location) bool {
	sc := tenant.FromContext(ctx)
	now := time.Now()
	today := companyday.Date(now, loc)
	filters := pagination.IncludeTotal(map[string]any{"status": "active"})
	type expiredPromo struct {
		id, name string
		endsAt   time.Time
	}
	var toExpire []expiredPromo
	var offset int32
	for {
		rows, total, err := repo.List(ctx, "Promotion", filters, erpMonitorsPageSize, offset)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.erp_monitors.list_promotions_failed",
				slog.String("job_key", "erp-domain-monitors"),
				slog.String("tenant_id", sc.TenantID),
				slog.String("company_id", sc.CompanyID),
				logging.ErrorAttr(err),
			)
			return true
		}
		for _, row := range rows {
			endsAt := parseDateField(row["ends_at"])
			if endsAt.IsZero() || !taskPastDue(endsAt, now, loc) {
				continue
			}
			id := conv.AsString(row["id"])
			if id == "" {
				continue
			}
			toExpire = append(toExpire, expiredPromo{
				id:     id,
				name:   conv.AsString(row["name"]),
				endsAt: endsAt,
			})
		}
		offset += erpMonitorsPageSize
		if int64(offset) >= total || len(rows) == 0 {
			break
		}
	}
	hadFailures := false
	for _, item := range toExpire {
		err := expireRecord(ctx, repo, txs, "Promotion", item.id, "expired", func(ctx context.Context) error {
			return pub.publish(ctx, events.PromotionExpired, sc.TenantID, sc.CompanyID, item.id, "Promotion",
				overdueDedupKey(events.PromotionExpired, sc.CompanyID, item.id, today), map[string]any{
					"id":            item.id,
					"name":          item.name,
					"status":        "expired",
					"ends_at":       item.endsAt.Format(time.RFC3339),
					"record_change": "updated",
					"old_status":    "active",
					"new_status":    "expired",
				})
		})
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.erp_monitors.expire_promotion_failed",
				slog.String("job_key", "erp-domain-monitors"),
				slog.String("tenant_id", sc.TenantID),
				slog.String("company_id", sc.CompanyID),
				slog.String("promotion_id", item.id),
				logging.ErrorAttr(err),
			)
			hadFailures = true
		}
	}
	return hadFailures
}

// scanExpiredMemberships moves active Member rows whose expires_at has passed
// (using the same company-calendar rule as taskPastDue) to inactive — the
// terminal non-suspended status in memberships — and publishes
// entity.status_changed once per member and company day. Candidates are
// collected before mutating status so offset pagination never skips rows.
func scanExpiredMemberships(ctx context.Context, repo entitystore.EntityRepository, txs dbpkg.TxManager, pub *DomainEventPublisher, loc *time.Location) bool {
	sc := tenant.FromContext(ctx)
	now := time.Now()
	today := companyday.Date(now, loc)
	filters := pagination.IncludeTotal(map[string]any{"status": "active"})
	type expiredMember struct {
		id, customerID string
		expiresAt      time.Time
	}
	var toExpire []expiredMember
	var offset int32
	for {
		rows, total, err := repo.List(ctx, "Member", filters, erpMonitorsPageSize, offset)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.erp_monitors.list_members_failed",
				slog.String("job_key", "erp-domain-monitors"),
				slog.String("tenant_id", sc.TenantID),
				slog.String("company_id", sc.CompanyID),
				logging.ErrorAttr(err),
			)
			return true
		}
		for _, row := range rows {
			expiresAt := parseDateField(row["expires_at"])
			if expiresAt.IsZero() || !taskPastDue(expiresAt, now, loc) {
				continue
			}
			id := conv.AsString(row["id"])
			if id == "" {
				continue
			}
			toExpire = append(toExpire, expiredMember{
				id:         id,
				customerID: conv.AsString(row["customer_id"]),
				expiresAt:  expiresAt,
			})
		}
		offset += erpMonitorsPageSize
		if int64(offset) >= total || len(rows) == 0 {
			break
		}
	}
	hadFailures := false
	for _, item := range toExpire {
		err := expireRecord(ctx, repo, txs, "Member", item.id, "inactive", func(ctx context.Context) error {
			return pub.publish(ctx, events.EntityStatusChanged, sc.TenantID, sc.CompanyID, item.id, "Member",
				overdueDedupKey(events.EntityStatusChanged, sc.CompanyID, "Member:"+item.id, today), map[string]any{
					"id":            item.id,
					"customer_id":   item.customerID,
					"status":        "inactive",
					"expires_at":    item.expiresAt.Format(time.RFC3339),
					"reason":        "membership_expired",
					"record_change": "updated",
					"old_status":    "active",
					"new_status":    "inactive",
				})
		})
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.erp_monitors.expire_member_failed",
				slog.String("job_key", "erp-domain-monitors"),
				slog.String("tenant_id", sc.TenantID),
				slog.String("company_id", sc.CompanyID),
				slog.String("member_id", item.id),
				logging.ErrorAttr(err),
			)
			hadFailures = true
		}
	}
	return hadFailures
}

func parseDateField(v any) time.Time {
	switch t := v.(type) {
	case time.Time:
		return t.UTC()
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return time.Time{}
		}
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z07:00", "2006-01-02"} {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed.UTC()
			}
		}
	}
	return time.Time{}
}

// StartERPMonitorsJob runs ERP domain monitor scans on an interval.
// pluginEnabled, when non-nil, skips domain-specific scans when the owning plugin is disabled
// for a given tenant. Pass nil to run all scans unconditionally (e.g. in tests).
func StartERPMonitorsJob(
	ctx context.Context,
	db dbpkg.Pool,
	repo entitystore.EntityRepository,
	txs dbpkg.TxManager,
	pub *DomainEventPublisher,
	interval time.Duration,
	health *JobHealthStore,
	pluginEnabled ERPMonitorPluginEnabledFn,
) {
	if interval <= 0 {
		interval = time.Hour
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	// One replica per tick (advisory lock; db nil in tests runs unlocked).
	// Escalations and reminders read a request and then update it: two
	// replicas scanning at once would both notify.
	run := func() {
		_, err := withJobLock(ctx, db, "erp-domain-monitors", AdvisoryLockKeyERPMonitors, func(lockCtx context.Context) {
			hadFailures := RunERPMonitors(lockCtx, repo, txs, pub, pluginEnabled)
			if health != nil {
				if hadFailures {
					health.RecordFailure("erp-domain-monitors")
				} else {
					health.RecordSuccess("erp-domain-monitors")
				}
			}
		})
		if err != nil {
			recordJobLockFailure(ctx, "erp-domain-monitors", err, health)
		}
	}
	recoverTick(ctx, "job.erp_monitors.tick", run)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			recoverTick(ctx, "job.erp_monitors.tick", run)
		}
	}
}
