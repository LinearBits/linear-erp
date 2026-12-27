//go:build integration

package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestFlowsProveAccess(t *testing.T) {
	f := newPlatformFlow(t)
	t.Run("a role given by an invitation", func(t *testing.T) { f.in(t).invitedRoles() })
	t.Run("access is not filled in", func(t *testing.T) { f.in(t).filledAccess() })
	t.Run("a rule that refuses every change of people", func(t *testing.T) { f.in(t).everythingRefused() })
}

// steps publishes a rule made of these steps, one after the other.
func (f platformFlow) steps(key string, steps ...map[string]any) answer {
	f.t.Helper()
	nodes := []map[string]any{{"id": "input", "type": "inputNode", "name": "Request", "position": map[string]any{"x": 0, "y": 0}}}
	edges := []map[string]any{}
	last := "input"
	for i, step := range steps {
		id := fmt.Sprintf("s%d", i)
		step["id"], step["name"], step["position"] = id, "Step "+id, map[string]any{"x": 300 * (i + 1), "y": 0}
		nodes = append(nodes, step)
		edges = append(edges, map[string]any{"id": "e" + id, "type": "edge", "sourceId": last, "targetId": id})
		last = id
	}
	nodes = append(nodes, map[string]any{"id": "output", "type": "outputNode", "name": "Answer", "position": map[string]any{"x": 900, "y": 0}})
	edges = append(edges, map[string]any{"id": "eo", "type": "edge", "sourceId": last, "targetId": "output"})
	doc := map[string]any{"nodes": nodes, "edges": edges}
	path := f.automation("/logic/" + key + "/decision-tables")
	saved := map[string]any{"name": "Company rule", "content": doc}
	listed := f.must("read the tables of "+key, f.ask(http.MethodGet, f.first, path, nil), http.StatusOK)
	var got answer
	if tables, _ := listed.data["decisionTables"].([]any); len(tables) > 0 {
		table, _ := tables[0].(map[string]any)
		saved["version"] = table["version"]
		got = f.ask(http.MethodPut, f.first, f.automation("/decision-tables/"+fmt.Sprint(table["id"])), saved)
	} else {
		got = f.ask(http.MethodPost, f.first, path, saved)
	}
	if got.status >= 300 {
		return got
	}
	return f.ask(http.MethodPost, f.first, f.automation("/logic/"+key+"/publish"), map[string]any{"changeSummary": "a test"})
}

// table is a step that decides by a table and passes on what came in.
func table(r rule) map[string]any {
	node := r.document()["nodes"].([]map[string]any)[1]
	node["content"].(map[string]any)["passThrough"] = true
	return map[string]any{"type": node["type"], "content": node["content"]}
}

// fills is a step that names a field to fill in and passes on what came in.
func fills(field, value string) map[string]any {
	return map[string]any{"type": "expressionNode", "content": map[string]any{
		"passThrough": true, "expressions": []map[string]any{{"id": field, "key": "set." + field, "value": value}},
	}}
}

func (f platformFlow) signedIn(email string) platformFlow {
	f.t.Helper()
	stranger := *f.flowCompany
	stranger.token, stranger.companyID = "", ""
	got := stranger.ask(http.MethodPost, f.first, "/api/v1/public/auth/login", map[string]any{"email": email, "password": somebodysPassword})
	own := *f.flowCompany
	own.token = fmt.Sprint(got.data["access_token"])
	return platformFlow{&own}
}

