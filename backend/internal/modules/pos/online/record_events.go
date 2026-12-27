package online

import (
	"context"
	"fmt"
	"reflect"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// untold are the columns the company's workflows never read: what opens an
// order, what only the page and the till reckon with, and what its guest typed,
// which is forgotten after contactDays while the history of a workflow may be
// kept for good.
var untold = []string{
	"secret_hash", "request_hash", "link_token_sealed", "pay_expires_at", "sale_paid_amount", "prices_include_tax", "updated_at",
	"guest_name", "phone", "email", "address", "note",
}

// waits reports an order that waits for its guest to pay (unpaidSQL). No till
// has it yet, and most of them never arrive.
func (o *Order) waits() bool { return o.PayState == payAwaiting }

// publish tells the company's workflows what became of an order, in the
// transaction that changed it. before is how it stood, nil for a new one. One
// that waits for its payment is told as new once that arrived, and not at all
// when it never does.
func (s *Service) publish(ctx context.Context, id string, before *Order) error {
	now, err := s.load(ctx, id, false)
	if err != nil {
		return err
	}
	if now.waits() || reflect.DeepEqual(before, now) || (before != nil && before.waits() && now.Status == statusCancelled) {
		return nil
	}
	scope := tenant.FromContext(ctx)
	var row map[string]any
	if err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT to_jsonb(o) - $4::text[] FROM online_orders o
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, now.ID, untold).Scan(&row); err != nil {
		return fmt.Errorf("read an online order for the workflows: %w", err)
	}
	lines, _ := row["lines"].([]any)
	for _, line := range lines {
		if line, ok := line.(map[string]any); ok {
			delete(line, "note")
		}
	}
	if before == nil || before.waits() {
		return crud.PublishCreated(ctx, orderEntity, now.ID, row)
	}
	return crud.PublishUpdated(ctx, orderEntity, now.ID, map[string]any{"status": before.Status}, row)
}
