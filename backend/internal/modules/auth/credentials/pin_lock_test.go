package credentials

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type recordedLocks struct{ cleared []string }

func (r *recordedLocks) PINLocks(context.Context, string, []string) (map[string]time.Time, error) {
	return nil, nil
}

func (r *recordedLocks) ClearPINLock(_ context.Context, tenantID, userID string) error {
	r.cleared = append(r.cleared, tenantID+"/"+userID)
	return nil
}

// A cashier locked out by a forgotten PIN signs in with the new one their
// manager sets at once: neither the terminal's lockout nor the wrong tries
// against the old PIN hold them back.
func TestANewPINEndsTheLockout(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("1111"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "t1", "company_id": "c1", "user_id": "karim", "employment_status": "active",
		"pos_role": "cashier", "pos_pin_hash": string(hash),
	})
	port := crud.NewCRUDPort(repo)
	locks := &recordedLocks{}
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapPOSPinLocks, plugincaps.POSPinLocksPort(locks))
	svc := newTestService(t, Deps{
		CRUD: port, HR: secretlessHR{plugincaps.NewCRUDHRLookup(port)}, Registry: registry,
		Users: &fakeUsers{
			rolesByUserID: map[string]string{"karim": "cashier"},
			usersByID:     map[string]*types.User{"karim": {ID: "karim", TenantID: "t1", Status: "active"}},
		},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mona", Role: "manager"})
	try := func(pin string) error {
		_, err := svc.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{EmployeeID: "e1", PIN: pin})
		return err
	}
	for i := 0; i < posCredAttemptLimit; i++ {
		_ = try("0000")
	}
	if err := try("1111"); err == nil {
		t.Fatal("the right PIN was accepted after too many wrong ones")
	}

	if err := svc.ChangeEmployeePINDirect(ctx, "e1", "", "2468"); err != nil {
		t.Fatal(err)
	}
	if len(locks.cleared) != 1 || locks.cleared[0] != "t1/karim" {
		t.Fatalf("terminal lockouts cleared = %v, want Karim's", locks.cleared)
	}
	if err := try("2468"); err != nil {
		t.Fatalf("the new PIN: %v", err)
	}
}