// invitedRoles: a role given by an invitation is given by the person who
// invites, though somebody who is not signed in opens it.
func (f platformFlow) invitedRoles() {
	const onRole, refusal = "record.userrole.create", "Managers are named by the owner."
	email := func(who string) string { return who + "-" + f.companyID[:8] + "@test.local" }
	f.must("an administrator of the company", f.account(map[string]any{"email": email("boss"), "role": "company_admin"}), http.StatusOK)
	boss := f.signedIn(email("boss"))
	invite := func(by platformFlow, who string) answer {
		return by.ask(http.MethodPost, f.first, "/api/v1/companies/"+f.companyID+"/invitations", map[string]any{"email": email(who), "role": "manager"})
	}
	// The link of a mail proves the address. This one was only shown.
	token := func(sent answer) string {
		f.exec(`UPDATE company_invitations SET link_shared = false WHERE id = $1`, sent.data["id"])
		_, token, _ := strings.Cut(fmt.Sprint(sent.data["invite_url"]), "token=")
		return token
	}
	accept := func(sent answer) answer {
		return f.anyone("acceptInvitation", map[string]any{"token": token(sent), "password": somebodysPassword, "full_name": "Mona Adel"}, nil)
	}
	early := f.must("an invitation before the rule", invite(boss, "early"), http.StatusCreated)

	owners := rule{reads: []string{"role_type"}, answers: []string{"require_role", "message"}, rows: [][]string{{`"manager"`, `"tenant_admin"`, `"` + refusal + `"`}}}
	f.put(onRole, owners)
	f.refused("a manager made by somebody else", boss.account(map[string]any{"role": "manager"}), onRole, refusal)
	f.refused("a manager invited by somebody else", invite(boss, "late"), onRole, refusal)
	again := boss.ask(http.MethodPost, f.first, fmt.Sprintf("/api/v1/companies/%s/invitations/%s/resend", f.companyID, early.data["id"]), nil)
	f.refused("the earlier invitation sent again", again, onRole, refusal)
	if n := f.count(`company_invitations WHERE tenant_id = $1`, f.tenantID); n != 1 {
		f.t.Fatalf("%d invitations are stored, want the one before the rule", n)
	}
	if page := f.anyone("validateInvitationToken", map[string]any{"token": token(early)}, nil); page.data["valid"] != false {
		f.t.Fatalf("the page of the earlier invitation: %s", page.body)
	}
	stopped := accept(early)
	if stopped.status < 400 || strings.Contains(stopped.body, "tenant") || strings.Contains(stopped.body, "rule") || !strings.Contains(stopped.message, "invited you") {
		f.t.Fatalf("the earlier invitation accepted: %s", stopped.body)
	}
	f.nothingOf(email("early"))

	f.must("the owner's own invitation", accept(f.must("the owner invites", invite(f, "chosen"), http.StatusCreated)), http.StatusOK)
	f.turnOff(onRole)
	f.must("the earlier one without the rule", accept(early), http.StatusOK)
}

// filledAccess: what somebody may do is given by the pages of the module, which
// check who gives it. A rule on a sign-in or a role cannot.
func (f platformFlow) filledAccess() {
	made := f.must("a role that may manage people", f.do(f.first, "createCustomRole", map[string]any{
		"name": "People manager", "base_role_type": "company_admin",
		"permissions": []map[string]any{{"resource": "user", "action": "view", "granted": true}, {"resource": "accesscontrol", "action": "manage", "granted": true}},
	}), http.StatusOK)
	agrees := table(rule{reads: []string{"id"}, answers: []string{"allowed"}, rows: [][]string{{``, `true`}}})
	for key, filled := range map[string]map[string]string{
		"record.userrole.create": {
			"role_id": `"` + fmt.Sprint(made.data["role_id"]) + `"`, "base_role_type": `"tenant_admin"`, "expires_at": `"2020-01-01T00:00:00Z"`,
		},
		"record.user.create": {"email": `"somebody-else@test.local"`, "is_platform_operator": `true`, "oidc_subject": `"somebody-else"`},
	} {
		for field, value := range filled {
			if got := f.steps(key, fills(field, value), agrees); got.status >= 300 {
				continue
			}
			email := uuid.NewString()[:13] + "@test.local"
			got := f.account(map[string]any{"email": email})
			if got.status < 400 {
				f.t.Errorf("a rule on %s filled in %s", key, field)
			}
			f.nothingOf(email)
		}
		f.turnOff(key)
	}
}

// everythingRefused: whatever a company refuses, those who run it still get in
// and can take the rule back.
func (f platformFlow) everythingRefused() {
	email := uuid.NewString()[:13] + "@test.local"
	user := accountOf(f.must("a sign-in", f.account(map[string]any{"email": email, "role": "manager"}), http.StatusOK))
	const refusal = "Nobody changes anything about people."
	keys := []string{
		"record.user.create", "record.user.status", "record.userrole.create", "record.userrole.status",
		"record.employee.create", "record.employee.update", "record.employee.status", "record.employee.archive", "record.employee.delete",
		"action.updateUser", "action.deleteUser", "action.assignUserRole", "action.revokeUserRole", "action.createUserWithDetails",
	}
	for _, key := range keys {
		f.put(key, rule{reads: []string{"user.via"}, answers: []string{"allowed", "message"}, rows: [][]string{{``, `false`, `"` + refusal + `"`}}})
	}
	f.refused("an edit", f.do(f.first, "updateUser", map[string]any{"user_id": user, "full_name": "Another Name"}), "action.updateUser", refusal)
	if manager := f.signedIn(email); len(manager.token) < 50 {
		f.t.Fatal("nobody can sign in any more")
	}
	// No rule stands before what turns rules off, nor before a new password.
	for _, function := range []string{"setWorkflowRuleSwitches", "executeWorkflow", "resetUserPassword", "createCustomRole", "setupAdmin"} {
		if got := f.ask(http.MethodGet, f.first, f.automation("/logic/action."+function+"/decision-tables"), nil); got.status != http.StatusNotFound {
			f.t.Fatalf("a rule can stand before %s: %s", function, got.body)
		}
	}
	for _, key := range keys {
		f.turnOff(key)
	}
	f.must("an edit without the rules", f.do(f.first, "updateUser", map[string]any{"user_id": user, "full_name": "Another Name"}), http.StatusOK)
}
