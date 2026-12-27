//go:build integration

package http_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	customersmodule "github.com/LinearBits/linear-erp/internal/modules/customers"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// approvalsWorld is a commsWorld with customers (whose credit limits an approval
// chain covers) and the functions of the Approvals inbox, checked with the roles
// people really hold.
type approvalsWorld struct {
	*commsWorld
	functions http.Handler
}

func newApprovalsWorld(t *testing.T) *approvalsWorld {
	w := &approvalsWorld{commsWorld: newCommsWorld(t, func(d pluginkit.ServiceDeps) pluginkit.Module {
		svc := customersservice.NewService(d)
		customersmodule.RegisterCRUDServices(d.EntityCRUD, svc)
		return customersmodule.NewModule(d, svc)
	})}
	systemservice.RegisterGlobalCRUDEntities(w.deps, nil)
	systemservice.RegisterApprovalNotifications(w.bus, w.deps)
	authz := pluginkit.AuthorizationFromRegistry(w.deps.Registry)
	systemservice.RegisterFunctions(w.registry, systemservice.NewService(w.deps, nil, nil))
	systemservice.RegisterApprovalStandInFunctions(w.registry, w.deps, authz)
	systemservice.RegisterPendingApprovals(w.registry, authz, w.deps.TxMgr, w.deps.CRUD)
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: repository.NewPostgresEntityRepository(w.app), Registry: w.registry, Authz: authz,
	})
	if err != nil {
		t.Fatal(err)
	}
	w.functions = handler.Routes()
	return w
}

// as calls a function as user with the role they hold; it returns the status and
// the answer's data, or its text when it was refused.
func (w *approvalsWorld) as(user, role, function string, body map[string]any) (int, map[string]any, string) {
	w.t.Helper()
	routes := testutil.NewIntegrationScopeMiddleware(w.tenantID, w.companyID, user, role)(w.functions)
	rec := doFunctionPostIT(w.t, routes, "/"+function, body)
	var out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out.Data, rec.Body.String()
}

func (w *approvalsWorld) ok(user, role, function string, body map[string]any) map[string]any {
	w.t.Helper()
	code, data, text := w.as(user, role, function, body)
	if code != http.StatusOK {
		w.t.Fatalf("%s as %s: %d %s", function, role, code, text)
	}
	return data
}

func (w *approvalsWorld) refused(user, role, function string, body map[string]any, says string) {
	w.t.Helper()
	code, _, text := w.as(user, role, function, body)
	if code < 400 || code >= 500 || !strings.Contains(text, says) {
		w.t.Fatalf("%s as %s: %d %s, want it refused with %q", function, role, code, text, says)
	}
}

func (w *approvalsWorld) day(offset int) string {
	return w.now.AddDate(0, 0, offset).Format(time.DateOnly)
}

// chain routes the company's credit limits to stages, each a list of approver
// tokens' JSON.
func (w *approvalsWorld) chain(stages string) {
	w.exec(`INSERT INTO approval_chains (id, tenant_id, company_id, name, record_type, is_active, stages, version)
		VALUES ($1, $2, $3, 'Credit', 'customer_credit_limit', true, $4, 1)`, uuid.NewString(), w.tenantID, w.companyID, stages)
}

// creditRequest asks for a customer's credit limit as user and returns the
// approval request.
func (w *approvalsWorld) creditRequest(user string) (customerID, requestID string) {
	w.t.Helper()
	rec := w.sendAs(user, w.companyID, http.MethodPost, "/entities/Customer", map[string]any{"full_name": "Credit " + uuid.NewString()[:6], "credit_limit": 500, "allow_credit": true})
	var out struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if rec.Code >= 300 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		w.t.Fatalf("create customer: %d %s", rec.Code, rec.Body.String())
	}
	return out.Data.ID, w.text(`SELECT id FROM approval_workflows WHERE entity_id = $1`, out.Data.ID)
}

func (w *approvalsWorld) limit(customerID string) string {
	return w.text(`SELECT trunc(COALESCE(credit_limit, 0))::text FROM customers WHERE id = $1`, customerID)
}

func (w *approvalsWorld) lastDecision(requestID string) map[string]any {
	w.t.Helper()
	var history []map[string]any
	if err := json.Unmarshal([]byte(w.text(`SELECT approvals::text FROM approval_workflows WHERE id = $1`, requestID)), &history); err != nil || len(history) == 0 {
		w.t.Fatalf("history of %s: %v %v", requestID, history, err)
	}
	return history[len(history)-1]
}

const approve = "approved"

