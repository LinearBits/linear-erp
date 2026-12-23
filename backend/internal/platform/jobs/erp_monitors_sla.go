package jobs

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/supportsla"
	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// supportDesk is a record type with reply and resolution targets.
type supportDesk struct {
	plugin, entity, numberField string
	event                       events.Type
	// replies is false where the record holds no replies: only its resolution
	// has a clock.
	replies bool
}

var supportDesks = []supportDesk{
	{plugin: "tickets", entity: "Ticket", numberField: "ticket_number", event: events.TicketSLABreached, replies: true},
	{plugin: "support", entity: "SupportCase", numberField: "case_number", event: events.SupportCaseSLABreached},
}

// breachedFor is how long after a target passed its miss is still announced. It
// is shorter than the outbox keeps the key that makes the announcement once, so
// a ticket left open for weeks is not announced again every week.
const breachedFor = 6 * 24 * time.Hour

// scanSLABreaches emits an event for every open ticket or case whose first
// reply or resolution is past due, once per record and target: a changed
// priority or rule that moves the target counts as a new one.
func scanSLABreaches(ctx context.Context, repo entitystore.EntityRepository, pub *DomainEventPublisher, desk supportDesk, now time.Time) bool {
	sc := tenant.FromContext(ctx)
	ctx = pagination.WithScan(ctx)
	fields := []string{"id", "subject", "priority", "opened_at", "created_at", "raw_payload", desk.numberField}
	if desk.replies {
		fields = append(fields, "first_response_at", "ticket_origin")
	}
	var late []events.Event
	for offset := int32(0); ; offset += pagination.ScanPageSize {
		page := pagination.SkipTotal(map[string]any{"status": map[string]any{"$in": []string{"open", "pending"}}})
		page["__fields"] = fields
		rows, _, err := repo.List(ctx, desk.entity, page, pagination.ScanPageSize, offset)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "job.erp_monitors.list_support_failed",
				slog.String("job_key", "erp-domain-monitors"),
				slog.String("tenant_id", sc.TenantID),
				slog.String("company_id", sc.CompanyID),
				slog.String("entity", desk.entity),
				logging.ErrorAttr(err),
			)
			return true
		}
		for _, row := range rows {
			late = append(late, desk.breaches(sc, row, now)...)
		}
		if len(rows) < int(pagination.ScanPageSize) {
			break
		}
	}
	return !pub.publishAll(ctx, late)
}

func (d supportDesk) breaches(sc tenant.Scope, row map[string]any, now time.Time) []events.Event {
	id := conv.AsString(row["id"])
	if id == "" {
		return nil
	}
	due := supportsla.Of(row)
	var out []events.Event
	add := func(clock string, at time.Time) {
		if at.IsZero() || !at.Before(now) || now.Sub(at) > breachedFor {
			return
		}
		out = append(out, events.Event{
			Type: d.event, TenantID: sc.TenantID, CompanyID: sc.CompanyID, EntityID: id, Timestamp: now.UTC(),
			DedupKey: string(d.event) + "|" + sc.CompanyID + "|" + id + "|" + clock + "|" + strconv.FormatInt(at.Unix(), 10),
			Payload: map[string]any{
				"entity_type": d.entity, "clock": clock, "due_at": at.UTC().Format(time.RFC3339),
				"number": conv.AsString(row[d.numberField]), "subject": conv.AsString(row["subject"]),
				"priority": conv.AsString(row["priority"]), "escalation_role": due.EscalationRole,
			},
		})
	}
	// A request the host's own support desk answers has no reply recorded here.
	origin := conv.AsString(row["ticket_origin"])
	if d.replies && conv.ToTime(row["first_response_at"]).IsZero() && (origin == "" || origin == "erp") {
		add("first_reply", due.FirstReply)
	}
	add("resolution", due.Resolution)
	return out
}
