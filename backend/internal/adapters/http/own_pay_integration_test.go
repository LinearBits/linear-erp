//go:build integration

package http_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Whoever may edit pay edits everybody's but their own: not on the record, not
// from a day on, not by dropping a planned cut, not through a component. The
// only owner may, for there is nobody to ask, until there is a second one.
func TestNobodyChangesTheirOwnPay(t *testing.T) {
	f := newPayrollFlow(t)
	f.today("2026-06-01")
	hr := f.login(map[string]string{f.companyID: "manager"})
	owner := f.login(map[string]string{"": "tenant_admin"})
	hana := f.employee("Hana HR", map[string]any{"salary": 3000, "user_id": hr})
	olga := f.employee("Olga Owner", map[string]any{"salary": 9000, "user_id": owner})
	sami := f.employee("Sami", map[string]any{"salary": 2000})
	bonus := f.create(flowRunner, "SalaryComponent", map[string]any{"name": "Phone", "component_type": "earning", "calculation_type": "fixed", "amount": 50, "applies_to": "selected", "is_active": true})
	loan := f.create(flowRunner, "SalaryComponent", map[string]any{"name": "Parking", "component_type": "deduction", "calculation_type": "fixed", "amount": 40, "applies_to": "selected", "is_active": true})
	parking := f.create(flowRunner, "EmployeeSalaryComponent", map[string]any{"employee_id": hana, "salary_component_id": loan})

	raise := func(employee, day string, salary float64) map[string]any {
		return map[string]any{"employee_id": employee, "effective_from": day, "salary": salary, "reason": "a good year"}
	}
	save := func(user, method, path string, data map[string]any) (int, string) {
		rec := f.serveAs("admin", f.entities, f.tenantID, f.companyID, user, method, path, data)
		return rec.Code, rec.Body.String()
	}
	refused := func(user, method, path string, data map[string]any) {
		t.Helper()
		code, body := save(user, method, path, data)
		require.Equal(t, http.StatusForbidden, code, body)
		require.Contains(t, body, "this is your own pay")
	}
	allowed := func(user, method, path string, data map[string]any) {
		t.Helper()
		code, body := save(user, method, path, data)
		require.Less(t, code, 300, body)
	}

	cut := f.call(flowRunner, "changeEmployeePay", raise(hana, "2026-08-01", 2500))
	require.Contains(t, f.refused(hr, "changeEmployeePay", raise(hana, "2026-06-01", 6000), http.StatusForbidden), "this is your own pay")
	f.refused(hr, "changeEmployeePay", raise(hana, "2026-09-01", 6000), http.StatusForbidden)
	f.refused(hr, "cancelEmployeeChange", map[string]any{"id": cut["id"]}, http.StatusForbidden)
	for _, pay := range []map[string]any{{"salary": 6000}, {"salary_type": "annual"}, {"hourly_rate": 90}, {"overtime_pay": "none"}} {
		refused(hr, http.MethodPut, "/Employee/"+hana, pay)
	}
	refused(hr, http.MethodPost, "/EmployeeSalaryComponent", map[string]any{"employee_id": hana, "salary_component_id": bonus})
	refused(hr, http.MethodPut, "/EmployeeSalaryComponent/"+parking, map[string]any{"amount": 0})
	refused(hr, http.MethodDelete, "/EmployeeSalaryComponent/"+parking, nil)
	require.EqualValues(t, 3000, f.row(`SELECT salary FROM employees WHERE id = $1`, hana)["salary"])
	require.Equal(t, 1, f.count(`SELECT count(*) FROM employee_changes WHERE employee_id = $1`, hana))
	require.Equal(t, 1, f.count(`SELECT count(*) FROM employee_salary_components WHERE employee_id = $1 AND deleted_at IS NULL`, hana))
	require.Equal(t, true, f.call(hr, "getEmployeeChanges", map[string]any{"employee_id": hana})["own_pay"])

	// The form sends the stored pay back with another phone number.
	allowed(hr, http.MethodPut, "/Employee/"+hana, map[string]any{"salary": 3000, "salary_type": "monthly", "hourly_rate": nil, "phone": "+20 100 000"})
	// Everybody else's pay is theirs to change.
	allowed(hr, http.MethodPut, "/Employee/"+sami, map[string]any{"salary": 2100})
	f.call(hr, "changeEmployeePay", raise(sami, "2026-07-01", 2200))
	require.Equal(t, false, f.call(hr, "getEmployeeChanges", map[string]any{"employee_id": sami})["own_pay"])

	require.Equal(t, false, f.call(owner, "getEmployeeChanges", map[string]any{"employee_id": olga})["own_pay"])
	allowed(owner, http.MethodPut, "/Employee/"+olga, map[string]any{"salary": 9500})
	// An account that is closed is no second owner; one that works is.
	partner := f.login(map[string]string{"": "owner"})
	f.exec(`UPDATE workspace_members SET status = 'inactive' WHERE id = $1`, partner)
	f.call(owner, "changeEmployeePay", raise(olga, "2026-07-01", 9900))
	f.exec(`UPDATE workspace_members SET status = 'active' WHERE id = $1`, partner)
	f.refused(owner, "changeEmployeePay", raise(olga, "2026-08-01", 12000), http.StatusForbidden)
	refused(owner, http.MethodPut, "/Employee/"+olga, map[string]any{"salary": 12000})
	f.call(partner, "changeEmployeePay", raise(olga, "2026-08-01", 12000))

	other := uuid.NewString()
	f.exec(`INSERT INTO workspace_members (id, tenant_id, email, status) VALUES ($1, $2, $3, 'active')`, other, f.tenantID, other+"@example.test")
	stranger := f.employee("Nobody", map[string]any{"salary": 1000, "user_id": other})
	f.refused(other, "changeEmployeePay", raise(stranger, "2026-07-01", 2000), http.StatusForbidden)
}
