//go:build integration

package erp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	billingrepo "github.com/LinearBits/linear-erp/internal/modules/billing/repository"
	billingtypes "github.com/LinearBits/linear-erp/internal/modules/billing/types"
	invservice "github.com/LinearBits/linear-erp/internal/modules/invitations/service"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// onPlan puts the workspace on a plan of its own; nil is no limit.
func (s *rolesShop) onPlan(people, companies, tills any) {
	s.t.Helper()
	code := "limits-" + uuid.NewString()[:8]
	_, err := s.pool.Exec(s.ctx, `INSERT INTO platform_plans (code, name, people_limit, company_limit, till_limit, is_active)
		VALUES ($1, 'Corner shop', $2, $3, $4, false)`, code, people, companies, tills)
	require.NoError(s.t, err)
	s.t.Cleanup(func() {
		_, _ = s.pool.Exec(context.Background(), `DELETE FROM platform_plans WHERE code = $1`, code)
	})
	_, err = s.pool.Exec(s.ctx, `UPDATE tenants SET subscription_plan = $2 WHERE id = $1`, s.tenantID, " "+strings.ToUpper(code))
	require.NoError(s.t, err)
}

func (s *rolesShop) usage() map[string][2]any {
	s.t.Helper()
	code, body := s.fn(s.owner, "getWorkspaceUsage", map[string]any{})
	require.Equal(s.t, http.StatusOK, code, "usage: %+v", body)
	out := map[string][2]any{}
	data := body["data"].(map[string]any)
	for _, kind := range []string{"people", "companies", "tills"} {
		use := data[kind].(map[string]any)
		out[kind] = [2]any{use["used"], use["limit"]}
	}
	return out
}

func (s *rolesShop) refusedBy(limit string, code int, body map[string]any, says string) {
	s.t.Helper()
	require.Equal(s.t, http.StatusConflict, code, "%+v", body)
	require.Contains(s.t, asJSON(s.t, body), says)
	require.Contains(s.t, asJSON(s.t, body), `"plan_limit":"`+limit+`"`)
}

func (s *rolesShop) assign(userID, role string) (int, map[string]any) {
	return s.fn(s.owner, "assignUserRole", map[string]any{"user_id": userID, "role_type": role, "company_id": s.companyID, "scope": "company"})
}

func (s *rolesShop) record(entity, id, action string, body map[string]any) (int, map[string]any) {
	method, path := http.MethodPost, "/api/v1/entities/"+entity
	switch {
	case action != "":
		path += "/" + id + "/" + action
	case id != "":
		method, path = http.MethodPut, path+"/"+id
	}
	return s.callIn(s.companyID, s.owner, method, path, body)
}

// together runs n attempts at the same moment and returns how many got through;
// every other one must be a refusal by the limit.
func (s *rolesShop) together(n int, limit string, attempt func(i int) (int, map[string]any)) int {
	s.t.Helper()
	codes, bodies := make([]int, n), make([]map[string]any, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			codes[i], bodies[i] = attempt(i)
		})
	}
	close(start)
	wg.Wait()
	won := 0
	for i, code := range codes {
		if code < 300 {
			won++
			continue
		}
		s.refusedBy(limit, code, bodies[i], "plan covers")
	}
	return won
}

func openLimitsShop(t *testing.T, name string) (*rolesShop, *rolesShop) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	t.Cleanup(cancel)
	rt, pool := openRolesRuntime(ctx, t)
	return openRolesShop(ctx, t, rt, pool, name), openRolesShop(ctx, t, rt, pool, name+" Two")
}

