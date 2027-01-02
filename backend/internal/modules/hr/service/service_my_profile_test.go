package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func newMyProfileTestRepo() *testutil.MockEntityRepository {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = func(entity string, f map[string]any, items []map[string]any) []map[string]any {
		var out []map[string]any
		for _, it := range items {
			if uid, ok := f["user_id"]; ok && it["user_id"] != uid {
				continue
			}
			if cid, ok := f["company_id"]; ok && it["company_id"] != cid {
				continue
			}
			// As the entity repository: an Employee list carries its lean
			// columns, or the ones the caller names in __fields.
			if entity == "employee" {
				fields, named := f["__fields"].([]string)
				if !named {
					fields = []string{"id", "tenant_id", "company_id", "user_id", "full_name", "email", "badge_id", "employee_number", "employment_status", "salary"}
				}
				lean := make(map[string]any, len(fields))
				for _, k := range fields {
					if v, ok := it[k]; ok {
						lean[k] = v
					}
				}
				it = lean
			}
			out = append(out, it)
		}
		return out
	}
	repo.Seed("Employee", map[string]any{
		"id": "e-own", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "me",
		"full_name": "Mona Cashier", "email": "mona@example.com", "badge_id": "B-1", "job_title": "Cashier",
		"employment_status": "active", "salary": 5000.0, "phone": "+20 100",
	})
	repo.Seed("Employee", map[string]any{
		"id": "e-other", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "someone-else",
		"full_name": "Other", "email": "other@example.com", "employment_status": "active",
	})
	repo.Seed("Employee", map[string]any{
		"id": "e-own-elsewhere", "tenant_id": "tenant-test", "company_id": "company-other", "user_id": "me",
		"full_name": "Mona Elsewhere", "email": "mona@example.com", "employment_status": "active",
	})
	return repo
}

func TestGetMyEmployeeProfile_ResolvesCallerInCompany(t *testing.T) {
	svc := newLeaveTestService(newMyProfileTestRepo())

	tests := []struct {
		name   string
		ctx    context.Context
		wantID string
	}{
		{"own record in current company", testutil.ScopedContext(t, "tenant-test", "company-test", "me", "cashier"), "e-own"},
		{"no employee record is a null employee", testutil.ScopedContext(t, "tenant-test", "company-test", "no-employee", "cashier"), ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := svc.GetMyEmployeeProfile(tc.ctx, types.GetMyEmployeeProfileRequest{})
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantID == "" {
				if got.Employee != nil {
					t.Fatalf("employee = %+v, want nil", got.Employee)
				}
				return
			}
			if got.Employee == nil || got.Employee.ID != tc.wantID {
				t.Fatalf("employee = %+v, want %s", got.Employee, tc.wantID)
			}
			if got.Employee.JobTitle != "Cashier" || got.Employee.BadgeID != "B-1" || got.Employee.Phone != "+20 100" {
				t.Fatalf("profile fields = %+v", got.Employee)
			}
		})
	}

	if _, err := svc.GetMyEmployeeProfile(context.Background(), types.GetMyEmployeeProfileRequest{}); !apperr.IsForbidden(err) {
		t.Fatalf("no signed-in user: err = %v, want forbidden", err)
	}

	repoWithFallback := newMyProfileTestRepo()
	repoWithFallback.Seed("Employee", map[string]any{
		"id": "e-linked-only", "tenant_id": "tenant-test", "company_id": "company-test",
		"full_name": "Linked Member", "email": "linked@example.com", "employment_status": "active",
	})
	svcFallback := newLeaveTestService(repoWithFallback)
	fallbackCtx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "u-linked", EmployeeID: "e-linked-only", Role: "cashier",
	})
	got, err := svcFallback.GetMyEmployeeProfile(fallbackCtx, types.GetMyEmployeeProfileRequest{})
	if err != nil || got.Employee == nil || got.Employee.ID != "e-linked-only" {
		t.Fatalf("fallback profile = %+v, err = %v; want e-linked-only", got, err)
	}
	wrongOwnerCtx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "u-linked", EmployeeID: "e-other", Role: "cashier",
	})
	gotOther, err := svcFallback.GetMyEmployeeProfile(wrongOwnerCtx, types.GetMyEmployeeProfileRequest{})
	if err != nil || gotOther.Employee != nil {
		t.Fatalf("another user's employee via scope.EmployeeID = %+v, err = %v; want nil", gotOther, err)
	}
}

