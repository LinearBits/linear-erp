//go:build integration

package erp

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Supervisors read the change log and not pay, so what somebody borrowed, was
// given or had taken off is not in it.
func TestTheChangeLogDoesNotTellWhatPeopleAreLentOrPaid(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Quiet Log")
	supervisor, supervisorID := shop.person("supervisor")
	shop.give(supervisorID, "supervisor")
	employee := shop.insert("employees", map[string]any{"full_name": "Hana", "salary": 1000, "salary_type": "monthly", "employment_status": "active"})
	day := time.Now().AddDate(0, 1, 0).Format(time.DateOnly)

	for entity, change := range map[string]struct{ create, update map[string]any }{
		"EmployeeLoan": {
			map[string]any{"employee_id": employee, "principal": 7531, "installment_amount": 2468, "first_deduction_date": day},
			map[string]any{"principal": 8642, "installment_amount": 1357},
		},
		"PayrollPayItem": {
			map[string]any{"employee_id": employee, "name": "Bonus", "amount": 7531, "effective_date": day},
			map[string]any{"amount": 8642},
		},
	} {
		code, body := shop.callIn(shop.companyID, shop.owner, http.MethodPost, "/api/v1/entities/"+entity, change.create)
		require.Less(t, code, 300, "%s: %+v", entity, body)
		id := deepString(body, "id")
		code, body = shop.callIn(shop.companyID, shop.owner, http.MethodPatch, "/api/v1/entities/"+entity+"/"+id, change.update)
		require.Less(t, code, 300, "%s: %+v", entity, body)
		require.Empty(t, shop.may(shop.companyID, supervisor, entity))

		var log string
		require.Eventually(t, func() bool {
			code, body := shop.callIn(shop.companyID, supervisor, http.MethodPost, "/api/v1/entities/AuditLog/filter", map[string]any{"filters": map[string]any{"entity_id": id}, "limit": 50})
			require.Equal(t, http.StatusOK, code, "%+v", body)
			rows := body["data"].([]any)
			log = ""
			for _, row := range rows {
				code, entry := shop.callIn(shop.companyID, supervisor, http.MethodGet, "/api/v1/entities/AuditLog/"+row.(map[string]any)["id"].(string), nil)
				require.Equal(t, http.StatusOK, code, "%+v", entry)
				log += asJSON(t, entry)
			}
			return len(rows) >= 2
		}, 10*time.Second, 50*time.Millisecond, "%s: %s", entity, log)
		require.Contains(t, log, "changes", entity)
		for _, amount := range []string{"7531", "2468", "8642", "1357"} {
			require.NotContains(t, log, amount, "%s", entity)
		}
	}
}
