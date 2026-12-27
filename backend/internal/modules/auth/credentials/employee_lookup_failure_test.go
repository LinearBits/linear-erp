package credentials

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

var errEmployeesDown = errors.New("connection reset")

// switchableHR stops answering while down.
type switchableHR struct {
	plugincaps.HRLookupPort
	down bool
}

func (h *switchableHR) ListEmployees(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if h.down {
		return nil, 0, errEmployeesDown
	}
	return h.HRLookupPort.ListEmployees(ctx, filters, limit, offset)
}

// Whether a manager still works here is not taken as yes when their employee
// record cannot be read, and the failure is not held against them.
func TestVerifyManagerCredentialsStopsWhenTheEmployeeCannotBeRead(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Manager-Pass-1!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	mgr := &types.User{ID: "mgr", TenantID: "t1", Email: "mgr@example.com", PasswordHash: string(hash), Status: "active"}
	users := &fakeUsers{usersByEmail: map[string]*types.User{mgr.Email: mgr}, rolesByUserID: map[string]string{"mgr": "manager"}}
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "t1", "company_id": "c1", "user_id": "mgr", "employment_status": "terminated",
	})
	port := crud.NewCRUDPort(repo)
	hr := &switchableHR{HRLookupPort: plugincaps.NewCRUDHRLookup(port), down: true}
	svc := newTestService(t, Deps{Users: users, CRUD: port, HR: hr})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "till"})
	req := types.VerifyManagerCredentialsRequest{Email: mgr.Email, Password: "Manager-Pass-1!"}

	if res, err := svc.VerifyManagerCredentials(ctx, req); !errors.Is(err, errEmployeesDown) {
		t.Fatalf("approved %+v without knowing whether they still work here, err %v", res, err)
	}
	hr.down = false
	if _, err := svc.VerifyManagerCredentials(ctx, req); !apperr.IsForbidden(err) {
		t.Fatalf("someone who left: err = %v, want forbidden", err)
	}
}

// A till that cannot reach the employees does not use up PIN attempts.
func TestVerifyEmployeePINDoesNotCountAFailedLookup(t *testing.T) {
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	hr := &switchableHR{HRLookupPort: plugincaps.NewCRUDHRLookup(port), down: true}
	svc := newTestService(t, Deps{CRUD: port, HR: hr})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "till"})
	req := types.VerifyEmployeePINRequest{EmployeeID: "e1", PIN: "4242"}
	for range 100 {
		if _, err := svc.VerifyEmployeePIN(ctx, req); !errors.Is(err, errEmployeesDown) {
			t.Fatalf("err = %v, want the failed read", err)
		}
	}
	hr.down = false
	if _, err := svc.VerifyEmployeePIN(ctx, req); !apperr.IsForbidden(err) {
		t.Fatalf("after the outage: err = %v, want invalid pin", err)
	}
}
