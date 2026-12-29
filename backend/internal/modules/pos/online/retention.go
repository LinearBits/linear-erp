package online

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// contactDays is how long a finished order keeps who ordered it.
	contactDays = 90
	forgetBatch = 500
)

// ForgetGuests empties the name, phone, email, address and notes of orders finished
// more than 90 days ago, and what their kitchen tickets say about the guest.
// What was sold stays. An order nobody finished and nobody touched for as long
// is over: it is closed with them, and what its guest paid online is owed back,
// which keeps it on the tills' list until somebody gives it back. ctx reads
// across tenants: it is the retention job's.
func ForgetGuests(ctx context.Context, pool db.Pool) error {
	const forgetGuestsSQL = `WITH old AS (
				SELECT id FROM online_orders WHERE (finished_at < now() - make_interval(days => $1) AND phone <> '')
					OR (finished_at IS NULL AND updated_at < now() - make_interval(days => $1))
				ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED
			), forgotten AS (
				UPDATE online_orders o SET
					status = CASE WHEN o.finished_at IS NULL THEN 'cancelled' ELSE o.status END,
					reason = CASE WHEN o.finished_at IS NULL THEN 'Nobody finished this order.' ELSE o.reason END,
					refund_due_amount = CASE WHEN o.finished_at IS NULL THEN o.paid_amount - o.refunded_amount - o.sale_paid_amount
						ELSE o.refund_due_amount END,
					finished_at = COALESCE(o.finished_at, now()), guest_name = '', phone = '', address = '', note = '',
					email = '', link_token_sealed = '',
					lines = (SELECT COALESCE(jsonb_agg(l - 'note'), '[]'::jsonb) FROM jsonb_array_elements(o.lines) l)
				FROM old WHERE o.id = old.id RETURNING o.tenant_id, o.company_id, o.kitchen_ticket_id
			), cleared_kitchen_tickets AS (
				UPDATE pos_kitchen_tickets t SET notes = '' FROM forgotten f
				WHERE t.tenant_id = f.tenant_id AND t.company_id = f.company_id AND t.id = f.kitchen_ticket_id
				RETURNING t.tenant_id, t.company_id, t.id
			)
			SELECT tenant_id::text, company_id, id FROM cleared_kitchen_tickets`
	for {
		rows, err := pool.Query(ctx, forgetGuestsSQL, contactDays, forgetBatch)
		if err != nil {
			return fmt.Errorf("empty the contact details of old online orders: %w", err)
		}
		type forgottenRow struct{ tenantID, companyID, ticketID string }
		var batch []forgottenRow
		for rows.Next() {
			var r forgottenRow
			if scanErr := rows.Scan(&r.tenantID, &r.companyID, &r.ticketID); scanErr != nil {
				rows.Close()
				return fmt.Errorf("read forgotten online order row: %w", scanErr)
			}
			batch = append(batch, r)
		}
		rowsErr := rows.Err()
		rows.Close()
		if rowsErr != nil {
			return fmt.Errorf("iterate forgotten online orders: %w", rowsErr)
		}
		for _, r := range batch {
			if r.ticketID == "" {
				continue
			}
			wsCtx := tenant.WithScope(rulehooks.Settled(ctx), tenant.Scope{TenantID: r.tenantID, CompanyID: r.companyID})
			if pubErr := crud.PublishUpdated(wsCtx, "POSKitchenTicket", r.ticketID, nil, map[string]any{
				"id": r.ticketID, "tenant_id": r.tenantID, "company_id": r.companyID, "notes": "",
			}); pubErr != nil {
				return fmt.Errorf("announce forgotten kitchen ticket: %w", pubErr)
			}
		}
		if len(batch) < forgetBatch {
			return nil
		}
	}
}
