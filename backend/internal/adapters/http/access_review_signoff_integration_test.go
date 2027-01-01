//go:build integration

package http_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/auth/duties"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// newAccessWorld is an approvalsWorld with the permission pairs and the access
// review.
func newAccessWorld(t *testing.T) *approvalsWorld {
	w := newApprovalsWorld(t)
	duties.RegisterFunctions(w.registry, duties.New(w.deps.DB, w.deps.TxMgr, w.deps.CRUD))
	return w
}

// give adds a role to a user: a custom one when roleID is set.
func (w *approvalsWorld) give(user, role, roleID string, branches ...string) string {
	w.t.Helper()
	id := uuid.NewString()
	w.exec(`INSERT INTO user_roles (id, tenant_id, company_id, member_id, role_type, role_id, is_active, status, warehouse_ids)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), true, 'active', COALESCE($7::text[], '{}'))`, id, w.tenantID, w.companyID, user, role, roleID, branches)
	return id
}

// pairKeys reads the pairs of an answer as "first+second".
func pairKeys(raw any) []string {
	out := []string{}
	list, _ := raw.([]any)
	for _, item := range list {
		p := item.(map[string]any)
		out = append(out, p["first"].(string)+"+"+p["second"].(string))
	}
	return out
}

func (w *approvalsWorld) reviewed(as string, user string) map[string]any {
	w.t.Helper()
	for _, item := range w.ok(as, "company_admin", "getAccessReview", nil)["people"].([]any) {
		if p := item.(map[string]any); p["user_id"] == user {
			return p
		}
	}
	return nil
}

const vendorAndPayment = "payment:create+vendor:create"

// Two roles that are fine alone put a supplier and its payment in one pair of
// hands: giving the second one warns, and the report names who holds both.
func TestPermissionPairsWarnAboutASecondRole(t *testing.T) {
	w := newAccessWorld(t)
	admin := w.member("company_admin")
	buyer := seedCustomRole(w.ctx, t, w.db, w.tenantID, `{}`, "vendor:view", "vendor:create")
	payer := seedCustomRole(w.ctx, t, w.db, w.tenantID, `{}`, "payment:view", "payment:create")
	clerk := w.member("employee")
	w.give(clerk, "employee", buyer)

	ask := map[string]any{"user_id": clerk, "roles": []map[string]any{{"role_type": "employee", "role_id": payer}}}
	answer := w.ok(admin, "company_admin", "previewPermissionPairs", ask)
	if got := pairKeys(answer["pairs"]); !slices.Contains(got, vendorAndPayment) || len(pairKeys(answer["already"])) != 0 {
		t.Fatalf("giving the paying role warned about %v, already %v", got, answer["already"])
	}
	if p := w.reviewed(admin, clerk); len(pairKeys(p["pairs"])) != 0 {
		t.Fatalf("before the second role the clerk holds %v", p["pairs"])
	}

	assignment := w.give(clerk, "employee", payer)
	if got := pairKeys(w.reviewed(admin, clerk)["pairs"]); !slices.Contains(got, vendorAndPayment) {
		t.Fatalf("the report says the clerk holds %v", got)
	}
	// Asked again it is not new, and changing the paying role away takes it off.
	answer = w.ok(admin, "company_admin", "previewPermissionPairs", ask)
	if len(pairKeys(answer["pairs"])) != 0 || !slices.Contains(pairKeys(answer["already"]), vendorAndPayment) {
		t.Fatalf("asked again: %v", answer)
	}
	answer = w.ok(admin, "company_admin", "previewPermissionPairs", map[string]any{"user_id": clerk, "except_assignment_ids": []string{assignment}})
	if len(pairKeys(answer["already"])) != 0 {
		t.Fatalf("without the paying role: %v", answer)
	}

	// A role being written, on its own word and over the built-in one's.
	draft := func(granted bool, never ...string) []string {
		restrictions := []map[string]any{}
		for _, area := range never {
			restrictions = append(restrictions, map[string]any{"resource": area, "action": "create"})
		}
		return pairKeys(w.ok(admin, "company_admin", "previewPermissionPairs", map[string]any{"base_role_type": "employee", "restrictions": restrictions, "permissions": []map[string]any{
			{"resource": "vendor", "action": "create", "granted": true}, {"resource": "payment", "action": "create", "granted": granted},
		}})["pairs"])
	}
	if !slices.Contains(draft(true), vendorAndPayment) || slices.Contains(draft(false), vendorAndPayment) ||
		slices.Contains(draft(true, "vendors"), vendorAndPayment) || slices.Contains(draft(true, "*"), vendorAndPayment) {
		t.Fatalf("a drafted role: %v and %v", draft(true), draft(false))
	}

	// Switched off, nothing warns; the pair stays on the list.
	off := map[string]any{"first": "vendor:create", "second": "payment:create", "mode": "off", "reason": ""}
	w.ok(admin, "company_admin", "savePermissionPair", off)
	w.ok(admin, "company_admin", "savePermissionPair", off)
	if got := pairKeys(w.reviewed(admin, clerk)["pairs"]); slices.Contains(got, vendorAndPayment) {
		t.Fatalf("switched off, the report still says %v", got)
	}
	if n := w.text(`SELECT count(*)::text FROM audit_logs WHERE tenant_id = $1::uuid AND entity_type = 'PermissionPair'`, w.tenantID); n != "1" {
		t.Fatalf("%s audit entries for one change", n)
	}
	w.refused(admin, "company_admin", "removePermissionPair", map[string]any{"first": "vendor:create", "second": "payment:create"}, "Switch it off")

	// An administrator holds everything and is named as that, once.
	if p := w.reviewed(admin, admin); p["administrator"] != true || len(pairKeys(p["pairs"])) != 0 {
		t.Fatalf("the administrator is %v", p)
	}
}

