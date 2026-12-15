package testutil

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// Account is a chart-of-accounts row an integration test needs. Subtype, when
// it names a posting symbol ("cash", "sales_revenue", ...), is also mapped in
// the company's posting profile, as loading the standard chart does.
type Account struct {
	Code, Name, Type, Subtype string
}

// SeedAccounts upserts accounts by code into the company's chart (one account
// per code, active) and maps each one's subtype in the posting profile. It
// returns the account ids by code.
func SeedAccounts(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string, accounts []Account) map[string]string {
	tb.Helper()
	ids := make(map[string]string, len(accounts))
	for _, a := range accounts {
		var id string
		err := db.QueryRow(ctx, `
			INSERT INTO chart_of_accounts (id, tenant_id, company_id, account_code, account_name, account_type, account_subtype, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), true)
			ON CONFLICT (tenant_id, company_id, account_code) WHERE deleted_at IS NULL DO UPDATE SET
				account_name = EXCLUDED.account_name,
				account_type = EXCLUDED.account_type,
				account_subtype = EXCLUDED.account_subtype,
				is_active = true
			RETURNING id`,
			uuid.NewSHA1(uuid.NameSpaceOID, []byte(companyID+"/"+a.Code)).String(), tenantID, companyID,
			a.Code, a.Name, a.Type, a.Subtype).Scan(&id)
		require.NoError(tb, err, "seed account %s", a.Code)
		ids[a.Code] = id
		if a.Subtype == "" {
			continue
		}
		_, err = db.Exec(ctx, `
			INSERT INTO posting_accounts (tenant_id, company_id, symbol, account_id) VALUES ($1, $2, $3, $4)
			ON CONFLICT (tenant_id, company_id, symbol) DO UPDATE SET account_id = EXCLUDED.account_id`,
			tenantID, companyID, a.Subtype, id)
		require.NoError(tb, err, "map posting account %s", a.Subtype)
	}
	return ids
}
