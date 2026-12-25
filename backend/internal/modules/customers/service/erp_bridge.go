package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// MemberCustomerRef is a customer record linked to an ERP user account.
type MemberCustomerRef struct {
	ID          string
	CompanyID   string
	CompanyName string
	Name        string
	Status      string
}

// ListMemberCustomersForUsers returns customer records linked to each user ID
// (in either direction: customers.user_id or users.customer_id) within the
// user's own workspace. The caller controls tenant/bypass scope via ctx.
func ListMemberCustomersForUsers(ctx context.Context, pool db.Pool, userIDs []string) (map[string][]MemberCustomerRef, error) {
	out := map[string][]MemberCustomerRef{}
	if pool == nil || len(userIDs) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT u.id, cu.id, COALESCE(cu.company_id, ''), COALESCE(c.name, ''),
		       COALESCE(cu.full_name, ''), COALESCE(cu.status, '')
		  FROM workspace_members u
		  JOIN customers cu
		    ON cu.tenant_id = u.tenant_id
		   AND (cu.user_id = u.id OR cu.id = u.customer_id)
		   AND cu.deleted_at IS NULL
		  LEFT JOIN companies c ON c.id = cu.company_id
		 WHERE u.id::text = ANY($1::text[])
		 ORDER BY 1, 4, 2`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("customers list member records: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var userID string
		var rec MemberCustomerRef
		if err := rows.Scan(&userID, &rec.ID, &rec.CompanyID, &rec.CompanyName, &rec.Name, &rec.Status); err != nil {
			return nil, fmt.Errorf("customers scan member record: %w", err)
		}
		out[userID] = append(out[userID], rec)
	}
	return out, rows.Err()
}

// FindCustomerByEmail finds the oldest active customer record in the company
// matching the normalized (lowercased) email address.
func FindCustomerByEmail(ctx context.Context, q pgx.Tx, tenantID, companyID, email string) (id, name string, found bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT id, full_name FROM customers
		 WHERE tenant_id = $1::uuid AND company_id = $2 AND lower(email) = $3 AND deleted_at IS NULL
		 ORDER BY created_at, id
		 LIMIT 1`, tenantID, companyID, email).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("find customer: %w", err)
	}
	return id, name, true, nil
}

// FindLinkableMemberUser returns a user ID in the tenant linked to profileID
// that is not already referenced by an active customer record.
func FindLinkableMemberUser(ctx context.Context, q pgx.Tx, tenantID, profileID string) (string, error) {
	var userID string
	err := q.QueryRow(ctx, `
		SELECT u.id FROM workspace_members u
		 WHERE u.tenant_id = $1::uuid AND u.user_id = $2::uuid AND u.deleted_at IS NULL
		   AND NOT EXISTS (SELECT 1 FROM customers c WHERE c.user_id = u.id AND c.deleted_at IS NULL)
		 ORDER BY u.created_at, u.id
		 LIMIT 1`, tenantID, profileID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find member account: %w", err)
	}
	return userID, nil
}