func TestPermissionPairsAreTheAdministratorsToChange(t *testing.T) {
	w := newAccessWorld(t)
	admin, manager, cashier := w.member("company_admin"), w.member("manager"), w.member("cashier")
	own := map[string]any{"first": "coupon:create", "second": "sale:create", "mode": "warn", "reason": "Could give away stock."}
	w.refused(manager, "manager", "savePermissionPair", own, "insufficient permissions")
	w.refused(cashier, "cashier", "listPermissionPairs", nil, "")
	w.refused(cashier, "cashier", "getAccessReview", nil, "")
	w.refused(cashier, "cashier", "previewPermissionPairs", map[string]any{"user_id": manager}, "cannot give")
	w.refused(admin, "company_admin", "savePermissionPair", map[string]any{"first": "coupon:create", "second": "coupon:create", "mode": "warn"}, "two different")
	w.refused(admin, "company_admin", "savePermissionPair", map[string]any{"first": "*:create", "second": "coupon:create", "mode": "warn"}, "choose the area")
	w.refused(admin, "company_admin", "savePermissionPair", map[string]any{"first": "teapot:create", "second": "coupon:create", "mode": "warn"}, "never warn")

	w.ok(admin, "company_admin", "savePermissionPair", own)
	list := func(as, role string) []string { return pairKeys(w.ok(as, role, "listPermissionPairs", nil)["pairs"]) }
	if !slices.Contains(list(manager, "manager"), "coupon:create+sale:create") {
		t.Fatalf("the manager sees %v", list(manager, "manager"))
	}

	// Another company of another workspace has its own list.
	tenantID, companyID := w.tenantID, w.companyID
	w.tenantID, w.companyID = uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(w.ctx, t, w.db, w.tenantID, w.companyID, "IT Other", "Other")
	stranger := w.member("company_admin")
	if slices.Contains(list(stranger, "company_admin"), "coupon:create+sale:create") || len(w.ok(stranger, "company_admin", "getAccessReview", nil)["people"].([]any)) != 1 {
		t.Fatal("a stranger sees the company's pairs or people")
	}
	w.refused(stranger, "company_admin", "previewPermissionPairs", map[string]any{"roles": []map[string]any{{"role_type": "employee", "role_id": uuid.NewString()}}}, "not found")
	w.tenantID, w.companyID = tenantID, companyID

	gone := map[string]any{"first": "sale:create", "second": "coupon:create"}
	w.ok(admin, "company_admin", "removePermissionPair", gone)
	w.ok(admin, "company_admin", "removePermissionPair", gone)
	if slices.Contains(list(admin, "company_admin"), "coupon:create+sale:create") {
		t.Fatal("the removed pair is still listed")
	}
}

