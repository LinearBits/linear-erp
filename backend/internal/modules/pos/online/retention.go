package online

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/db"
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
	for {
		tag, err := pool.Exec(ctx, fmt.Sprintf(`WITH old AS (
				SELECT id FROM online_orders WHERE (finished_at < now() - interval '%[1]d days' AND phone <> '')
					OR (finished_at IS NULL AND updated_at < now() - interval '%[1]d days')
				ORDER BY created_at LIMIT %[2]d FOR UPDATE SKIP LOCKED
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
			), tickets AS (
				UPDATE pos_kitchen_tickets t SET notes = '' FROM forgotten f
				WHERE t.tenant_id = f.tenant_id AND t.company_id = f.company_id AND t.id = f.kitchen_ticket_id
			)
			SELECT 1 FROM forgotten`, contactDays, forgetBatch))
		if err != nil {
			return fmt.Errorf("empty the contact details of old online orders: %w", err)
		}
		if tag.RowsAffected() < forgetBatch {
			return nil
		}
	}
}