// The manager a chain names goes away and names a supervisor. The supervisor,
// who could decide nothing of it before, decides what waits for the manager, in
// the manager's name, until it is handed back.
func TestStandInDecidesForAnAbsentApprover(t *testing.T) {
	w := newApprovalsWorld(t)
	manager, supervisor, clerk := w.member("manager"), w.member("supervisor"), w.member("cashier")
	requester := w.member("company_admin")
	w.chain(`[{"name":"Sales","approver":{"type":"user","user_id":"` + manager + `"},"required_approvals":1}]`)
	customer, request := w.creditRequest(requester)
	decide := func(id string) map[string]any { return map[string]any{"approval_id": id, "decision": approve} }

	w.refused(supervisor, "supervisor", "decideApprovalRequest", decide(request), "You are not one of")
	w.refused(clerk, "cashier", "saveApprovalStandIn", map[string]any{"stand_in_id": supervisor, "starts_on": w.day(0), "ends_on": w.day(3)}, "")
	w.refused(manager, "manager", "saveApprovalStandIn", map[string]any{"stand_in_id": clerk, "starts_on": w.day(0), "ends_on": w.day(3)}, "already decide approval requests")
	w.refused(manager, "manager", "saveApprovalStandIn", map[string]any{"stand_in_id": manager, "starts_on": w.day(0), "ends_on": w.day(3)}, "somebody else")
	saved := w.ok(manager, "manager", "saveApprovalStandIn", map[string]any{"stand_in_id": supervisor, "starts_on": w.day(0), "ends_on": w.day(3), "record_types": []string{}})
	if saved["state"] != "active" || saved["approver_id"] != manager {
		t.Fatalf("saved = %v", saved)
	}
	w.refused(manager, "manager", "saveApprovalStandIn", map[string]any{"stand_in_id": requester, "starts_on": w.day(2), "ends_on": w.day(9)}, "already stands in")
	if got := w.notices("approval")[supervisor]; len(got) != 1 || !strings.Contains(got[0].Message, "You decide the approval requests that wait for manager") {
		t.Fatalf("the stand-in was told %+v", got)
	}

	// The inbox and the record's page say the supervisor decides it, and for whom.
	pending := w.ok(supervisor, "supervisor", "getPendingApprovals", map[string]any{"record_type": "customer_credit_limit", "record_ids": []string{customer}})
	if items := pending["items"].([]any); len(items) != 1 || items[0].(map[string]any)["can_decide"] != true {
		t.Fatalf("pending = %v", pending)
	}
	row, err := crud.Get("ApprovalWorkflow").Get(tenant.WithScope(w.ctx, tenant.Scope{TenantID: w.tenantID, CompanyID: w.companyID, UserID: supervisor, Role: "supervisor"}), request)
	if err != nil || row[systemservice.DecidesForField] != manager {
		t.Fatalf("decides_for = %v, %v", row[systemservice.DecidesForField], err)
	}

	w.ok(supervisor, "supervisor", "decideApprovalRequest", decide(request))
	if w.limit(customer) != "500" {
		t.Fatalf("limit = %s", w.limit(customer))
	}
	if got := w.lastDecision(request); got["approver_user_id"] != supervisor || got[approvalchain.HistoryOnBehalfKey] != manager || got["approver_role"] != "manager" {
		t.Fatalf("decision = %v", got)
	}
	if got := w.notices("approval")[manager]; len(got) == 0 || !strings.Contains(got[len(got)-1].Message, "Your stand-in decided for you") {
		t.Fatalf("the approver was told %+v", got)
	}

	// Handed back: nothing is theirs to decide any more. Twice changes nothing.
	_, second := w.creditRequest(requester)
	if got := w.notices("approval")[supervisor]; !strings.Contains(got[len(got)-1].Title, "waiting for your approval") {
		t.Fatalf("the stand-in was not told of the next request: %+v", got)
	}
	for range 2 {
		if ended := w.ok(supervisor, "supervisor", "endApprovalStandIn", map[string]any{"id": saved["id"]}); ended["state"] != "ended" {
			t.Fatalf("ended = %v", ended)
		}
	}
	w.refused(supervisor, "supervisor", "decideApprovalRequest", decide(second), "You are not one of")
	w.ok(manager, "manager", "decideApprovalRequest", decide(second))
	if got := w.text(`SELECT count(*)::text FROM audit_logs WHERE tenant_id = $1 AND entity_type = 'ApprovalStandIn'`, w.tenantID); got != "2" {
		t.Fatalf("%s audit entries", got)
	}
}

