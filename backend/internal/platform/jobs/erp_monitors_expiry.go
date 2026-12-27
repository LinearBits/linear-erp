package jobs

import (
	"context"
	"log/slog"
	"maps"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// expireRecord commits a record's expiry together with its event, which tells
// the whole record: a rule on the status and a workflow read more than its id.
// The scan lists only active records, so an expiry saved without its event
// would never be announced.
func expireRecord(ctx context.Context, repo entitystore.EntityRepository, txs dbpkg.TxManager, entity, id, status string, news map[string]any, publish func(context.Context, map[string]any) error) error {
	write := func(ctx context.Context, _ dbpkg.Tx) error {
		row, err := repo.Update(ctx, entity, id, map[string]any{"status": status})
		if err != nil {
			return err
		}
		payload := map[string]any{}
		maps.Copy(payload, row)
		maps.Copy(payload, news)
		return publish(ctx, events.MarkRecordChange(payload, events.RecordUpdated, "active", status))
	}
	if txs == nil {
		return write(ctx, nil)
	}
	return txs.WithTx(ctx, write)
}

// keptByRule reports whether a rule of the company refused a record's expiry.
// The record then stays as it is, and the run did not fail.
func keptByRule(ctx context.Context, entity, id string, err error) bool {
	if !rulehooks.IsRefusal(err) {
		return false
	}
	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.erp_monitors.kept_by_rule",
		slog.String("job_key", "erp-domain-monitors"),
		slog.String("entity", entity),
		slog.String("entity_id", id),
		logging.ErrorAttr(err),
	)
	return true
}

// scanExpiredPromotions transitions active promotions whose ends_at has passed
// (using the same company-calendar rule as taskPastDue) to expired and emits
// promotion.expired once per promotion and company day. Candidates are
// collected before mutating status so offset pagination never skips rows.
func scanExpiredPromotions(ctx context.Context, repo entitystore.EntityRepository, txs dbpkg.TxManager, pub *DomainEventPublisher, loc *time.Location) bool {
	sc := tenant.FromContext(ctx)
	now := time.Now()
	today := companyday.Date(now, loc)
	type expiredPromo struct {
		id, name string
		endsAt   time.Time
	}
	var toExpire []expiredPromo
	rows, err := listPastDue(ctx, repo, "Promotion", "ends_at", now, map[string]any{"status": "active"}, "name")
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
	hadFailures := false
	for _, item := range toExpire {
		news := map[string]any{
			"id":      item.id,
			"name":    item.name,
			"status":  "expired",
			"ends_at": item.endsAt.Format(time.RFC3339),
		}
		err := expireRecord(ctx, repo, txs, "Promotion", item.id, "expired", news, func(ctx context.Context, payload map[string]any) error {
			return pub.publish(ctx, events.PromotionExpired, sc.TenantID, sc.CompanyID, item.id, "Promotion",
				overdueDedupKey(events.PromotionExpired, sc.CompanyID, item.id, today), payload)
		})
		if err != nil && !keptByRule(ctx, "Promotion", item.id, err) {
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
// entity.status_changed once per member and company day. A member in the days of
// grace that the company's own tier rule gives keeps the membership. Candidates
// are collected before mutating status so offset pagination never skips rows.
func scanExpiredMemberships(ctx context.Context, repo entitystore.EntityRepository, txs dbpkg.TxManager, pub *DomainEventPublisher, loc *time.Location) bool {
	sc := tenant.FromContext(ctx)
	now := time.Now()
	today := companyday.Date(now, loc)
	type expiredMember struct {
		id, customerID string
		expiresAt      time.Time
	}
	var toExpire []expiredMember
	rows, err := listPastDue(ctx, repo, "Member", "expires_at", now, map[string]any{"status": "active"}, "customer_id", "membership_tier_id")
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
	hadFailures := false
	failed := func(id string, err error) {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "job.erp_monitors.expire_member_failed",
			slog.String("job_key", "erp-domain-monitors"),
			slog.String("tenant_id", sc.TenantID),
			slog.String("company_id", sc.CompanyID),
			slog.String("member_id", id),
			logging.ErrorAttr(err),
		)
		hadFailures = true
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
		days := int(today.Sub(companyday.OfDocument(expiresAt, loc)).Hours() / 24)
		if kept, err := membershiprule.InGrace(ctx, repo, row, days); err != nil {
			failed(id, err)
			continue
		} else if kept {
			continue
		}
		toExpire = append(toExpire, expiredMember{
			id:         id,
			customerID: conv.AsString(row["customer_id"]),
			expiresAt:  expiresAt,
		})
	}
	for _, item := range toExpire {
		news := map[string]any{
			"id":          item.id,
			"customer_id": item.customerID,
			"status":      "inactive",
			"expires_at":  item.expiresAt.Format(time.RFC3339),
			"reason":      "membership_expired",
		}
		err := expireRecord(ctx, repo, txs, "Member", item.id, "inactive", news, func(ctx context.Context, payload map[string]any) error {
			return pub.publish(ctx, events.EntityStatusChanged, sc.TenantID, sc.CompanyID, item.id, "Member",
				overdueDedupKey(events.EntityStatusChanged, sc.CompanyID, "Member:"+item.id, today), payload)
		})
		if err != nil && !keptByRule(ctx, "Member", item.id, err) {
			failed(item.id, err)
		}
	}
	return hadFailures
}