func TestUpdateMyEmployeeProfile_WritesOnlyOwnSelfServiceFields(t *testing.T) {
	repo := newMyProfileTestRepo()
	svc := newLeaveTestService(repo)
	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "me", "cashier")

	phone, contact, contactPhone, photo := " 0100 123 4567 ", "Ali", "+20 (2) 555-1234", "https://cdn.example.com/p.png"
	got, err := svc.UpdateMyEmployeeProfile(ctx, types.UpdateMyEmployeeProfileRequest{
		Phone: &phone, EmergencyContactName: &contact, EmergencyContactPhone: &contactPhone, PhotoURL: &photo,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "e-own" || got.Phone != "0100 123 4567" || got.EmergencyContactName != "Ali" ||
		got.EmergencyContactPhone != "+20 (2) 555-1234" || got.PhotoURL != photo {
		t.Fatalf("updated = %+v", got)
	}
	own, _ := repo.Get(ctx, "Employee", "e-own")
	if own["full_name"] != "Mona Cashier" || own["badge_id"] != "B-1" || own["salary"] != 5000.0 || own["employment_status"] != "active" {
		t.Fatalf("HR-owned fields changed: %+v", own)
	}
	for _, id := range []string{"e-other", "e-own-elsewhere"} {
		row, _ := repo.Get(ctx, "Employee", id)
		if row["phone"] != nil || row["photo_url"] != nil {
			t.Fatalf("%s was written: %+v", id, row)
		}
	}

	empty := ""
	cleared, err := svc.UpdateMyEmployeeProfile(ctx, types.UpdateMyEmployeeProfileRequest{EmergencyContactName: &empty})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.EmergencyContactName != "" || cleared.EmergencyContactPhone != "+20 (2) 555-1234" {
		t.Fatalf("clearing emergency_contact_name = %+v", cleared)
	}

	stranger := testutil.ScopedContext(t, "tenant-test", "company-test", "no-employee", "cashier")
	if _, err := svc.UpdateMyEmployeeProfile(stranger, types.UpdateMyEmployeeProfileRequest{Phone: &phone}); !apperr.IsBadRequest(err) {
		t.Fatalf("user without employee: err = %v, want validation", err)
	}
}

// An employee created with a user account (auth, provisioning) stores no
// salary_type. Saving it must not fail on the stored NULL, whether the save
// sends one field (My Profile) or the whole record back (the edit form).
func TestEmployeeUpdate_StoredNullSalaryType(t *testing.T) {
	repo := newMyProfileTestRepo()
	stored := map[string]any{
		"id": "e-user", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "u-made",
		"full_name": "User Made", "email": "made@example.com", "employment_status": "active",
		"salary_type": nil, "employment_type": nil, "salary": nil, "hourly_rate": nil, "job_title": nil,
		"is_system": false, "is_system_user": true, "is_tenant_admin": true,
	}
	repo.Seed("Employee", stored)
	svc := newLeaveTestService(repo)

	phone := "+20 111 222"
	own := testutil.ScopedContext(t, "tenant-test", "company-test", "u-made", "cashier")
	got, err := svc.UpdateMyEmployeeProfile(own, types.UpdateMyEmployeeProfileRequest{Phone: &phone})
	if err != nil {
		t.Fatalf("saving a contact field: %v", err)
	}
	if got.Phone != phone {
		t.Fatalf("phone = %q", got.Phone)
	}

	admin := testutil.AdminContext(t)
	form := map[string]any{}
	for k, v := range stored {
		form[k] = v
	}
	delete(form, "tenant_id")
	delete(form, "company_id")
	delete(form, "user_id")
	form["job_title"] = "Cashier"
	form["is_tenant_admin"] = false
	if _, err := svc.Employees().Update(admin, "e-user", form); err != nil {
		t.Fatalf("saving the edit form: %v", err)
	}
	row, _ := repo.Get(admin, "Employee", "e-user")
	if row["job_title"] != "Cashier" || row["salary_type"] != nil {
		t.Fatalf("saved = %v", row)
	}
	if row["is_tenant_admin"] != true || row["is_system_user"] != true {
		t.Fatalf("an employee save changed the system flags: %v", row)
	}

	if _, err := svc.Employees().Update(admin, "e-user", map[string]any{"employment_status": nil}); !apperr.IsBadRequest(err) {
		t.Fatalf("clearing employment_status: err = %v, want validation", err)
	}
	if _, err := svc.Employees().Update(admin, "e-user", map[string]any{"salary_type": ""}); !apperr.IsBadRequest(err) {
		t.Fatalf("a blank salary_type: err = %v, want validation", err)
	}
	if _, err := svc.Employees().Update(admin, "e-user", map[string]any{"salary_type": "hourly"}); !apperr.IsBadRequest(err) {
		t.Fatalf("hourly without a rate: err = %v, want validation", err)
	}
}

func TestMyProfilePatch_Validation(t *testing.T) {
	s := func(v string) *string { return &v }
	tests := []struct {
		name    string
		req     types.UpdateMyEmployeeProfileRequest
		wantErr bool
	}{
		{"empty request", types.UpdateMyEmployeeProfileRequest{}, true},
		{"phone with letters", types.UpdateMyEmployeeProfileRequest{Phone: s("call me")}, true},
		{"phone too short", types.UpdateMyEmployeeProfileRequest{Phone: s("12")}, true},
		{"phone too long", types.UpdateMyEmployeeProfileRequest{Phone: s("123456789012345678901234567890123")}, true},
		{"emergency name too long", types.UpdateMyEmployeeProfileRequest{EmergencyContactName: s(string(make([]byte, 201)))}, true},
		{"javascript photo", types.UpdateMyEmployeeProfileRequest{PhotoURL: s("javascript:alert(1)")}, true},
		{"data photo", types.UpdateMyEmployeeProfileRequest{PhotoURL: s("data:image/png;base64,AAAA")}, true},
		{"protocol-relative photo", types.UpdateMyEmployeeProfileRequest{PhotoURL: s("//evil.example.com/p.png")}, true},
		{"valid phone", types.UpdateMyEmployeeProfileRequest{Phone: s("+1 (555) 010-9999")}, false},
		{"relative photo", types.UpdateMyEmployeeProfileRequest{PhotoURL: s("/api/v1/files/abc.png")}, false},
		{"icon photo", types.UpdateMyEmployeeProfileRequest{PhotoURL: s("icon:Smile")}, false},
		{"clear field", types.UpdateMyEmployeeProfileRequest{EmergencyContactPhone: s("  ")}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := myProfilePatch(tc.req)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestMyProfileFunctions_SelfScopedRegistration(t *testing.T) {
	svc := newLeaveTestService(newMyProfileTestRepo())
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)

	for _, name := range []string{"getMyEmployeeProfile", "updateMyEmployeeProfile"} {
		perm, ok := reg.GetPermission(name)
		if !ok || !perm.AllowAll {
			t.Fatalf("%s permission = %+v (%v), want allow-all", name, perm, ok)
		}
	}
	if !reg.IsReadOnly("getMyEmployeeProfile") || reg.IsReadOnly("updateMyEmployeeProfile") {
		t.Fatal("only getMyEmployeeProfile is read-only")
	}

	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "me", "cashier")
	for _, payload := range []string{
		`{"full_name":"New Name"}`,
		`{"badge_id":"B-9"}`,
		`{"id":"e-other","phone":"0100"}`,
	} {
		if _, err := reg.Dispatch(ctx, "updateMyEmployeeProfile", json.RawMessage(payload)); err == nil {
			t.Fatalf("payload %s was accepted", payload)
		}
	}
	out, err := reg.Dispatch(ctx, "getMyEmployeeProfile", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if res := out.(*types.MyEmployeeProfileResponse); res.Employee == nil || res.Employee.ID != "e-own" {
		t.Fatalf("getMyEmployeeProfile = %+v", res)
	}
}
