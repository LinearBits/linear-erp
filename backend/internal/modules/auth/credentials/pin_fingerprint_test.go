package credentials

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPINFingerprint(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	a := platformidentity.PINFingerprint(key, "t1", "1234")
	if a == "" || a != platformidentity.PINFingerprint(key, " t1 ", "1234") {
		t.Fatalf("the same PIN of a workspace must give one fingerprint: %q", a)
	}
	for name, other := range map[string]string{
		"another PIN":       platformidentity.PINFingerprint(key, "t1", "1235"),
		"another workspace": platformidentity.PINFingerprint(key, "t2", "1234"),
		"another key":       platformidentity.PINFingerprint([]byte("fedcba9876543210fedcba9876543210"), "t1", "1234"),
	} {
		if other == a {
			t.Errorf("%s gave the same fingerprint", name)
		}
	}
	if platformidentity.PINFingerprint(nil, "t1", "1234") != "" || platformidentity.PINFingerprint(key, "", "1234") != "" {
		t.Fatal("without a key or a workspace there is no fingerprint")
	}
}

// uniquePINs stands in for the partial unique index
// employees_pos_pin_fingerprint_uidx: a fingerprint another working employee
// of the company holds is refused as Postgres refuses it.
type uniquePINs struct {
	plugincaps.CRUDPort
}

func (u uniquePINs) Update(ctx context.Context, entity, id string, payload map[string]any) (map[string]any, error) {
	fp := conv.AsString(payload["pos_pin_fingerprint"])
	if entity == "Employee" && fp != "" {
		self, err := u.Get(ctx, entity, id)
		if err != nil {
			return nil, err
		}
		rows, _, err := u.List(ctx, entity, map[string]any{"company_id": self["company_id"]}, 100, 0)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if conv.AsString(row["id"]) != id && conv.AsString(row["pos_pin_fingerprint"]) == fp {
				return nil, fmt.Errorf("transaction failed: %w", &pgconn.PgError{Code: "23505", ConstraintName: pinFingerprintIndex})
			}
		}
	}
	return u.CRUDPort.Update(ctx, entity, id, payload)
}

// A PIN is stored with its fingerprint, and a PIN another employee of the
// company already uses is refused with a conflict that names the field.
func TestChangeEmployeePIN_RefusesAPINSomeoneElseUses(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee",
		map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "employment_status": "active", "pos_role": "cashier"},
		map[string]any{"id": "e2", "tenant_id": "t1", "company_id": "c1", "employment_status": "active", "pos_role": "cashier"},
	)
	port := uniquePINs{crud.NewCRUDPort(repo)}
	key := []byte("0123456789abcdef0123456789abcdef")
	svc := newTestService(t, Deps{CRUD: port, HR: secretlessHR{plugincaps.NewCRUDHRLookup(port)}, PINFingerprintKeys: [][]byte{key}})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr", Role: "manager"})

	if err := svc.ChangeEmployeePINDirect(ctx, "e1", "", "4821"); err != nil {
		t.Fatal(err)
	}
	row, err := port.Get(ctx, "Employee", "e1")
	if err != nil {
		t.Fatal(err)
	}
	if got := conv.AsString(row["pos_pin_fingerprint"]); got != platformidentity.PINFingerprint(key, "t1", "4821") {
		t.Fatalf("stored fingerprint = %q", got)
	}
	err = svc.ChangeEmployeePINDirect(ctx, "e2", "", "4821")
	if !apperr.IsConflict(err) {
		t.Fatalf("a PIN in use: err = %v, want conflict", err)
	}
	if row, _ := port.Get(ctx, "Employee", "e2"); employeePINMatches(row, "4821") {
		t.Fatal("the refused PIN was stored")
	}
	if err := svc.ChangeEmployeePINDirect(ctx, "e2", "", "4822"); err != nil {
		t.Fatalf("another PIN: %v", err)
	}
}

// While the server key is being replaced, a colleague's PIN is still stored
// under the old one, where the unique index cannot compare it with a new PIN.
func TestChangeEmployeePIN_RefusesAPINHeldUnderAPreviousKey(t *testing.T) {
	oldKey, newKey := []byte("0123456789abcdef0123456789abcdef"), []byte("fedcba9876543210fedcba9876543210")
	repo := testutil.NewMockEntityRepository()
	employee := func(id, status, pin string) map[string]any {
		return map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "employment_status": status, "pos_role": "cashier",
			"pos_pin_fingerprint": platformidentity.PINFingerprint(oldKey, "t1", pin),
		}
	}
	repo.Seed("Employee", employee("e1", "active", "4821"), employee("e2", "active", "5555"), employee("e3", "terminated", "6666"))
	port := uniquePINs{crud.NewCRUDPort(repo)}
	svc := newTestService(t, Deps{CRUD: port, HR: secretlessHR{plugincaps.NewCRUDHRLookup(port)}, PINFingerprintKeys: [][]byte{newKey, oldKey}})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr", Role: "manager"})

	if err := svc.ChangeEmployeePINDirect(ctx, "e2", "", "4821"); !apperr.IsConflict(err) {
		t.Fatalf("a colleague's PIN under the previous key: err = %v, want conflict", err)
	}
	if err := svc.ChangeEmployeePINDirect(ctx, "e2", "", "6666"); err != nil {
		t.Fatalf("a leaver's PIN: %v", err)
	}
	if err := svc.ChangeEmployeePINDirect(ctx, "e1", "", "4821"); err != nil {
		t.Fatalf("their own PIN again: %v", err)
	}
	row, err := port.Get(ctx, "Employee", "e1")
	if err != nil {
		t.Fatal(err)
	}
	if got := conv.AsString(row["pos_pin_fingerprint"]); got != platformidentity.PINFingerprint(newKey, "t1", "4821") {
		t.Fatal("a PIN that is set is stored under the current key")
	}
}
