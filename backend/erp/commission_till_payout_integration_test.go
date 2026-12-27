//go:build integration

package erp

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A commission paid in cash from an open till leaves that drawer: by what the
// person is handed, so less what the payout takes back, once however often it
// is asked for, and counted when the till closes.
func TestACommissionIsPaidFromAnOpenTill(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	useOwnRecordServices(t)
	till := openCheckoutShop(ctx, t)
	till.exec(ctx, `INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code, enabled, status, subscription_type)
		SELECT gen_random_uuid()::text, $1::uuid, c.company_id, m.id, m.code, true, 'active', 'included'
		FROM modules m CROSS JOIN (VALUES ($2::text), (NULL)) c(company_id) WHERE m.code = 'commissions' ON CONFLICT DO NOTHING`, till.tenantID, till.companyID)
	till.exec(ctx, `UPDATE tenant_modules SET enabled = true, status = 'active' WHERE tenant_id = $1::uuid AND module_code = 'commissions'`, till.tenantID)
	shop := &rolesShop{t: t, ctx: ctx, rt: till.rt, pool: till.pool, tenantID: till.tenantID, companyID: till.companyID}
	boss, bossID := shop.person("boss")
	shop.insert("user_roles", map[string]any{"member_id": bossID, "role_type": "tenant_admin", "status": "active", "is_active": true, "company_id": nil})

	seller := shop.insert("employees", map[string]any{"first_name": "Rana", "last_name": "Adel", "full_name": "Rana Adel"})
	entry := func(kind string, amount float64) string {
		return shop.insert("commission_entries", map[string]any{"employee_id": seller, "entry_type": kind, "status": "approved", "commission_amount": amount})
	}
	pay := func(sessionID string, ids ...string) []any {
		code, out := shop.fn(boss, "markCommissionEntriesPaid", map[string]any{
			"ids": ids, "payment_method": "cash", "register_id": till.registerID, "session_id": sessionID,
		})
		require.Equal(t, http.StatusOK, code, "%+v", out)
		if data, wrapped := out["data"].(map[string]any); wrapped {
			out = data
		}
		results, _ := out["results"].([]any)
		require.Len(t, results, len(ids), "%+v", out)
		t.Logf("paid from the till: %+v", results)
		return results
	}
	drawer := func() (balance float64) {
		require.NoError(t, till.pool.QueryRow(ctx, `SELECT current_balance::float8 FROM registers WHERE id = $1`, till.registerID).Scan(&balance))
		return balance
	}
	status := func(id string) (status string) {
		require.NoError(t, till.pool.QueryRow(ctx, `SELECT status FROM commission_entries WHERE id = $1`, id).Scan(&status))
		return status
	}
	movements := func() (out []string) {
		rows, err := till.pool.Query(ctx, `SELECT movement_type || ' ' || trim_scale(amount) FROM cash_movements
			WHERE tenant_id = $1::uuid AND session_id = $2 AND reference_type = 'commission_payout' ORDER BY created_at`, till.tenantID, till.sessionID)
		require.NoError(t, err)
		defer rows.Close()
		for rows.Next() {
			var line string
			require.NoError(t, rows.Scan(&line))
			out = append(out, line)
		}
		return out
	}

	before := drawer()
	takenBack, earned := entry("manual", -20), entry("manual", 100)
	for _, result := range pay(till.sessionID, takenBack, earned) {
		require.Equal(t, true, result.(map[string]any)["ok"], "%+v", result)
	}
	require.Equal(t, "paid", status(earned))
	require.Equal(t, "paid", status(takenBack))
	require.Equal(t, []string{"commission_payout 100", "pay_in 20"}, movements())
	require.InDelta(t, before-80, drawer(), 0.001)

	for _, result := range pay(till.sessionID, takenBack, earned) {
		require.Equal(t, true, result.(map[string]any)["already_done"], "%+v", result)
	}
	require.Len(t, movements(), 2, "asked twice, paid once")
	require.InDelta(t, before-80, drawer(), 0.001)

	closed, _ := till.post(ctx, "/api/v1/functions/sessionOperations", till.till(), nil, map[string]any{
		"action": "close_session", "session_id": till.sessionID, "session_update": map[string]any{"closing_balance": before - 80},
	})
	var expected float64
	require.NoError(t, till.pool.QueryRow(ctx, `SELECT expected_balance::float8 FROM cashier_sessions WHERE id = $1`, till.sessionID).Scan(&expected))
	require.InDelta(t, before-80, expected, 0.001, "%+v", closed)

	late := entry("manual", 15)
	refused := pay(till.sessionID, late)[0].(map[string]any)
	require.NotEqual(t, true, refused["ok"], "%+v", refused)
	require.Equal(t, "approved", status(late), "nothing is paid from a till that is closed")
	require.InDelta(t, before-80, drawer(), 0.001)
}