// Who has access is signed off as it was looked at: a list that changed in the
// meantime is refused, a second click records nothing more, and what is kept
// holds no names.
func TestAccessReviewIsSignedOffAsItWasSeen(t *testing.T) {
	w := newAccessWorld(t)
	admin, manager := w.member("company_admin"), w.member("manager")
	branch := uuid.NewString()
	w.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Giza branch')`, branch, w.tenantID, w.companyID)
	cashier := w.member("cashier", branch)
	w.exec(`UPDATE workspace_members SET last_login_at = '2026-11-02T09:00:00Z' WHERE id = $1`, cashier)
	suspended := w.member("sales_rep")
	w.exec(`UPDATE workspace_members SET status = 'suspended' WHERE id = $1`, suspended)
	left := w.member("viewer")
	w.exec(`UPDATE user_roles SET is_active = false WHERE member_id = $1`, left)

	review := w.ok(admin, "company_admin", "getAccessReview", nil)
	if n := len(review["people"].([]any)); n != 4 {
		t.Fatalf("%d people with access, want 4", n)
	}
	p := w.reviewed(admin, cashier)
	role := p["roles"].([]any)[0].(map[string]any)
	if role["role_type"] != "cashier" || role["branches"].([]any)[0] != "Giza branch" || p["last_sign_in"] != "2026-11-02T09:00:00Z" || p["can_sign_in"] != true {
		t.Fatalf("the cashier is %v", p)
	}
	if w.reviewed(admin, suspended)["can_sign_in"] != false || w.reviewed(admin, left) != nil {
		t.Fatal("a suspended account may sign in, or somebody without a role is listed")
	}

	seen := map[string]any{"fingerprint": review["fingerprint"], "note": "Checked with the owner"}
	w.refused(manager, "manager", "signOffAccessReview", seen, "insufficient permissions")
	second := w.give(cashier, "inventory_staff", "")
	w.refused(admin, "company_admin", "signOffAccessReview", seen, "changed since")
	w.exec(`DELETE FROM user_roles WHERE id = $1`, second)

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Go(func() { codes[i], _, _ = w.as(admin, "company_admin", "signOffAccessReview", seen) })
	}
	wg.Wait()
	if codes[0] != http.StatusOK || codes[1] != http.StatusOK || w.text(`SELECT count(*)::text FROM access_reviews WHERE company_id = $1`, w.companyID) != "1" {
		t.Fatalf("two clicks answered %v", codes)
	}
	kept := w.text(`SELECT people::text FROM access_reviews WHERE company_id = $1`, w.companyID)
	if strings.Contains(kept, "staff.example.com") || !strings.Contains(kept, cashier) || !strings.Contains(kept, "Giza branch") {
		t.Fatalf("kept: %s", kept)
	}

	signed := w.ok(admin, "company_admin", "getAccessReview", nil)["signed"].([]any)
	if len(signed) != 1 {
		t.Fatalf("signed reviews: %v", signed)
	}
	latest := signed[0].(map[string]any)
	if latest["signed_off_by"] != admin || latest["note"] != "Checked with the owner" || latest["people_count"] != float64(4) {
		t.Fatalf("the signed review is %v", latest)
	}
	opened, _ := json.Marshal(w.ok(admin, "company_admin", "getSignedAccessReview", map[string]any{"id": latest["id"]}))
	if !strings.Contains(string(opened), cashier[:8]+"@staff.example.com") {
		t.Fatalf("opened, the review names nobody: %s", opened)
	}
	// A role that hides addresses hides them here too.
	hides := seedCustomRole(w.ctx, t, w.db, w.tenantID, `{"user":{"email":false}}`, "accesscontrol:manage", "accesscontrol:view", "user:view")
	auditor := w.member("employee")
	ctx := tenant.WithScope(w.ctx, tenant.Scope{TenantID: w.tenantID, CompanyID: w.companyID, UserID: auditor, Role: "employee", RoleID: hides, BaseRoleType: "employee"})
	svc := duties.New(w.deps.DB, w.deps.TxMgr, w.deps.CRUD)
	now, err := svc.Review(ctx, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	then, err := svc.Signed(ctx, duties.SignedReviewRequest{ID: latest["id"].(string)})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range slices.Concat(now.People, then.People) {
		if p.Email != "" {
			t.Fatalf("a role that hides addresses reads %q", p.Email)
		}
	}
}

// Erasing somebody takes their name and last sign-in out of what was signed off.
func TestAccessReviewForgetsAnErasedPerson(t *testing.T) {
	w := newAccessWorld(t)
	admin, clerk := w.member("company_admin"), w.member("cashier")
	w.exec(`UPDATE workspace_members SET last_login_at = '2026-11-02T09:00:00Z' WHERE id = ANY ($1::uuid[])`, []string{admin, clerk})
	seen := w.ok(admin, "company_admin", "getAccessReview", nil)["fingerprint"]
	w.ok(admin, "company_admin", "signOffAccessReview", map[string]any{"fingerprint": seen, "note": ""})
	for _, table := range authPersonalData() {
		if table.Table == "access_reviews" {
			w.exec(`UPDATE access_reviews t SET people = `+table.Set["people"]+` WHERE t.tenant_id::text = $1 AND $2 <> '' AND `+table.Match(), w.tenantID, "x", []string{clerk})
		}
	}
	var people []duties.PersonAccess
	if err := json.Unmarshal([]byte(w.text(`SELECT people::text FROM access_reviews WHERE company_id = $1`, w.companyID)), &people); err != nil || len(people) != 2 {
		t.Fatalf("%v %v", people, err)
	}
	for _, p := range people {
		if (p.LastSignIn == "") != (p.UserID == clerk) {
			t.Fatalf("after the erasure: %+v", p)
		}
	}
}

func authPersonalData() []pluginkit.PersonalTable {
	for _, manifest := range pluginkit.All() {
		if manifest.ID == "auth" {
			return manifest.PersonalData
		}
	}
	return nil
}