// A plan that covers three people gives the fourth nobody's place: whichever
// way access is given, it is refused in plain words, and everything the three
// have goes on working.
func TestAPlanCoversSoManyPeople(t *testing.T) {
	shop, other := openLimitsShop(t, "People Limit")
	other.onPlan(nil, nil, nil)
	ann, annID := shop.person("Ann")
	_, benID := shop.person("Ben")
	_, calID := shop.person("Cal")

	shop.onPlan(nil, nil, nil)
	shop.give(annID, "cashier")
	require.Equal(t, [2]any{float64(2), nil}, shop.usage()["people"], "the owner and Ann, without a limit")

	shop.onPlan(3, nil, nil)
	benRole := shop.give(benID, "cashier")
	require.Equal(t, [2]any{float64(3), float64(3)}, shop.usage()["people"])

	const says = "covers 3 people, and every place is taken"
	code, body := shop.assign(calID, "cashier")
	shop.refusedBy("people", code, body, says)
	code, body = shop.fn(shop.owner, "assignUserRoles", map[string]any{"assignments": []map[string]any{
		{"user_id": calID, "role_type": "cashier", "company_id": shop.companyID, "scope": "company"},
	}})
	shop.refusedBy("people", code, body, says)
	code, body = shop.fn(shop.owner, "bulkUpdateUserRoles", map[string]any{"updates": []map[string]any{{"user_id": calID, "role": "cashier"}}})
	require.Equal(t, http.StatusOK, code, "%+v", body)
	require.Contains(t, asJSON(t, body), says)
	code, body = shop.fn(shop.owner, "createUserWithDetails", map[string]any{
		"email": uniqueEmail("dan"), "password": "Sturdy-Pass-91!", "full_name": "Dan", "role": "cashier",
	})
	shop.refusedBy("people", code, body, says)
	code, body = shop.fn(shop.owner, "createPosStaff", map[string]any{"full_name": "Eve", "pin": "7419", "pos_role": "cashier"})
	shop.refusedBy("people", code, body, says)
	code, body = shop.callIn(shop.companyID, shop.owner, http.MethodPost, "/api/v1/companies/"+shop.companyID+"/invitations",
		map[string]any{"email": uniqueEmail("fay"), "role": "cashier"})
	shop.refusedBy("people", code, body, says)
	var left int
	require.NoError(t, shop.pool.QueryRow(shop.ctx, `SELECT (SELECT count(*) FROM employees WHERE tenant_id = $1 AND full_name IN ('Dan', 'Eve'))
		+ (SELECT count(*) FROM workspace_members WHERE tenant_id = $1 AND full_name IN ('Dan', 'Eve'))
		+ (SELECT count(*) FROM company_invitations WHERE tenant_id = $1)`, shop.tenantID).Scan(&left))
	require.Zero(t, left, "a refusal leaves nothing behind")

	// Somebody who has a place takes no second one, and keeps working.
	shop.give(annID, "supervisor")
	code, body = shop.fn(shop.owner, "updateUser", map[string]any{"user_id": annID, "full_name": "Ann Lee"})
	require.Equal(t, http.StatusOK, code, "%+v", body)
	require.NotEmpty(t, shop.may(shop.companyID, ann, "Product"))

	// Closing an account frees its place; opening it again needs one.
	code, body = shop.fn(shop.owner, "updateUser", map[string]any{"user_id": benID, "status": "inactive"})
	require.Equal(t, http.StatusOK, code, "%+v", body)
	calRole := shop.give(calID, "cashier")
	code, body = shop.fn(shop.owner, "updateUser", map[string]any{"user_id": benID, "status": "active"})
	shop.refusedBy("people", code, body, says)
	code, body = shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": calRole})
	require.Equal(t, http.StatusOK, code, "%+v", body)
	code, body = shop.fn(shop.owner, "updateUser", map[string]any{"user_id": benID, "status": "active"})
	require.Equal(t, http.StatusOK, code, "%+v", body)

	// So does going on leave, which closes the sign-in, and coming back.
	var benRecord string
	require.NoError(t, shop.pool.QueryRow(shop.ctx, `SELECT id FROM employees WHERE user_id = $1`, benID).Scan(&benRecord))
	code, body = shop.record("Employee", benRecord, "", map[string]any{"employment_status": "on_leave"})
	require.Equal(t, http.StatusOK, code, "%+v", body)
	calRole = shop.give(calID, "cashier")
	code, body = shop.record("Employee", benRecord, "", map[string]any{"employment_status": "active"})
	shop.refusedBy("people", code, body, says)
	code, body = shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": calRole})
	require.Equal(t, http.StatusOK, code, "%+v", body)
	code, body = shop.record("Employee", benRecord, "", map[string]any{"employment_status": "active"})
	require.Equal(t, http.StatusOK, code, "%+v", body)

	// A smaller plan takes nothing away.
	shop.onPlan(1, nil, nil)
	require.Equal(t, [2]any{float64(3), float64(1)}, shop.usage()["people"])
	code, body = shop.fn(shop.owner, "updateUserRoleAssignment", map[string]any{"assignment_id": benRole, "role_type": "supervisor"})
	require.Equal(t, http.StatusOK, code, "%+v", body)
	require.NotEmpty(t, shop.may(shop.companyID, ann, "Product"))

	// The other workspace has places of its own.
	require.Equal(t, [2]any{float64(1), nil}, other.usage()["people"])
}