// What a stand-in never does: decide a request of their own, or the absent
// approver's, give a second approval of one request, act outside the days or the
// kinds of request named, or for somebody who lost the role.
func TestStandInKeepsToTheApproversRights(t *testing.T) {
	w := newApprovalsWorld(t)
	manager, supervisor, other := w.member("manager"), w.member("supervisor"), w.member("manager")
	w.chain(`[{"name":"One","approver":{"type":"role","role":"manager"},"required_approvals":2},{"name":"Two","approver":{"type":"user","user_id":"` + manager + `"},"required_approvals":1}]`)
	w.ok(manager, "manager", "saveApprovalStandIn", map[string]any{"stand_in_id": supervisor, "starts_on": w.day(0), "ends_on": w.day(1), "record_types": []string{"customer_credit_limit"}})
	decide := func(id string) map[string]any { return map[string]any{"approval_id": id, "decision": approve} }

	_, own := w.creditRequest(supervisor)
	w.refused(supervisor, "supervisor", "decideApprovalRequest", decide(own), "you entered or submitted")
	_, theirs := w.creditRequest(manager)
	w.refused(supervisor, "supervisor", "decideApprovalRequest", decide(theirs), "You are not one of")

	_, request := w.creditRequest(w.member("company_admin"))
	w.ok(supervisor, "supervisor", "decideApprovalRequest", decide(request))
	w.refused(supervisor, "supervisor", "decideApprovalRequest", decide(request), "")
	w.refused(manager, "manager", "decideApprovalRequest", decide(request), "Your stand-in already approved")
	w.ok(other, "manager", "decideApprovalRequest", decide(request))
	// The second stage waits for the manager alone, whose approval of the first
	// was given by the supervisor: the manager may give it, their stand-in, who
	// decided once, may not.
	w.refused(supervisor, "supervisor", "decideApprovalRequest", decide(request), "")
	w.ok(manager, "manager", "decideApprovalRequest", decide(request))

	_, waiting := w.creditRequest(w.member("company_admin"))
	w.exec(`UPDATE approval_stand_ins SET record_types = '{purchase_order}' WHERE tenant_id = $1`, w.tenantID)
	w.refused(supervisor, "supervisor", "decideApprovalRequest", decide(waiting), "You are not one of")
	w.exec(`UPDATE approval_stand_ins SET record_types = '{}', starts_on = $2::date, ends_on = $2::date WHERE tenant_id = $1`, w.tenantID, w.day(-3))
	w.refused(supervisor, "supervisor", "decideApprovalRequest", decide(waiting), "You are not one of")
	w.exec(`UPDATE approval_stand_ins SET starts_on = $2::date, ends_on = $3::date WHERE tenant_id = $1`, w.tenantID, w.day(-3), w.day(3))
	w.exec(`UPDATE user_roles SET is_active = false WHERE member_id = $1`, manager)
	w.refused(supervisor, "supervisor", "decideApprovalRequest", decide(waiting), "You are not one of")
}

// An approver whose own access stopped has nothing to hand over: however it was
// stopped, their stand-in decides nothing, and nobody counts on them to decide.
func TestStandInOfSomebodyWithoutAccessDecidesNothing(t *testing.T) {
	w := newApprovalsWorld(t)
	manager, supervisor := w.member("manager"), w.member("supervisor")
	w.chain(`[{"name":"One","approver":{"type":"role","role":"manager"},"required_approvals":1}]`)
	w.ok(manager, "manager", "saveApprovalStandIn", map[string]any{"stand_in_id": supervisor, "starts_on": w.day(0), "ends_on": w.day(1)})
	for _, stop := range []struct{ what, by, back string }{
		{"account switched off", `UPDATE workspace_members SET is_active = false WHERE id = $1`, `UPDATE workspace_members SET is_active = true WHERE id = $1`},
		{"account suspended", `UPDATE workspace_members SET status = 'suspended' WHERE id = $1`, `UPDATE workspace_members SET status = 'active' WHERE id = $1`},
		{"role suspended", `UPDATE user_roles SET status = 'suspended', is_active = false WHERE member_id = $1`, `UPDATE user_roles SET status = 'active', is_active = true WHERE member_id = $1`},
		{"role not begun", `UPDATE user_roles SET valid_from = now() + interval '1 day' WHERE member_id = $1`, `UPDATE user_roles SET valid_from = NULL WHERE member_id = $1`},
		{"role over", `UPDATE user_roles SET expires_at = now() - interval '1 day' WHERE member_id = $1`, `UPDATE user_roles SET expires_at = NULL WHERE member_id = $1`},
	} {
		_, request := w.creditRequest(w.member("company_admin"))
		w.exec(stop.by, manager)
		code, _, raw := w.as(supervisor, "supervisor", "decideApprovalRequest", map[string]any{"approval_id": request, "decision": approve})
		if code == http.StatusOK {
			t.Errorf("%s: their stand-in still decides: %s", stop.what, raw)
		}
		w.exec(stop.back, manager)
		if code != http.StatusOK {
			w.ok(supervisor, "supervisor", "decideApprovalRequest", map[string]any{"approval_id": request, "decision": approve})
		}
	}
}

