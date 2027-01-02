package loyalty

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

const (
	openAccount = `tenant_id = @tenant AND voided = FALSE AND archived = FALSE AND customer_id = `
	keptAccount = `(SELECT id FROM loyalty_accounts WHERE ` + openAccount + `@keep)`
)

// customerRecords are the points of a customer. A customer has one open
// account, so when two are joined the points of the second go to the first and
// its own account is closed at nothing.
var customerRecords = []pluginkit.CustomerRecords{
	{
		Table: "loyalty_accounts",
		Before: []string{
			`SELECT id FROM loyalty_accounts WHERE tenant_id = @tenant AND customer_id IN (@keep, @joined) ORDER BY id FOR UPDATE`,
			// One award is recorded once for a customer. Both may hold one with
			// the same reference, and both keep it.
			`UPDATE loyalty_ledgers t SET reference_id = t.reference_id || ':' || t.id
			  WHERE t.tenant_id = @tenant AND t.customer_id = @joined
			    AND EXISTS (SELECT 1 FROM loyalty_ledgers k
			                 WHERE k.tenant_id = @tenant AND k.company_id = t.company_id AND k.customer_id = @keep
			                   AND k.transaction_type = t.transaction_type
			                   AND upper(btrim(k.reference_type)) = upper(btrim(t.reference_type))
			                   AND btrim(k.reference_id) = btrim(t.reference_id))`,
			`UPDATE loyalty_accounts k
			    SET total_points = k.total_points + j.total_points, total_earned = k.total_earned + j.total_earned,
			        total_redeemed = k.total_redeemed + j.total_redeemed,
			        tier = COALESCE(NULLIF(BTRIM(k.tier), ''), j.tier),
			        tier_id = CASE WHEN NULLIF(BTRIM(k.tier), '') IS NULL THEN j.tier_id ELSE k.tier_id END,
			        updated_at = now()
			   FROM (SELECT * FROM loyalty_accounts WHERE ` + openAccount + `@joined) j
			  WHERE k.id = ` + keptAccount,
			`UPDATE loyalty_ledgers SET account_id = ` + keptAccount + `, customer_id = @keep
			  WHERE tenant_id = @tenant AND customer_id = @joined AND ` + keptAccount + ` IS NOT NULL
			    AND account_id = (SELECT id FROM loyalty_accounts WHERE ` + openAccount + `@joined)`,
			`UPDATE loyalty_accounts
			    SET total_points = 0, total_earned = 0, total_redeemed = 0, voided = TRUE, voided_at = now(),
			        void_reason = 'Merged into another customer', updated_at = now()
			  WHERE ` + openAccount + `@joined AND ` + keptAccount + ` IS NOT NULL`,
			`UPDATE loyalty_accounts
			    SET customer_id = @keep, updated_at = now()
			  WHERE ` + openAccount + `@joined AND ` + keptAccount + ` IS NULL`,
		},
	},
	{Table: "loyalty_ledgers", Label: "Loyalty points"},
}
