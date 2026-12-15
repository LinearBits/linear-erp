package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
)

// Hiring a candidate already on the staff returns that employee's stored
// record: a recruiter without compensation rights must not read their pay,
// bank or government ids from it, on the hire or on a repeated call.
func TestHireApplicantRedactsTheEmployeeCompensation(t *testing.T) {
	f := newHireFixture(t, types.ApplicationOffer, "employeecompensation:view")
	f.port.rows["Employee/emp-9"] = map[string]any{
		"id": "emp-9", "email": "mona@example.com", "full_name": "Mona", "employment_status": "active",
		"salary": 9000.0, "bank_account_number": "EG380019000500000000263180002", "social_security_number": "29001011234567",
	}
	for _, call := range []string{"hire", "repeat"} {
		if call == "repeat" {
			f.employees.created = append(f.employees.created, f.port.rows["Employee/emp-9"])
		}
		out, err := hire(f, "")
		if err != nil {
			t.Fatalf("%s: %v", call, err)
		}
		if out.Employee["id"] != "emp-9" {
			t.Fatalf("%s: employee = %v, want emp-9", call, out.Employee)
		}
		for _, field := range []string{"salary", "bank_account_number", "social_security_number"} {
			if _, leaked := out.Employee[field]; leaked {
				t.Errorf("%s: result carries %s without employeecompensation:view", call, field)
			}
		}
	}
	if f.port.rows["Employee/emp-9"]["salary"] != 9000.0 {
		t.Fatal("redacting the result changed the stored employee")
	}
}
