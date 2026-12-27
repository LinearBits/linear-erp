package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RecurringInvoiceNotification is the type of the notice that a recurring
// invoice could not be made.
const RecurringInvoiceNotification = "recurring_invoice"

const (
	recurringPageSize = 200
	// recurringPerRun is how many missed dates of one schedule a run makes up
	// for; the next run goes on from there.
	recurringPerRun = 24
)

// The horizon is tomorrow in UTC, so today is covered in every timezone. The
// exact day is checked under the row's lock.
const dueRecurringInvoicesSQL = `
SELECT r.id, r.tenant_id::text, r.company_id
FROM recurring_invoices r
JOIN tenants t ON t.id = r.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
JOIN companies c ON c.id = r.company_id AND c.tenant_id = r.tenant_id
  AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
WHERE r.status = 'active' AND r.deleted_at IS NULL AND r.next_date <= $1::date AND r.id > $2
ORDER BY r.id
LIMIT $3`

type recurringRef struct {
	id    string
	scope tenant.Scope
}

// MakeDueInvoices makes the invoices every company's schedules have due.
// enabled, when set, skips companies without sales or finance. One that fails
// does not stop the others.
func (s *RecurringInvoices) MakeDueInvoices(ctx context.Context, pool db.Pool, enabled func(ctx context.Context, tenantID, pluginID string) bool) error {
	horizon := s.deps.Now(ctx).UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	on := map[tenant.Scope]bool{}
	failed, after := 0, ""
	for {
		page, err := listDueRecurring(ctx, pool, horizon, after)
		if err != nil {
			return fmt.Errorf("list due recurring invoices: %w", err)
		}
		for _, ref := range page {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if _, seen := on[ref.scope]; !seen {
				on[ref.scope] = pluginkit.CompanyHasApps(ctx, enabled, ref.scope.TenantID, ref.scope.CompanyID, "sales", "finance")
			}
			if !on[ref.scope] {
				continue
			}
			if err := s.makeDue(tenant.WithScope(ctx, ref.scope), ref.id); err != nil {
				failed++
				logging.InfraEvent(ctx, slog.LevelError, "sales.recurring_invoice.failed", logging.ErrorAttr(err),
					slog.String("tenant_id", ref.scope.TenantID), slog.String("company_id", ref.scope.CompanyID), slog.String("recurring_invoice_id", ref.id))
			}
		}
		if len(page) < recurringPageSize {
			break
		}
		after = page[len(page)-1].id
	}
	if failed > 0 {
		return fmt.Errorf("%d recurring invoice(s) failed", failed)
	}
	return nil
}