func TestTheLastPlaceGoesToOnePerson(t *testing.T) {
	shop, _ := openLimitsShop(t, "Last Place")
	const people = 6
	ids := make([]string, people)
	for i := range ids {
		_, ids[i] = shop.person(fmt.Sprintf("Person %d", i))
	}
	shop.onPlan(2, nil, nil)
	require.Equal(t, 1, shop.together(people, "people", func(i int) (int, map[string]any) {
		if i%2 == 0 {
			return shop.fn(shop.owner, "createPosStaff", map[string]any{"full_name": fmt.Sprintf("Till %d", i), "pin": fmt.Sprintf("74%d9", i), "pos_role": "cashier"})
		}
		return shop.assign(ids[i], "cashier")
	}))
	require.Equal(t, [2]any{float64(2), float64(2)}, shop.usage()["people"])
}

// An invitation sent while there was room is refused when there is none, in
// words for the person invited, and works again once there is.
func TestAnInvitationNeedsAPlaceWhenItIsAccepted(t *testing.T) {
	shop, _ := openLimitsShop(t, "Invite Limit")
	email := uniqueEmail("invited")
	invitation := seedInvitation(shop.ctx, t, shop.pool, email, shop.tenantID, shop.companyID, "cashier", time.Now().Add(time.Hour))
	accept := func() error {
		_, err := shop.rt.AcceptInvitationForEmail(shop.ctx, AcceptInvitationRequest{Email: email, InvitationID: invitation})
		return err
	}
	shop.onPlan(2, nil, nil)
	var refusal *ClientError
	require.True(t, errors.As(accept(), &refusal))
	require.Equal(t, http.StatusConflict, refusal.Status)
	require.Equal(t, invservice.NoRoomMessage, refusal.Message)

	shop.onPlan(3, nil, nil)
	require.NoError(t, accept())
	require.Equal(t, [2]any{float64(3), float64(3)}, shop.usage()["people"])
}