// A question no chain routed waits for a role: a stand-in of somebody who holds
// it answers, and never their own.
func TestStandInAnswersARoleRequest(t *testing.T) {
	w := newApprovalsWorld(t)
	owner, supervisor := w.member("tenant_admin"), w.member("supervisor")
	requester := w.member("manager")
	open := func(by string) string {
		id := uuid.NewString()
		w.exec(`INSERT INTO approval_workflows (id, tenant_id, company_id, entity_type, entity_id, status, required_approvers, raw_payload)
			VALUES ($1, $2, $3, 'invoice', $4, 'pending', '["tenant_admin"]', jsonb_build_object('requester_ids', jsonb_build_array($5::text)))`,
			id, w.tenantID, w.companyID, uuid.NewString(), by)
		return id
	}
	mine, asked := open(supervisor), open(requester)
	w.refused(supervisor, "supervisor", "decideApprovalRequest", map[string]any{"approval_id": asked, "decision": approve}, "You are not one of")
	w.ok(owner, "tenant_admin", "saveApprovalStandIn", map[string]any{"stand_in_id": supervisor, "starts_on": w.day(0), "ends_on": w.day(0)})
	w.refused(supervisor, "supervisor", "decideApprovalRequest", map[string]any{"approval_id": mine, "decision": approve}, "someone else must decide")
	w.ok(supervisor, "supervisor", "decideApprovalRequest", map[string]any{"approval_id": asked, "decision": approve})
	if got := w.lastDecision(asked); got[approvalchain.HistoryOnBehalfKey] != owner || got["approver_role"] != "tenant_admin" {
		t.Fatalf("decision = %v", got)
	}
}

// An administrator may name a stand-in for somebody below them, never for a
// peer or themselves as one; two named at once leave one; another company's and
// another workspace's are out of reach.
func TestNamingAStandInForSomebodyElse(t *testing.T) {
	w := newApprovalsWorld(t)
	admin, peer := w.member("company_admin"), w.member("company_admin")
	owner := w.member("tenant_admin")
	manager, supervisor, second := w.member("manager"), w.member("supervisor"), w.member("supervisor")
	name := func(approver, standIn string) map[string]any {
		return map[string]any{"approver_id": approver, "stand_in_id": standIn, "starts_on": w.day(0), "ends_on": w.day(5)}
	}
	w.refused(admin, "company_admin", "saveApprovalStandIn", name(owner, supervisor), "below yours")
	w.refused(admin, "company_admin", "saveApprovalStandIn", name(peer, supervisor), "below yours")
	w.refused(admin, "company_admin", "saveApprovalStandIn", name(manager, admin), "cannot make yourself")
	w.refused(supervisor, "supervisor", "saveApprovalStandIn", name(manager, second), "below yours")
	w.refused(admin, "company_admin", "saveApprovalStandIn", map[string]any{"approver_id": manager, "stand_in_id": supervisor, "starts_on": w.day(-1), "ends_on": w.day(5)}, "in the past")
	w.refused(admin, "company_admin", "saveApprovalStandIn", map[string]any{"approver_id": manager, "stand_in_id": supervisor, "starts_on": w.day(0), "ends_on": w.day(400)}, "up to a year")
	w.refused(admin, "company_admin", "saveApprovalStandIn", map[string]any{"approver_id": manager, "stand_in_id": supervisor, "starts_on": w.day(0), "ends_on": w.day(4), "record_types": []string{"pay"}}, "from the list")

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, standIn := range []string{supervisor, second} {
		wg.Go(func() { codes[i], _, _ = w.as(admin, "company_admin", "saveApprovalStandIn", name(manager, standIn)) })
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
		t.Fatalf("codes = %v", codes)
	}
	listed := w.ok(manager, "manager", "listApprovalStandIns", map[string]any{})
	items := listed["items"].([]any)
	item := items[0].(map[string]any)
	if len(items) != 1 || item["can_change"] != true || item["can_edit"] != true || item["can_end"] != true || len(listed["people"].([]any)) != 6 {
		t.Fatalf("listed = %v", listed)
	}
	id := items[0].(map[string]any)["id"]

	other := newApprovalsWorld(t)
	stranger := other.member("company_admin")
	if got := other.ok(stranger, "company_admin", "listApprovalStandIns", map[string]any{})["items"].([]any); len(got) != 0 {
		t.Fatalf("another workspace sees %v", got)
	}
	other.refused(stranger, "company_admin", "endApprovalStandIn", map[string]any{"id": id}, "")
	other.refused(stranger, "company_admin", "saveApprovalStandIn", name(manager, supervisor), "")
}
