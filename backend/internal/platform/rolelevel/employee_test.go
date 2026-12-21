package rolelevel

import "testing"

func TestEmployeeIsGrantedLikeViewer(t *testing.T) {
	for _, caller := range []string{"tenant_admin", "company_admin", "manager", "supervisor", "cashier"} {
		if CanAssign(caller, Employee) != CanAssign(caller, "viewer") {
			t.Errorf("%s: employee and viewer are granted differently", caller)
		}
	}
	if CanAssign(Employee, Employee) || CanAssign(Employee, "viewer") {
		t.Error("an employee grants no role")
	}
}
