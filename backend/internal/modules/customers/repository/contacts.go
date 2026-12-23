package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Contact is one person to speak to at a customer.
type Contact struct {
	ID           string    `json:"id"`
	CustomerID   string    `json:"customer_id"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	GetsInvoices bool      `json:"gets_invoices"`
	UpdatedAt    time.Time `json:"updated_at"`
}

const contactColumns = `id, customer_id, name, role, email, phone, gets_invoices, updated_at`

// LockCustomer holds the customer for the rest of the transaction, so that two
// saves about them follow each other. It writes the row: a transaction that
// only waited for it would go on reading what it saw before, one that meets a
// write runs again.
func (r *PostgresRepository) LockCustomer(ctx context.Context, customerID string) error {
	scope := tenant.FromContext(ctx)
	_, err := db.Querier(ctx, r.Pool).Exec(ctx, `
		UPDATE customers SET updated_at = updated_at WHERE tenant_id = $1 AND company_id = $2 AND id = $3`,
		scope.TenantID, scope.CompanyID, customerID)
	return err
}

// Contacts lists the people at the customer, the first added first.
func (r *PostgresRepository) Contacts(ctx context.Context, customerID string) ([]Contact, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		SELECT `+contactColumns+` FROM customer_contacts
		 WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3
		 ORDER BY created_at, id`, scope.TenantID, scope.CompanyID, customerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Contact])
}

// SaveContact adds c, or changes the one with its id; found is false when the
// customer has no contact with that id.
func (r *PostgresRepository) SaveContact(ctx context.Context, c *Contact) (found bool, err error) {
	scope := tenant.FromContext(ctx)
	query, args := `
		INSERT INTO customer_contacts (tenant_id, company_id, customer_id, name, role, email, phone, gets_invoices, created_by_id, updated_by_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), NULLIF($9, ''), clock_timestamp())
		RETURNING `+contactColumns,
		[]any{scope.TenantID, scope.CompanyID, c.CustomerID, c.Name, c.Role, c.Email, c.Phone, c.GetsInvoices, scope.UserID}
	if c.ID != "" {
		query, args = `
		UPDATE customer_contacts SET name = $4, role = $5, email = $6, phone = $7, gets_invoices = $8, updated_by_id = NULLIF($9, ''), updated_at = now()
		 WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3 AND id = $10
		RETURNING `+contactColumns, append(args, c.ID)
	}
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, query, args...)
	if err != nil {
		return false, err
	}
	saved, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Contact])
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err == nil {
		*c = saved
	}
	return err == nil, err
}

// RemoveContact deletes the person from the customer.
func (r *PostgresRepository) RemoveContact(ctx context.Context, customerID, id string) (removed bool, err error) {
	scope := tenant.FromContext(ctx)
	tag, err := db.Querier(ctx, r.Pool).Exec(ctx, `
		DELETE FROM customer_contacts WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3 AND id = $4`,
		scope.TenantID, scope.CompanyID, customerID, id)
	return tag.RowsAffected() > 0, err
}