func listDueRecurring(ctx context.Context, pool db.Pool, horizon, after string) ([]recurringRef, error) {
	rows, err := pool.Query(tenant.BypassContext(ctx), dueRecurringInvoicesSQL, horizon, after, recurringPageSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []recurringRef
	for rows.Next() {
		var ref recurringRef
		if err := rows.Scan(&ref.id, &ref.scope.TenantID, &ref.scope.CompanyID); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

// makeDue makes the scoped company's schedule's invoices that are due, each in
// its own transaction.
func (s *RecurringInvoices) makeDue(ctx context.Context, id string) error {
	for range recurringPerRun {
		made, err := s.MakeNextInvoice(ctx, id)
		if err != nil || !made {
			return err
		}
	}
	return nil
}

// MakeNextInvoice makes the invoice the schedule has due, if it has one: the
// invoice, the record of it, the next date and the request to email it are one
// transaction under the schedule's lock, so no date is billed twice. An invoice
// that is refused (a blocked customer, a product that ran out) leaves the
// schedule where it was, says why on it, and is tried again.
func (s *RecurringInvoices) MakeNextInvoice(ctx context.Context, id string) (made bool, err error) {
	var due time.Time
	err = s.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		made = false
		row, err := entityplugin.LockRow(ctx, s.deps.CRUD, types.EntityRecurringInvoice, id)
		if apperr.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		today := s.today(ctx, conv.AsString(row["company_id"]))
		if due, err = entityplugin.ParseDateOnly(row["next_date"], "next_date"); err != nil {
			return err
		}
		if entityplugin.StatusOf(row) != types.RecurringInvoiceActive || due.After(today) {
			return nil
		}
		creator := s.invoices()
		if creator == nil {
			return apperr.ServiceUnavailable("invoice service is not registered")
		}
		payload := recurringInvoicePayload(row, today)
		if err := s.repeatSource(ctx, row, payload, due); err != nil {
			return err
		}
		invoice, err := creator.Create(audit.OnlyCommitted(ctx), payload)
		if err != nil {
			return fmt.Errorf("make the invoice of %s: %w", due.Format(time.DateOnly), err)
		}
		invoiceID := conv.AsString(invoice["id"])
		if err := s.runs.Record(ctx, id, due, invoiceID); err != nil {
			return err
		}
		patch := map[string]any{"last_invoice_id": invoiceID, "last_run_on": today.Format(time.DateOnly), "problem": nil}
		next := nextRecurringDay(due, conv.AsString(row["frequency"]), int(conv.ToFloat64(row["anchor_day"])))
		patch["next_date"] = next.Format(time.DateOnly)
		if end, ok, err := optionalDay(row["end_date"], "end_date"); err != nil {
			return err
		} else if ok && next.After(end) {
			patch["status"] = types.RecurringInvoiceEnded
		}
		if _, err := s.crud.Update(context.WithValue(ctx, recurringRunKey{}, true), id, patch); err != nil {
			return err
		}
		made = true
		if s.emails == nil || !conv.ToBool(row["auto_email"]) || !conv.ToBool(row["auto_issue"]) {
			return nil
		}
		return s.emails.Queue(ctx, invoiceID, conv.AsString(row["created_by_id"]))
	})
	if err != nil && apperr.IsClientStatus(err) {
		return false, s.refused(ctx, id, due, sentence(apperr.ClientMessage(err)))
	}
	return made && err == nil, err
}

// recurringInvoicePayload is the next invoice, dated on the day it is made (one
// that is late is not dated back). It belongs to whoever set the schedule up.
func recurringInvoicePayload(row map[string]any, today time.Time) map[string]any {
	payload := map[string]any{
		"invoice_type": "sales", "status": "draft", "invoice_date": today,
		"customer_id": row["customer_id"], "items": row["items"],
	}
	if conv.ToBool(row["auto_issue"]) {
		payload["status"], payload["issued_at"] = "sent", today
	}
	for _, field := range []string{"discount", "currency", "payment_terms", "reference", "notes", "terms", "warehouse_id", "created_by_id", salesperson.Field} {
		if v := row[field]; v != nil && v != "" {
			payload[field] = v
		}
	}
	return payload
}

// repeatSource gives the next invoice what the one it repeats says about its
// books: the service period its revenue is earned over, and its cost center.
func (s *RecurringInvoices) repeatSource(ctx context.Context, row, payload map[string]any, due time.Time) error {
	sourceID := conv.AsString(row["source_invoice_id"])
	if sourceID == "" {
		return nil
	}
	source, err := s.deps.CRUD.Get(ctx, "Invoice", sourceID)
	if err != nil && !apperr.IsNotFound(err) {
		return fmt.Errorf("load the invoice that repeats: %w", err)
	}
	if source == nil {
		return nil
	}
	nextServicePeriod(source, payload, conv.AsString(row["frequency"]), due)
	return s.keepCostCenter(ctx, source, row, payload)
}

// nextServicePeriod moves the service period of the invoice that repeats on by
// the whole steps of the schedule between it and the one due.
func nextServicePeriod(source, payload map[string]any, frequency string, due time.Time) {
	issued, errIssued := entityplugin.ParseDateOnly(source["invoice_date"], "invoice_date")
	start, errStart := entityplugin.ParseDateOnly(source["service_period_start"], "service_period_start")
	end, errEnd := entityplugin.ParseDateOnly(source["service_period_end"], "service_period_end")
	if errIssued != nil || errStart != nil || errEnd != nil {
		return
	}
	steps := recurringSteps(issued, due, frequency)
	payload["revenue_recognition"] = source["revenue_recognition"]
	payload["service_period_start"] = afterRecurringSteps(start, frequency, steps).Format(time.DateOnly)
	payload["service_period_end"] = afterRecurringSteps(end.AddDate(0, 0, 1), frequency, steps).AddDate(0, 0, -1).Format(time.DateOnly)
}

// keepCostCenter books the next invoice where the one it repeats is booked. One
// that ships from another warehouse since, or whose cost center is closed, is
// booked as any new invoice is.
func (s *RecurringInvoices) keepCostCenter(ctx context.Context, source, row, payload map[string]any) error {
	centerID := conv.AsString(source["cost_center_id"])
	if centerID == "" || conv.AsString(source["warehouse_id"]) != conv.AsString(row["warehouse_id"]) {
		return nil
	}
	center, err := s.deps.CRUD.Get(ctx, "CostCenter", centerID)
	if err != nil && !apperr.IsNotFound(err) {
		return fmt.Errorf("load the cost center of the invoice that repeats: %w", err)
	}
	if entityplugin.StatusOf(center) == "active" && !conv.ToBool(center["archived"]) {
		payload["cost_center_id"] = centerID
	}
	return nil
}

// refused says on the schedule why the invoice due on that day was not made,
// and tells whoever set it up the first time.
func (s *RecurringInvoices) refused(ctx context.Context, id string, due time.Time, problem string) error {
	return s.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		row, err := entityplugin.LockRow(ctx, s.deps.CRUD, types.EntityRecurringInvoice, id)
		if err != nil {
			return err
		}
		still, err := entityplugin.ParseDateOnly(row["next_date"], "next_date")
		if err != nil || !still.Equal(due) || entityplugin.StatusOf(row) != types.RecurringInvoiceActive {
			return err
		}
		before := conv.AsString(row["problem"])
		if before == problem {
			return nil
		}
		if _, err := s.crud.Update(context.WithValue(ctx, recurringRunKey{}, true), id, map[string]any{"problem": problem}); err != nil {
			return err
		}
		owner, notes := strings.TrimSpace(conv.AsString(row["created_by_id"])), crud.Get("Notification")
		if before != "" || owner == "" || notes == nil {
			return nil
		}
		_, err = notes.Create(ctx, map[string]any{
			"auth_user_id": owner, "type": RecurringInvoiceNotification, "priority": "normal",
			"title":   "Recurring invoice " + conv.AsString(row["name"]) + " was not made",
			"message": problem, "action_url": "/sales/recurring?record=" + id,
		})
		return err
	})
}
