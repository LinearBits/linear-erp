package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var _ plugincaps.CustomerTicketsPort = (*Service)(nil)

// customerTicketsSQL is what a customer may read of their tickets: not one
// marked internal, and not one of another desk that shares the table.
const customerTicketsSQL = `SELECT t.id, COALESCE(t.ticket_number, ''), COALESCE(NULLIF(btrim(t.subject), ''), 'Support request'), t.status,
		COALESCE(t.opened_at, t.created_at)
	FROM tickets t
	WHERE t.tenant_id = $1 AND t.company_id = $2 AND t.customer_id = $3 AND t.ticket_origin = '` + erpTicketOrigin + `'
		AND NOT t.is_internal AND NOT COALESCE(t.archived, false) AND NOT COALESCE(t.voided, false)`

func scanCustomerTicket(row pgx.CollectableRow) (plugincaps.CustomerTicket, error) {
	var t plugincaps.CustomerTicket
	return t, row.Scan(&t.ID, &t.Number, &t.Subject, &t.Status, &t.OpenedAt)
}

// CustomerTickets lists the customer's tickets, newest first.
func (s *Service) CustomerTickets(ctx context.Context, customerID string) ([]plugincaps.CustomerTicket, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, customerTicketsSQL+` ORDER BY t.created_at DESC, t.id LIMIT $4`,
		scope.TenantID, scope.CompanyID, customerID, plugincaps.CustomerPageRows)
	if err != nil {
		return nil, fmt.Errorf("list a customer's tickets: %w", err)
	}
	out, err := pgx.CollectRows(rows, scanCustomerTicket)
	if err != nil {
		return nil, fmt.Errorf("list a customer's tickets: %w", err)
	}
	return out, nil
}

// CustomerTicket is one of them with the last answers given, oldest first. Notes between
// colleagues are left out, and so is the description: staff write it for each
// other and it was never sent to the customer.
func (s *Service) CustomerTicket(ctx context.Context, customerID, id string) (*plugincaps.CustomerTicket, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, customerTicketsSQL+` AND t.id = $4`, scope.TenantID, scope.CompanyID, customerID, id)
	if err != nil {
		return nil, fmt.Errorf("read a customer's ticket: %w", err)
	}
	ticket, err := pgx.CollectExactlyOneRow(rows, scanCustomerTicket)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFoundMsg("This ticket is not available.")
	}
	if err != nil {
		return nil, fmt.Errorf("read a customer's ticket: %w", err)
	}
	rows, err = db.Querier(ctx, s.deps.DB).Query(ctx, `SELECT c.created_at, c.author_role = 'reporter', COALESCE(c.body, '')
		FROM ticket_comments c
		WHERE c.tenant_id = $1 AND c.company_id = $2 AND c.ticket_id = $3 AND c.author_role IN ('operator', 'reporter')
			AND c.internal IS NOT TRUE AND c.archived IS NOT TRUE AND c.voided IS NOT TRUE AND c.status <> 'archived'
		ORDER BY c.created_at DESC, c.id LIMIT 200`, scope.TenantID, scope.CompanyID, ticket.ID)
	if err != nil {
		return nil, fmt.Errorf("read the answers on a ticket: %w", err)
	}
	ticket.Messages, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (plugincaps.CustomerTicketMessage, error) {
		var m plugincaps.CustomerTicketMessage
		return m, row.Scan(&m.At, &m.Mine, &m.Text)
	})
	if err != nil {
		return nil, fmt.Errorf("read the answers on a ticket: %w", err)
	}
	slices.Reverse(ticket.Messages)
	return &ticket, nil
}
