package auth

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The PIN-verified employee goes back to the POS terminal, whose session
// belongs to another user: the PIN hash and the employee's compensation must
// not be in the response.
func TestVerifyEmployeePIN_ResponseOmitsSecretsAndCompensation(t *testing.T) {
	userRepo := &stubUserRepo{}
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u-terminal", Role: "cashier",
	})

	hash, err := bcrypt.GenerateFromPassword([]byte("4321"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo.data["Employee"] = map[string]map[string]any{
		"e1": {
			"id":                  "e1",
			"tenant_id":           "t1",
			"company_id":          "c1",
			"full_name":           "Pat Cashier",
			"employment_status":   "active",
			"pos_role":            "cashier",
			"pos_pin_hash":        string(hash),
			"salary":              4200,
			"bank_account_number": "DE001",
		},
	}

	res, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{EmployeeID: "e1", PIN: "4321"})
	if err != nil {
		t.Fatalf("VerifyEmployeePIN: %v", err)
	}
	employee, ok := res.Data["employee"].(map[string]any)
	if !ok {
		t.Fatalf("employee missing from response: %#v", res.Data)
	}
	for _, field := range []string{"pos_pin_hash", "salary", "bank_account_number"} {
		if _, present := employee[field]; present {
			t.Errorf("response carries %s", field)
		}
	}
	if employee["full_name"] != "Pat Cashier" {
		t.Errorf("full_name = %v", employee["full_name"])
	}
	for _, alias := range []string{"phone", "mobile", "employee_code", "avatar_url", "profile_picture"} {
		if _, present := employee[alias]; present {
			t.Errorf("response carries synthesized alias %s", alias)
		}
	}
	if repo.data["Employee"]["e1"]["pos_pin_hash"] == nil {
		t.Fatal("stored employee row must keep its PIN hash")
	}
}