func TestAPlanCoversSoManyCompaniesAndTills(t *testing.T) {
	shop, other := openLimitsShop(t, "Company Limit")
	other.onPlan(nil, nil, nil)
	shop.onPlan(nil, 2, 2)
	require.Equal(t, map[string][2]any{
		"people": {float64(1), nil}, "companies": {float64(1), float64(2)}, "tills": {float64(1), float64(2)},
	}, shop.usage())

	addCompany := func(name string) (int, map[string]any) {
		return shop.record("Company", "", "", map[string]any{"name": name + " " + uuid.NewString()[:6], "currency": "USD", "country": "Egypt"})
	}
	require.Equal(t, 1, shop.together(4, "companies", func(i int) (int, map[string]any) { return addCompany(fmt.Sprintf("Branch %d", i)) }))
	var second string
	require.NoError(t, shop.pool.QueryRow(shop.ctx, `SELECT id FROM companies WHERE tenant_id = $1 AND id <> $2`, shop.tenantID, shop.companyID).Scan(&second))
	require.Equal(t, [2]any{float64(2), float64(2)}, shop.usage()["companies"])
	require.Equal(t, [2]any{float64(2), float64(2)}, shop.usage()["tills"], "a new company comes with a till while there is one left")

	addTill := func() (int, map[string]any) {
		return shop.record("Register", "", "", map[string]any{"name": "Till " + uuid.NewString()[:6]})
	}
	code, body := addTill()
	shop.refusedBy("tills", code, body, "covers 2 tills, and that many are in use")

	// Saving what is there is never refused.
	code, body = shop.record("Company", second, "", map[string]any{"name": "Renamed", "is_active": true})
	require.Equal(t, http.StatusOK, code, "%+v", body)
	var till string
	require.NoError(t, shop.pool.QueryRow(shop.ctx, `SELECT id FROM registers WHERE company_id = $1`, shop.companyID).Scan(&till))
	code, body = shop.record("Register", till, "", map[string]any{"name": "Front", "is_active": true})
	require.Equal(t, http.StatusOK, code, "%+v", body)

	// Retiring a till frees it for another; the first then has to wait.
	code, body = shop.record("Register", till, "archive", nil)
	require.Equal(t, http.StatusOK, code, "%+v", body)
	require.Equal(t, 1, shop.together(3, "tills", func(int) (int, map[string]any) { return addTill() }))
	code, body = shop.record("Register", till, "restore", nil)
	shop.refusedBy("tills", code, body, "covers 2 tills")

	// An archived company takes no place, nor do its tills. It comes back only
	// when there is room for it and for them.
	code, body = shop.record("Company", second, "archive", nil)
	require.Equal(t, http.StatusOK, code, "%+v", body)
	require.Equal(t, [2]any{float64(1), float64(2)}, shop.usage()["tills"])
	code, body = addTill()
	require.Less(t, code, 300, "%+v", body)
	code, body = shop.record("Company", second, "restore", nil)
	shop.refusedBy("tills", code, body, "with this company the workspace would have 3 tills, and its plan covers 2")

	// With no till left a new company opens without one.
	code, body = addCompany("Third")
	require.Less(t, code, 300, "%+v", body)
	require.Equal(t, [2]any{float64(2), float64(2)}, shop.usage()["tills"])
	code, body = shop.record("Company", second, "restore", nil)
	shop.refusedBy("companies", code, body, "covers 2 companies, and that many are open")

	require.Equal(t, map[string][2]any{"people": {float64(1), nil}, "companies": {float64(1), nil}, "tills": {float64(1), nil}}, other.usage())
}

// The operator's plan editor keeps the limits, and a plan without them is
// unlimited, as every plan made before them is.
func TestAPlanKeepsItsLimits(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	repo := billingrepo.NewRepository(pool)
	code := "kept-" + uuid.NewString()[:8]
	defer func() { _, _ = pool.Exec(context.Background(), `DELETE FROM platform_plans WHERE code = $1`, code) }()

	plan := billingtypes.Plan{Code: code, Name: "Kept", Currency: "usd", IncludedModules: []string{}}
	stored, err := repo.InsertPlan(ctx, plan)
	require.NoError(t, err)
	require.True(t, stored)
	read, err := repo.GetPlan(ctx, code)
	require.NoError(t, err)
	require.Nil(t, read.PeopleLimit)
	require.Nil(t, read.CompanyLimit)
	require.Nil(t, read.TillLimit)

	people, companies, tills := 5, 2, 3
	plan.PeopleLimit, plan.CompanyLimit, plan.TillLimit = &people, &companies, &tills
	_, err = repo.UpdatePlan(ctx, plan)
	require.NoError(t, err)
	read, err = repo.GetPlan(ctx, code)
	require.NoError(t, err)
	require.Equal(t, []int{5, 2, 3}, []int{*read.PeopleLimit, *read.CompanyLimit, *read.TillLimit})
}
