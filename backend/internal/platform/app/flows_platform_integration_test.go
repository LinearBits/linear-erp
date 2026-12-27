//go:build integration

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	invitationsrepo "github.com/LinearBits/linear-erp/internal/modules/invitations/repository"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// What happens to the people of a company and their access, to its files,
// imports, reports and approval requests is told to its workflows, and its own
// rules decide about it on every route. Without one everything is as it was.
func TestFlowsPlatform(t *testing.T) {
	f := newPlatformFlow(t)
	due := f.reportDue()
	f.runJobs("export", "reports")
	t.Run("a new sign-in is a hire", func(t *testing.T) { f.in(t).signIn() })
	t.Run("till staff are hires", func(t *testing.T) { f.in(t).tillStaff() })
	t.Run("ending a sign-in ends the employment", func(t *testing.T) { f.in(t).ending() })
	t.Run("an invitation sent, taken back and accepted", func(t *testing.T) { f.in(t).invitation() })
	t.Run("a role given, changed and taken back", func(t *testing.T) { f.in(t).roles() })
	t.Run("a request of the approval rule", func(t *testing.T) { f.in(t).approvals() })
	t.Run("an import", func(t *testing.T) { f.in(t).imports() })
	t.Run("a customer who signs up in the store", func(t *testing.T) { f.in(t).signUp() })
	t.Run("a file, a key and a webhook", func(t *testing.T) { f.in(t).filesAndKeys() })
	t.Run("a part of the documents and a tax return", func(t *testing.T) { f.in(t).documents() })
	t.Run("a report that is sent on a schedule", func(t *testing.T) { f.in(t).schedules() })
	t.Run("a report nobody was sent", func(t *testing.T) { f.in(t).unsent(due) })
	t.Run("somebody asks for their data", func(t *testing.T) { f.in(t).privacy() })
	t.Run("the fields a workflow is offered are the ones it gets", func(t *testing.T) { f.in(t).offered() })
}

// offered compares the record types that only workflows know of with the events
// this test caused.
func (f platformFlow) offered() {
	always := []string{"id", "tenant_id", "company_id", "entity_type", "entity_name", "_actor_id",
		events.PayloadRecordChange, events.PayloadOldStatus, events.PayloadNewStatus}
	for _, kept := range recordfields.Announced() {
		carried := strings.Fields(f.text(`SELECT string_agg(DISTINCT field, ' ') FROM event_outbox, jsonb_object_keys(payload_json) AS field
			WHERE tenant_id = $1 AND payload_json->>'entity_type' = $2`, f.tenantID, kept.Type))
		carried = slices.DeleteFunc(carried, func(name string) bool { return slices.Contains(always, name) })
		var offered []string
		fields, _ := f.must("the fields of "+kept.Type, f.ask(http.MethodGet, f.first, f.automation("/record-fields/"+kept.Type), nil), http.StatusOK).data["fields"].([]any)
		for _, field := range fields {
			offered = append(offered, fmt.Sprint(field.(map[string]any)["name"]))
		}
		slices.Sort(carried)
		slices.Sort(offered)
		if !slices.Equal(carried, offered) {
			f.t.Errorf("%s: a workflow is offered %q and gets %q", kept.Type, offered, carried)
		}
	}
}

// platformFlow is a shop that numbers its employees.
type platformFlow struct{ *flowCompany }

func newPlatformFlow(t *testing.T) platformFlow {
	c := newFlowCompany(t, 1)
	c.must("the settings of HR", c.do(c.first, "updateHRSettings", map[string]any{
		"employee_number_auto": true, "employee_number_prefix": "E", "employee_number_digits": 3,
	}), http.StatusOK)
	return platformFlow{c}
}

func (f platformFlow) in(t *testing.T) platformFlow { return platformFlow{f.flowCompany.in(t)} }

// runJobs does what these modules do on a timer, which the servers of the
// tests leave out.
func (f platformFlow) runJobs(modules ...string) {
	f.t.Helper()
	for name, value := range map[string]string{
		"APP_ENV": "development", "DATABASE_URL": testutil.RequireIntegrationDB(f.t),
		"JWT_SECRET": strings.Repeat("jobs", 12), "APP_ENCRYPTION_KEY": strings.Repeat("0123456789abcdef", 4),
	} {
		f.t.Setenv(name, value)
	}
	server, err := newTestServer(f.pool, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	ctx := f.t.Context()
	var running sync.WaitGroup
	f.t.Cleanup(func() {
		running.Wait()
		server.cleanup(context.WithoutCancel(ctx))
	})
	for _, module := range server.core.moduleRegistry.Modules() {
		if jobs, ok := module.(pluginkit.JobRegistrar); ok && slices.Contains(modules, module.Name()) {
			jobs.RegisterJobs(pluginkit.BackgroundJobDeps{Pool: f.pool}, func(job pluginkit.BackgroundJobSpec) {
				running.Go(func() { job.Run(ctx) })
			})
		}
	}
}

// send makes a request of another kind than ask does.
func (f platformFlow) send(req *http.Request) answer {
	f.t.Helper()
	req.Header.Set("Origin", "http://"+req.Host)
	status, body := send(f.t, req)
	out := answer{status: status, body: body}
	var envelope struct {
		Data  map[string]any `json:"data"`
		Error struct {
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(body), &envelope) == nil {
		out.data, out.message, out.details = envelope.Data, envelope.Error.Message, envelope.Error.Details
	}
	if out.data == nil {
		_ = json.Unmarshal([]byte(body), &out.data)
	}
	return out
}

// anyone calls a function as somebody who is not signed in.
func (f platformFlow) anyone(function string, body map[string]any, headers map[string]string) answer {
	f.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		f.t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(f.t.Context(), http.MethodPost, f.first+"/api/v1/functions/"+function, bytes.NewReader(raw))
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	return f.send(req)
}

// text is the one value a query answers.
func (f platformFlow) text(sql string, args ...any) string {
	f.t.Helper()
	var out *string
	if err := f.pool.QueryRow(f.t.Context(), sql, args...).Scan(&out); err != nil {
		f.t.Fatalf("%v\n%s", err, sql)
	}
	if out == nil {
		return ""
	}
	return *out
}

// news are the changes of a record that its company's workflows were told.
func (f platformFlow) news(id any) (told []string, payloads []map[string]any) {
	f.t.Helper()
	rows, err := f.pool.Query(f.t.Context(), `SELECT event_type, payload_json FROM event_outbox
		WHERE tenant_id = $1 AND entity_id = $2 AND payload_json ? $3 ORDER BY created_at, event_type`, f.tenantID, fmt.Sprint(id), events.PayloadRecordChange)
	if err != nil {
		f.t.Fatal(err)
	}
	var name string
	var payload map[string]any
	_, err = pgx.ForEachRow(rows, []any{&name, &payload}, func() error {
		change, status := events.RecordChangeOf(events.Event{Payload: payload})
		if kind, generic := strings.CutPrefix(name, "entity."); generic {
			name = fmt.Sprintf("%v %s", payload["entity_type"], kind)
		}
		if change == events.RecordUpdated && status != "" {
			name += " to " + status
		}
		told, payloads = append(told, name), append(payloads, payload)
		payload = nil
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return told, payloads
}

// heard fails unless they were told exactly this, in any order within a save.
func (f platformFlow) heard(what string, id any, want ...string) map[string]any {
	f.t.Helper()
	told, payloads := f.news(id)
	if !slices.Equal(slices.Sorted(slices.Values(told)), slices.Sorted(slices.Values(want))) {
		f.t.Fatalf("%s: the workflows were told %q, want %q", what, told, want)
	}
	if len(payloads) == 0 {
		return nil
	}
	return payloads[len(payloads)-1]
}

// keepsSecrets fails when what they were told of a record could open something.
func (f platformFlow) keepsSecrets(what string, id any, secrets ...string) {
	f.t.Helper()
	_, payloads := f.news(id)
	for _, payload := range payloads {
		raw, _ := json.Marshal(payload)
		for _, secret := range secrets {
			if secret != "" && strings.Contains(string(raw), secret) {
				f.t.Fatalf("%s: the workflows were told a secret", what)
			}
		}
		for name := range payload {
			for _, word := range []string{"password", "token", "hash", "secret", "fingerprint", "key_prefix"} {
				if entitypolicy.IsSecretField(name) || strings.Contains(name, word) {
					f.t.Fatalf("%s: the workflows were told its %s", what, name)
				}
			}
		}
	}
}

// refuseWhen is a rule that refuses, in these words, what its row describes.
func (f platformFlow) refuseWhen(key, message string, when map[string]string) {
	f.t.Helper()
	reads := slices.Sorted(maps.Keys(when))
	row := make([]string, 0, len(reads)+2)
	for _, field := range reads {
		row = append(row, when[field])
	}
	f.put(key, rule{reads: reads, answers: []string{"allowed", "message"}, rows: [][]string{append(row, `false`, fmt.Sprintf("%q", message))}})
}

// noting is a workflow that writes a note on the record it starts on.
func (f platformFlow) noting(event, entity, note string) {
	f.t.Helper()
	input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
	path := f.automation("/workflows")
	made := f.must("save a workflow", f.ask(http.MethodPost, f.first, path, map[string]any{
		"name": "Note " + event, "trigger": "erp_event", "enabled": true,
		"nodes": []map[string]any{
			{"id": "trigger", "name": "It happens", "type": "receive-erp-event", "x": 80, "y": 160, "inputs": []map[string]any{input("eventName", event)}},
			{"id": "note", "name": "Leave a note", "type": "erp-update-entity", "x": 420, "y": 160, "inputs": []map[string]any{
				input("entityType", entity), input("entityId", "{{entity.id}}"), input("data", map[string]any{"notes": note}),
			}},
		},
		"edges": []map[string]any{{"id": "e1", "source": "trigger", "target": "note"}},
	}), http.StatusCreated)
	f.must("publish it", f.ask(http.MethodPost, f.first, path+"/"+fmt.Sprint(made.data["id"])+"/publish", map[string]any{"changeSummary": "a test"}), http.StatusOK)
}

const (
	somebodysPassword = "Blue-Kettle-4821"
	tillPIN           = "482913"
)

// account adds a sign-in the way Settings, Users does.
func (f platformFlow) account(fields map[string]any) answer {
	f.t.Helper()
	body := map[string]any{
		"company_id": f.companyID, "email": uuid.NewString()[:13] + "@test.local", "full_name": "Basil Nour",
		"password": somebodysPassword, "role": "cashier",
	}
	maps.Copy(body, fields)
	return f.do(f.first, "createUserWithDetails", body)
}

func accountOf(got answer) any {
	user, _ := got.data["user"].(map[string]any)
	return user["id"]
}

// employee is the record of the person behind a sign-in.
func (f platformFlow) employee(user any) map[string]any {
	f.t.Helper()
	return f.read("Employee", f.text(`SELECT id FROM employees WHERE user_id = $1`, user))
}

func (f platformFlow) roleOf(user any) string {
	f.t.Helper()
	return f.text(`SELECT id FROM user_roles WHERE member_id = $1`, user)
}

// nothingOf fails when a refused save left something of a person behind.
func (f platformFlow) nothingOf(email string) {
	f.t.Helper()
	for _, table := range []string{"workspace_members", "employees", "customers"} {
		if n := f.count(table+" WHERE tenant_id = $1 AND email = $2", f.tenantID, email); n != 0 {
			f.t.Fatalf("a refused save left %d %s", n, table)
		}
	}
}

func (f platformFlow) signIn() {
	f.noting("employee.hired", "Employee", "Order a badge")
	byHR := f.must("an employee HR adds", f.create(f.first, "Employee", map[string]any{
		"full_name": "Hala Nour", "first_name": "Hala", "last_name": "Nour", "salary": 1000, "salary_type": "monthly",
	}), http.StatusCreated).data
	hired := func(user any) map[string]any {
		f.t.Helper()
		person := f.employee(user)
		if person["hire_date"] == nil || person["hire_date"] != byHR["hire_date"] {
			f.t.Fatalf("hired on %v, and by HR on %v", person["hire_date"], byHR["hire_date"])
		}
		if number := fmt.Sprint(person["employee_number"]); !strings.HasPrefix(number, "E0") || number == byHR["employee_number"] {
			f.t.Fatalf("employee number %s after %v", number, byHR["employee_number"])
		}
		f.keepsSecrets("the employee", person["id"], somebodysPassword)
		return person
	}
	user := accountOf(f.must("a sign-in", f.account(nil), http.StatusOK))
	person := hired(user)
	f.heard("the employee", person["id"], "employee.hired")
	account := f.heard("the account", user, "user.created")
	if account["email"] == "" || account["status"] != "active" || account["role"] != "cashier" || account["employee_id"] != person["id"] {
		f.t.Fatalf("the account as workflows read it: %v", account)
	}
	f.keepsSecrets("the account", user, somebodysPassword)
	f.heard("the role", f.roleOf(user), "UserRole created")
	f.soon("the workflow on a hire runs", func() bool { return f.read("Employee", person["id"])["notes"] == "Order a badge" })

	const onEmployee, onAccount = "record.employee.create", "record.user.create"
	f.refuseWhen(onEmployee, "The owner hires night staff.", map[string]string{"job_title": `"Night watch"`})
	night := map[string]any{"email": uuid.NewString()[:13] + "@test.local", "position": "Night watch"}
	f.refused("a hire the rule refuses", f.account(night), onEmployee, "The owner hires night staff.")
	f.nothingOf(night["email"].(string))
	hired(accountOf(f.must("somebody else", f.account(map[string]any{"position": "Baker"}), http.StatusOK)))
	f.turnOff(onEmployee)
	hired(accountOf(f.must("the same person without the rule", f.account(night), http.StatusOK)))

	f.refuseWhen(onAccount, "Use an address of the shop.", map[string]string{"email": `endsWith($, "@elsewhere.test")`})
	elsewhere := map[string]any{"email": uuid.NewString()[:13] + "@elsewhere.test"}
	f.refused("an account the rule refuses", f.account(elsewhere), onAccount, "Use an address of the shop.")
	f.nothingOf(elsewhere["email"].(string))
	f.turnOff(onAccount)
	f.must("the same account without the rule", f.account(elsewhere), http.StatusOK)
}

func (f platformFlow) tillStaff() {
	add := func(role string) answer {
		f.t.Helper()
		return f.do(f.first, "createPosStaff", map[string]any{"full_name": "Till " + uuid.NewString()[:8], "pin": tillPIN, "pos_role": role})
	}
	added := f.must("a cashier for the till", add("cashier"), http.StatusOK).data
	employee, user := added["employee_id"], added["user_id"]
	person := f.read("Employee", employee)
	if person["hire_date"] == nil || !strings.HasPrefix(fmt.Sprint(person["employee_number"]), "E0") {
		f.t.Fatalf("hired on %v with the number %v", person["hire_date"], person["employee_number"])
	}
	f.heard("the employee", employee, "employee.hired")
	f.heard("the till account", user, "User created")
	f.heard("their role", f.roleOf(user), "UserRole created")
	f.keepsSecrets("the employee", employee, tillPIN)
	f.keepsSecrets("the till account", user, tillPIN)

	const onRemoval = "action.removePosStaff"
	f.refuseWhen(onRemoval, "Ask the owner first.", map[string]string{"pos_role": `"cashier"`})
	remove := func() answer { return f.do(f.first, "removePosStaff", map[string]any{"employee_id": employee}) }
	f.refused("a removal the rule refuses", remove(), onRemoval, "Ask the owner first.")
	f.turnOff(onRemoval)
	f.must("the removal without the rule", remove(), http.StatusOK)
	if person := f.read("Employee", employee); person["pos_role"] != nil && person["pos_role"] != "" {
		f.t.Fatalf("still works the till as %v", person["pos_role"])
	}
	f.heard("the till account", user, "User created", "User deleted")

	const onEmployee = "record.employee.create"
	f.refuseWhen(onEmployee, "Supervisors are hired by the owner.", map[string]string{"pos_role": `"supervisor"`})
	before := f.count("employees WHERE tenant_id = $1", f.tenantID)
	f.refused("a supervisor for the till", add("supervisor"), onEmployee, "Supervisors are hired by the owner.")
	if after := f.count("employees WHERE tenant_id = $1", f.tenantID); after != before {
		f.t.Fatalf("a refused hire left %d employees", after-before)
	}
	f.turnOff(onEmployee)
	f.must("the supervisor without the rule", add("supervisor"), http.StatusOK)
}

func (f platformFlow) ending() {
	user := accountOf(f.must("a sign-in", f.account(map[string]any{"badge_id": "B-" + uuid.NewString()[:8]}), http.StatusOK))
	person := f.employee(user)
	end := func() answer {
		return f.do(f.first, "updateUser", map[string]any{"user_id": user, "status": "terminated"})
	}
	const onStatus = "record.employee.status"
	f.refuseWhen(onStatus, "Only the owner lets people go.", map[string]string{"new_status": `"terminated"`})
	f.refused("an end the rule refuses", end(), onStatus, "Only the owner lets people go.")
	if status := f.text(`SELECT status FROM workspace_members WHERE id = $1`, user); status != "active" {
		f.t.Fatalf("the refused save left the account %s", status)
	}
	f.turnOff(onStatus)
	f.must("the end without the rule", end(), http.StatusOK)
	gone := f.read("Employee", person["id"])
	if gone["employment_status"] != "terminated" || gone["termination_date"] == nil || gone["badge_id"] != nil && gone["badge_id"] != "" {
		f.t.Fatalf("the employment: %v, last day %v, badge %v", gone["employment_status"], gone["termination_date"], gone["badge_id"])
	}
	f.heard("the employee", person["id"], "employee.hired", "employee.terminated to terminated")
	f.heard("the account", user, "user.created", "user.status_changed to terminated")

	// The other way round, HR ends an employment and the sign-in closes with it.
	user = accountOf(f.must("another sign-in", f.account(nil), http.StatusOK))
	person = f.employee(user)
	leaves := func() {
		f.t.Helper()
		f.must("HR ends it", f.edit(f.first, "Employee", person["id"], map[string]any{"employment_status": "terminated"}), http.StatusOK)
	}
	leaves()
	f.heard("the account", user, "user.created", "user.status_changed to inactive")

	// Somebody who works in another company too keeps the sign-in, and loses
	// only the role here.
	second := uuid.NewString()
	f.exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Second shop', 'USD')`, second, f.tenantID)
	user = accountOf(f.must("a sign-in for two shops", f.account(nil), http.StatusOK))
	person = f.employee(user)
	here := f.roleOf(user)
	f.must("a role in the second shop", f.do(f.first, "assignUserRole", map[string]any{"user_id": user, "role_type": "cashier", "company_id": second}), http.StatusOK)
	f.heard("the hire there", f.text(`SELECT id FROM employees WHERE user_id = $1 AND company_id = $2`, user, second), "employee.hired")
	f.heard("the role there", f.text(`SELECT id FROM user_roles WHERE member_id = $1 AND company_id = $2`, user, second), "UserRole created")
	leaves()
	f.heard("the account", user, "user.created")
	f.heard("the role here", here, "UserRole created", "UserRole status_changed to revoked")

	user = accountOf(f.must("one more sign-in", f.account(nil), http.StatusOK))
	remove := func() answer { return f.do(f.first, "deleteUser", map[string]any{"user_id": user}) }
	const onDelete = "action.deleteUser"
	f.refuseWhen(onDelete, "Suspend them first.", map[string]string{"status": `"active"`})
	f.refused("a deletion the rule refuses", remove(), onDelete, "Suspend them first.")
	f.turnOff(onDelete)
	f.must("the deletion without the rule", remove(), http.StatusOK)
	f.heard("the deleted account", user, "user.created", "User deleted")
}

func (f platformFlow) invitation() {
	path := "/api/v1/companies/" + f.companyID + "/invitations"
	sent := f.must("invite somebody", f.ask(http.MethodPost, f.first, path, map[string]any{
		"email": uuid.NewString()[:13] + "@test.local", "role": "cashier",
	}), http.StatusCreated)
	id := fmt.Sprint(sent.data["id"])
	f.heard("the invitation", id, "Invitation created")
	f.must("take it back", f.ask(http.MethodDelete, f.first, path+"/"+id, nil), http.StatusOK, http.StatusNoContent)
	f.heard("the invitation", id, "Invitation created", "Invitation deleted")
	f.keepsSecrets("the invitation", id, fmt.Sprint(sent.data["token"]))

	// One that was emailed: opening the link proved the address.
	email, token, emailed := uuid.NewString()[:13]+"@test.local", uuid.NewString(), uuid.NewString()
	f.exec(`INSERT INTO company_invitations (id, email, company_id, tenant_id, role, invited_by, token_hash, expires_at, link_shared, roles)
		VALUES ($1, $2, $3, $4, 'manager', $5, $6, now() + interval '1 day', false, '[]')`,
		emailed, email, f.companyID, f.tenantID, f.userID, invitationsrepo.TokenHash(token))
	accept := func() answer {
		return f.anyone("acceptInvitation", map[string]any{"token": token, "password": somebodysPassword, "full_name": "Mona Adel"}, nil)
	}
	const onRole = "record.userrole.create"
	f.refuseWhen(onRole, "Managers are named by the owner.", map[string]string{"role_type": `"manager"`})
	f.refused("a role the rule refuses", accept(), onRole, "Managers are named by the owner.")
	f.nothingOf(email)
	if status := f.text(`SELECT status FROM company_invitations WHERE id = $1`, emailed); status != "pending" {
		f.t.Fatalf("the refused invitation is %s", status)
	}
	f.turnOff(onRole)
	f.must("accept without the rule", accept(), http.StatusOK)
	user := f.text(`SELECT id FROM workspace_members WHERE email = $1`, email)
	person := f.employee(user)
	if person["hire_date"] == nil || !strings.HasPrefix(fmt.Sprint(person["employee_number"]), "E0") {
		f.t.Fatalf("hired on %v with the number %v", person["hire_date"], person["employee_number"])
	}
	accepted := f.heard("the accepted invitation", emailed, "Invitation status_changed to accepted")
	if accepted["user_id"] != user || accepted["email"] != email {
		f.t.Fatalf("who joined, as workflows read it: %v", accepted)
	}
	f.keepsSecrets("the accepted invitation", emailed, token, invitationsrepo.TokenHash(token))
	f.heard("the employee", person["id"], "employee.hired")
	f.heard("the account", user, "user.created")
	f.heard("the role", f.roleOf(user), "UserRole created")
}

func (f platformFlow) roles() {
	const onRole, onEnd, onRevoke = "record.userrole.create", "record.userrole.status", "action.revokeUserRole"
	give := func(user any, role string) answer {
		return f.do(f.first, "assignUserRole", map[string]any{"user_id": user, "role_type": role, "company_id": f.companyID})
	}
	user := accountOf(f.must("a sign-in", f.account(nil), http.StatusOK))
	id := f.roleOf(user)

	const refusal = "Managers are named by the owner."
	f.refuseWhen(onRole, refusal, map[string]string{"role_type": `"manager"`})
	f.refused("a role given to somebody", give(user, "manager"), onRole, refusal)
	change := func(role string) answer {
		return f.do(f.first, "updateUserRoleAssignment", map[string]any{"assignment_id": id, "role_type": role})
	}
	f.refused("a role changed into it", change("manager"), onRole, refusal)
	f.refused("a sign-in with it", f.account(map[string]any{"role": "manager"}), onRole, refusal)
	f.must("another role", change("supervisor"), http.StatusOK)
	f.turnOff(onRole)
	f.heard("the role", id, "UserRole created", "UserRole created")
	if role := f.employee(user)["pos_role"]; role != "supervisor" {
		f.t.Fatalf("the till role is %v after the change", role)
	}

	revoke := func() answer { return f.do(f.first, "revokeUserRole", map[string]any{"assignment_id": id}) }
	f.refuseWhen(onRevoke, "Give them another role first.", map[string]string{"role_type": `"supervisor"`})
	f.refused("a role the rule on the action keeps", revoke(), onRevoke, "Give them another role first.")
	f.turnOff(onRevoke)
	f.refuseWhen(onEnd, "Roles end on Fridays.", map[string]string{"new_status": `"revoked"`})
	f.refused("a role the rule on its status keeps", revoke(), onEnd, "Roles end on Fridays.")
	f.turnOff(onEnd)
	f.must("take the role back", revoke(), http.StatusOK)
	f.heard("the role", id, "UserRole created", "UserRole created", "UserRole status_changed to revoked")

	seen := f.must("who has access", f.do(f.first, "getAccessReview", nil), http.StatusOK).data
	signed := f.must("sign it off", f.do(f.first, "signOffAccessReview", map[string]any{"fingerprint": seen["fingerprint"], "note": "Checked with the owner"}), http.StatusOK).data
	told := f.heard("the review", signed["id"], "AccessReview created")
	if told["note"] != "Checked with the owner" || told["signed_off_by"] != signed["signed_off_by"] || told["people_count"] != signed["people_count"] {
		f.t.Fatalf("the review as workflows read it: %v, signed off as %v", told, signed)
	}
}

// The requests of the company's own approval rule are no different from those
// of a chain in the inbox, on the record's page and in what people are told.
func (f platformFlow) approvals() {
	const key = "approval.route"
	manager, supervisor, clerk := platformFlow{f.as("manager")}, platformFlow{f.as("supervisor")}, platformFlow{f.as("accountant")}
	account := f.must("an account", f.create(f.first, "Account", map[string]any{
		"account_name": "Travel", "account_code": "6100", "account_type": "expense",
	}), http.StatusCreated).data["id"]
	budget := func(total int) any {
		f.t.Helper()
		id := f.must("a budget", f.create(f.first, "Budget", map[string]any{"name": "Budget " + uuid.NewString()[:8], "fiscal_year": "2027"}), http.StatusCreated).data["id"]
		f.must("its line", f.create(f.first, "BudgetLine", map[string]any{
			"budget_id": id, "account_id": account, "name": "Travel", "amount": total, "period_start": "2027-01-01", "period_end": "2027-12-31",
		}), http.StatusCreated)
		f.must("approve it", f.do(f.first, "approveBudget", map[string]any{"id": id}), http.StatusOK)
		return id
	}
	if status := f.read("Budget", budget(50000))["status"]; status != "approved" {
		f.t.Fatalf("a budget is %v without a rule", status)
	}
	f.put(key, rule{reads: []string{"entity_type", "amount"}, answers: []string{"auto_approve", "primary_approver_role", "secondary_approver_role"}, rows: [][]string{
		{`"budget"`, `> 20000`, `false`, `"supervisor"`, `"manager"`},
		{`"budget"`, `> 10000`, `false`, `"manager"`, `""`},
		{`"budget"`, ``, `true`, `""`, `""`},
		{``, ``, `false`, `"company_admin"`, `""`},
	}})
	requestOf := func(record any) string {
		f.t.Helper()
		return f.text(`SELECT id::text FROM approval_workflows WHERE entity_id = $1`, fmt.Sprint(record))
	}
	unread := func(who platformFlow, request string) int {
		return f.count(`notifications WHERE auth_user_id = $1 AND metadata->>'approval_id' = $2 AND NOT is_read`, who.userID, request)
	}
	waits := func(who platformFlow, record any) bool {
		who.t.Helper()
		got := who.must("ask what waits", who.do(f.first, "getPendingApprovals", map[string]any{"record_type": "budget", "record_ids": []any{record}}), http.StatusOK)
		items, _ := got.data["items"].([]any)
		if len(items) != 1 {
			who.t.Fatalf("the page of the record knows %d requests: %s", len(items), got.body)
		}
		item, _ := items[0].(map[string]any)
		return item["can_decide"] == true
	}

	record := budget(50000)
	request := requestOf(record)
	row := f.read("ApprovalWorkflow", request)
	if chain, _ := row["chain"].(map[string]any); chain["id"] != approvalchain.RuleRouteID {
		f.t.Fatalf("the request was made by %v", row["chain"])
	}
	for name, who := range map[string]platformFlow{"supervisor": supervisor, "manager": manager} {
		inbox := who.must("the inbox of the "+name, who.ask(http.MethodGet, f.first, "/api/v1/entities/ApprovalWorkflow/?status=pending&limit=50", nil), http.StatusOK)
		if !strings.Contains(inbox.body, request) {
			f.t.Fatalf("the inbox of the %s leaves the request out: %.600s", name, inbox.body)
		}
		f.soon("the "+name+" is told", func() bool { return unread(who, request) == 1 })
	}
	// The page of a budget is closed to supervisors, so they decide in the inbox.
	if !waits(manager, record) {
		f.t.Fatal("the manager may not decide on the page of the budget")
	}
	if waits(clerk, record) || unread(clerk, request) != 0 || unread(f, request) != 0 {
		f.t.Fatal("somebody the rule does not name was asked")
	}
	mine := f.must("the requests I sent", f.do(f.first, "getMyApprovalRequests", map[string]any{"record_type": "budget"}), http.StatusOK)
	if !strings.Contains(mine.body, request) {
		f.t.Fatalf("whoever sent the request does not see it: %s", mine.body)
	}

	decide := func(who platformFlow, request, decision, reason string) answer {
		return who.do(f.first, "decideApprovalRequest", map[string]any{"approval_id": request, "decision": decision, "reason": reason})
	}
	const askReason = "enter the reason for rejecting this request"
	for what, got := range map[string]answer{
		"through the inbox":  decide(manager, request, "rejected", " "),
		"through the record": manager.edit(f.first, "ApprovalWorkflow", request, map[string]any{"status": "rejected"}),
	} {
		if got.status < 400 || got.status > 499 || !strings.Contains(got.message, askReason) {
			f.t.Fatalf("a rejection without a reason %s: %d %q", what, got.status, got.message)
		}
	}
	const onDecision = "action.decideApprovalRequest"
	f.refuseWhen(onDecision, "Budgets are rejected in the meeting.", map[string]string{"entity_type": `"budget"`, "request.decision": `"rejected"`})
	f.refused("a decision the rule refuses", decide(manager, request, "rejected", "Too much"), onDecision, "Budgets are rejected in the meeting.")
	f.turnOff(onDecision)
	f.must("the second role decides", decide(manager, request, "rejected", "Too much travel"), http.StatusOK)
	if status := f.read("Budget", record)["status"]; status == "pending" || status == "approved" {
		f.t.Fatalf("the rejected budget is %v", status)
	}
	f.soon("whoever sent it is told, with the reason", func() bool {
		return f.count(`notifications WHERE auth_user_id = $1 AND metadata->>'approval_id' = $2 AND message LIKE '%Too much travel%'`, f.userID, request) == 1
	})
	f.soon("nobody is asked any more", func() bool { return unread(supervisor, request)+unread(manager, request) == 0 })

	// Between these amounts only the manager is asked, or who stands in.
	request = requestOf(budget(15000))
	f.soon("the manager is told", func() bool { return unread(manager, request) == 1 })
	if got := decide(supervisor, request, "approved", ""); got.status != http.StatusForbidden || unread(supervisor, request) != 0 {
		f.t.Fatalf("a role the rule does not name decides: %d %q", got.status, got.message)
	}
	today := time.Now().UTC()
	standIn := manager.must("somebody stands in", manager.do(f.first, "saveApprovalStandIn", map[string]any{
		"stand_in_id": supervisor.userID, "starts_on": today.Format(time.DateOnly), "ends_on": today.AddDate(0, 0, 2).Format(time.DateOnly),
	}), http.StatusOK).data["id"]
	f.heard("the stand-in", standIn, "ApprovalStandIn created")
	record = budget(15000)
	request = requestOf(record)
	f.soon("both are told", func() bool { return unread(manager, request) == 1 && unread(supervisor, request) == 1 })
	f.must("the stand-in decides", decide(supervisor, request, "approved", ""), http.StatusOK)
	if status := f.read("Budget", record)["status"]; status != "approved" {
		f.t.Fatalf("the budget is %v after its approval", status)
	}
	manager.must("take it back", manager.do(f.first, "endApprovalStandIn", map[string]any{"id": standIn}), http.StatusOK)
	f.heard("the stand-in", standIn, "ApprovalStandIn created", "ApprovalStandIn status_changed to ended")
	if got := decide(supervisor, requestOf(budget(15000)), "approved", ""); got.status != http.StatusForbidden {
		f.t.Fatalf("the stand-in still decides after it ended: %d", got.status)
	}
	f.turnOff(key)
	if status := f.read("Budget", budget(50000))["status"]; status != "approved" {
		f.t.Fatalf("a budget is %v after the rule", status)
	}
}

func (f platformFlow) imports() {
	open := func(names ...string) (id any, checked map[string]any) {
		f.t.Helper()
		id = f.must("open an import", f.do(f.first, "createImport", map[string]any{
			"entity": "Customer", "entity_label": "Customers", "file_name": "customers.csv", "total_rows": len(names), "on_match": "add", "request_key": uuid.NewString(),
		}), http.StatusOK).data["id"]
		rows := make([]map[string]any, len(names))
		for i, name := range names {
			rows[i] = map[string]any{"line": i + 2, "data": map[string]any{"full_name": name}}
		}
		f.must("send its lines", f.do(f.first, "addImportRows", map[string]any{"id": id, "rows": rows}), http.StatusOK)
		return id, f.must("check them", f.do(f.first, "checkImport", map[string]any{"id": id}), http.StatusOK).data
	}
	start := func(id any) answer { return f.do(f.first, "startImport", map[string]any{"id": id}) }
	becomes := func(id any, status string) map[string]any {
		f.t.Helper()
		var got map[string]any
		f.soon("the import is "+status, func() bool {
			got = f.must("read the import", f.do(f.first, "getImport", map[string]any{"id": id}), http.StatusOK).data
			return got["status"] == status
		})
		return got
	}
	customer := func(name string) string {
		f.t.Helper()
		return f.text(`SELECT max(id) FROM customers WHERE tenant_id = $1 AND full_name = $2 AND archived_at IS NULL`, f.tenantID, name)
	}
	suffix := " " + uuid.NewString()[:8]

	id, _ := open("Old Amal"+suffix, "New Amal"+suffix)
	f.must("start it", start(id), http.StatusOK)
	becomes(id, "completed")
	f.heard("the import", id, "ImportHistory status_changed to completed")
	f.heard("a customer it brought in", customer("New Amal"+suffix), "customer.created")

	const onCustomer, onStart = "record.customer.create", "action.startImport"
	f.refuseWhen(onCustomer, "Old customers stay in the old system.", map[string]string{"user.via": `"import"`, "full_name": `startsWith($, "Old")`})
	id, checked := open("Old Basma"+suffix, "New Basma"+suffix)
	if notes := fmt.Sprint(checked["notes"]); !strings.Contains(notes, "Old customers stay in the old system.") {
		f.t.Fatalf("the check of the file says nothing about the rule: %s", notes)
	}
	f.must("a customer typed in", f.create(f.first, "Customer", map[string]any{"full_name": "Old Dina" + suffix}), http.StatusCreated)

	f.refuseWhen(onStart, "Files come in at night.", map[string]string{"entity": `"Customer"`})
	f.refused("a start the rule refuses", start(id), onStart, "Files come in at night.")
	f.turnOff(onStart)
	f.must("start it without that rule", start(id), http.StatusOK)
	becomes(id, "partial")
	if customer("Old Basma"+suffix) != "" || customer("New Basma"+suffix) == "" {
		f.t.Fatal("the import did not follow the rule")
	}
	brought := customer("New Basma" + suffix)
	f.must("take it back", f.do(f.first, "undoImport", map[string]any{"id": id}), http.StatusOK)
	becomes(id, "rolled_back")
	if customer("New Basma"+suffix) != "" {
		f.t.Fatal("the customer is still there")
	}
	f.heard("the import", id, "ImportHistory status_changed to partial", "ImportHistory status_changed to rolled_back")
	if n := f.count("event_outbox WHERE entity_id = $1 AND event_type = 'entity.archived'", brought); n != 1 {
		f.t.Fatalf("the workflows were told %d times that the customer went", n)
	}
	f.turnOff(onCustomer)
	_, checked = open("Old Farida" + suffix)
	if notes := fmt.Sprint(checked["notes"]); strings.Contains(notes, "old system") {
		f.t.Fatalf("the rule still counts: %s", notes)
	}
}

func (f platformFlow) signUp() {
	const key = "record.customer.create"
	host := "shop-" + uuid.NewString()[:8] + ".example.test"
	f.exec(`UPDATE tenants SET host = $1 WHERE id = $2`, host, f.tenantID)
	sign := func(email string) answer {
		return f.anyone("publicRegisterCustomer", map[string]any{
			"full_name": "Salma Fouad", "email": email, "password": somebodysPassword, "company_id": f.companyID,
		}, map[string]string{"X-Tenant-Hint": host})
	}
	f.noting("customer.created", "Customer", "Send a welcome gift")
	email := uuid.NewString()[:13] + "@test.local"
	user := f.must("somebody signs up", sign(email), http.StatusOK).data["user_id"]
	customer := f.text(`SELECT id FROM customers WHERE tenant_id = $1 AND email = $2`, f.tenantID, email)
	f.heard("the customer", customer, "customer.created")
	f.heard("their account", user, "user.created")
	f.keepsSecrets("their account", user, somebodysPassword)
	f.soon("the workflow on a new customer runs", func() bool { return f.read("Customer", customer)["notes"] == "Send a welcome gift" })

	f.refuseWhen(key, "Ask us for an account.", map[string]string{"user.via": `"online"`, "email": `endsWith($, "@rival.test")`})
	rival := uuid.NewString()[:13] + "@rival.test"
	f.refused("a sign-up the rule refuses", sign(rival), key, "Ask us for an account.")
	f.nothingOf(rival)
	desk := f.must("the same customer at the desk", f.create(f.first, "Customer", map[string]any{"full_name": "Rival", "email": rival}), http.StatusCreated).data["id"]
	f.turnOff(key)
	f.must("a sign-up without the rule", sign(uuid.NewString()[:13]+"@rival.test"), http.StatusOK)

	f.soon("the workflow on the other customer runs", func() bool { return f.read("Customer", desk)["notes"] == "Send a welcome gift" })
	told, _ := f.news(desk)
	account := accountOf(f.must("a sign-in", f.account(nil), http.StatusOK))
	for range 2 {
		f.must("give it to the customer", f.do(f.first, "updateUser", map[string]any{"user_id": account, "customer_id": desk}), http.StatusOK)
	}
	if card := f.heard("the customer's card", desk, append(told, "customer.updated")...); card["user_id"] != account {
		f.t.Fatalf("the card as workflows read it: %v", card)
	}
}

func (f platformFlow) filesAndKeys() {
	customer := f.must("a customer", f.create(f.first, "Customer", map[string]any{"full_name": "Nadia " + uuid.NewString()[:8]}), http.StatusCreated).data["id"]
	var form bytes.Buffer
	upload := multipart.NewWriter(&form)
	part, err := upload.CreateFormFile("file", "contract.txt")
	if err != nil {
		f.t.Fatal(err)
	}
	_, _ = part.Write([]byte("The contract of 2027"))
	_ = upload.Close()
	req, err := http.NewRequestWithContext(f.t.Context(), http.MethodPost, fmt.Sprintf("%s/api/v1/attachments/Customer/%v/files", f.first, customer), &form)
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Content-Type", upload.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("X-Company-ID", f.companyID)
	file := f.must("a file", f.send(req), http.StatusOK).data["id"]
	told := f.heard("the file", file, "Attachment created")
	if told["record_type"] != "Customer" || told["record_id"] != customer || told["file_name"] != "contract.txt" {
		f.t.Fatalf("the file as workflows read it: %v", told)
	}
	f.must("remove it", f.do(f.first, "removeAttachment", map[string]any{"id": file, "reason": "The wrong contract"}), http.StatusOK)
	if told = f.heard("the file", file, "Attachment created", "Attachment deleted"); told["removal_reason"] != "The wrong contract" {
		f.t.Fatalf("why it went: %v", told["removal_reason"])
	}

	keys := "/api/v1/companies/" + f.companyID + "/api-keys"
	made := f.must("a key", f.ask(http.MethodPost, f.first, keys, map[string]any{"name": "The web shop", "scopes": []string{"read:sales"}}), http.StatusCreated).data
	id := fmt.Sprint(made["id"])
	rolled := f.must("renew it", f.ask(http.MethodPost, f.first, keys+"/"+id+"/roll", nil), http.StatusOK, http.StatusCreated).data
	f.must("delete it", f.ask(http.MethodDelete, f.first, keys+"/"+id, nil), http.StatusOK, http.StatusNoContent)
	f.heard("the key", id, "ApiKey created", "ApiKey updated", "ApiKey deleted")
	f.keepsSecrets("the key", id, fmt.Sprint(made["key"]), fmt.Sprint(made["key_prefix"]), fmt.Sprint(rolled["key"]))

	hook := f.must("a webhook", f.do(f.first, "registerWebhook", map[string]any{
		"url": "https://example.com/erp", "events": []string{"customer.created"}, "secret": "only-for-this-test",
	}), http.StatusOK).data["id"]
	remove := func() answer { return f.do(f.first, "deleteWebhook", map[string]any{"webhook_id": hook}) }
	const onDelete = "action.deleteWebhook"
	f.refuseWhen(onDelete, "The web shop needs this one.", map[string]string{"url": `endsWith($, "/erp")`})
	f.refused("a deletion the rule refuses", remove(), onDelete, "The web shop needs this one.")
	f.turnOff(onDelete)
	f.must("the deletion without the rule", remove(), http.StatusOK)
}

func (f platformFlow) audited(entity string, id any, actions ...string) {
	f.t.Helper()
	for _, action := range actions {
		if n := f.count("audit_logs WHERE tenant_id = $1 AND entity_type = $2 AND entity_id = $3 AND action = $4", f.tenantID, entity, fmt.Sprint(id), action); n != 1 {
			f.t.Fatalf("the audit log says %d times that a %s got %s", n, entity, action)
		}
	}
}

func (f platformFlow) documents() {
	save := func(name, content string) answer {
		return f.ask(http.MethodPost, f.first, "/api/v1/templates/partials", map[string]any{"name": name, "content": content, "description": "Under every invoice"})
	}
	partial := func(name string) string {
		f.t.Helper()
		return f.text(`SELECT max(id) FROM template_partials WHERE tenant_id = $1 AND name = $2`, f.tenantID, name)
	}
	const onPartial, onReturn = "record.templatepartial.create", "record.taxreport.create"
	f.must("a footer", save("footer", "Thank you"), http.StatusOK)
	f.must("another text", save("footer", "Thank you, see you soon"), http.StatusOK)
	id := partial("footer")
	told := f.heard("the footer", id, "TemplatePartial created", "TemplatePartial updated")
	if told["content"] != "Thank you, see you soon" {
		f.t.Fatalf("the footer as workflows read it: %v", told["content"])
	}
	f.audited("TemplatePartial", id, "create", "update")
	f.refuseWhen(onPartial, "The owner writes the terms.", map[string]string{"name": `"terms"`})
	f.refused("a part the rule refuses", save("terms", "Paid in 5 days"), onPartial, "The owner writes the terms.")
	if partial("terms") != "" {
		f.t.Fatal("the refused part was saved")
	}
	f.turnOff(onPartial)
	f.must("the terms without the rule", save("terms", "Paid in 5 days"), http.StatusOK)

	layout := func(name string) any {
		return f.must("a template", f.create(f.first, "Template", map[string]any{
			"name": name, "category": "invoice", "content": "<p>{{document.number}}</p>", "is_default": true, "is_active": true,
		}), http.StatusCreated).data["id"]
	}
	former, latest := layout("Old"), layout("New")
	if told = f.heard("the template that was the default", former, "Template created", "Template updated"); told["is_default"] != false {
		f.t.Fatalf("the former default as workflows read it: %v", told)
	}
	f.heard("the default template", latest, "Template created")

	generate := func(month string) answer {
		return f.do(f.first, "generateTaxReport", map[string]any{"report_type": "vat_return", "period_start": month + "-01", "period_end": month + "-28"})
	}
	made := f.must("a tax return", generate("2026-01"), http.StatusOK).data["id"]
	if again := f.must("the same again", generate("2026-01"), http.StatusOK).data["id"]; again != made {
		f.t.Fatalf("two returns for one period: %v and %v", made, again)
	}
	f.heard("the tax return", made, "TaxReport created", "TaxReport updated")
	f.refuseWhen(onReturn, "The accountant makes the VAT return.", map[string]string{"report_type": `"vat_return"`})
	f.refused("a return the rule refuses", generate("2026-02"), onReturn, "The accountant makes the VAT return.")
	if n := f.count("tax_reports WHERE tenant_id = $1", f.tenantID); n != 1 {
		f.t.Fatalf("%d returns after a refused one", n)
	}
	f.turnOff(onReturn)
	f.must("the return without the rule", generate("2026-02"), http.StatusOK)
}

func (f platformFlow) schedule(name string) string {
	f.t.Helper()
	id := uuid.NewString()
	f.must("a scheduled report", f.do(f.first, "saveReportSchedule", map[string]any{
		"new": true, "id": id, "name": name, "report": "profit_loss", "period": "yesterday", "frequency": "daily",
		"time": "07:00", "time_zone": "UTC", "active": true, "recipients": []string{"owner@example.test"},
	}), http.StatusOK)
	return id
}

func (f platformFlow) schedules() {
	id := f.schedule("Morning figures")
	turn := func(active bool) {
		f.t.Helper()
		f.must("switch it", f.do(f.first, "setReportScheduleActive", map[string]any{"id": id, "active": active}), http.StatusOK)
	}
	turn(false)
	turn(true)
	f.must("delete it", f.do(f.first, "deleteReportSchedule", map[string]any{"id": id}), http.StatusOK)
	f.heard("the schedule", id, "ReportSchedule created", "ReportSchedule status_changed to inactive", "ReportSchedule status_changed to active", "ReportSchedule deleted")
	f.audited("ReportSchedule", id, "create", "pause", "resume", "delete")
}

// reportDue is a report that has to go out on a server that sends no email.
func (f platformFlow) reportDue() string {
	id := f.schedule("Figures nobody gets")
	f.exec(`UPDATE report_schedules SET next_run_at = now() - interval '1 hour' WHERE id = $1`, id)
	return id
}

func (f platformFlow) unsent(schedule string) {
	var run string
	f.soon("the job comes by", func() bool {
		run = f.text(`SELECT max(id::text) FROM report_schedule_runs WHERE schedule_id = $1`, schedule)
		return run != ""
	})
	told := f.heard("the run", run, "ReportScheduleRun created")
	if told["schedule_name"] != "Figures nobody gets" || !strings.Contains(fmt.Sprint(told["error"]), "Email is not set up") {
		f.t.Fatalf("the failure as workflows read it: %v", told)
	}
}

func (f platformFlow) privacy() {
	customer := f.must("add a customer", f.create(f.first, "Customer", map[string]any{"full_name": "Rana Said"}), http.StatusCreated).data
	ask := func(kind string) any {
		return f.must("ask for "+kind, f.do(f.first, "createPrivacyRequest", map[string]any{
			"person_kind": "customer", "person_id": customer["id"], "kind": kind, "note": "Rana wrote",
		}), http.StatusOK).data["id"]
	}
	decide := func(id any, decision string) {
		f.must(decision, f.do(f.first, "decidePrivacyRequest", map[string]any{"id": id, "decision": decision, "reason": "They changed their mind"}), http.StatusOK)
	}
	refused := ask("erase")
	if again := ask("erase"); again != refused {
		f.t.Fatalf("asking twice made %v and %v", refused, again)
	}
	told := f.heard("the request", refused, "PrivacyRequest created")
	if told["due_on"] == nil || told["person_id"] != customer["id"] || told["kind"] != "erase" {
		f.t.Fatalf("the request, as workflows read it: %v", told)
	}
	decide(refused, "refuse")
	f.heard("the refused request", refused, "PrivacyRequest created", "PrivacyRequest status_changed to refused")

	copied := ask("export")
	f.must("take the copy", f.do(f.first, "getPrivacyCopyLink", map[string]any{"id": copied}), http.StatusOK)
	f.must("take it again", f.do(f.first, "getPrivacyCopyLink", map[string]any{"id": copied}), http.StatusOK)
	f.heard("the copy", copied, "PrivacyRequest created", "PrivacyRequest status_changed to completed")

	erased := ask("erase")
	decide(erased, "erase")
	f.heard("the erasure", erased, "PrivacyRequest created", "PrivacyRequest status_changed to completed")
	for _, id := range []any{refused, copied, erased} {
		_, payloads := f.news(id)
		if raw, _ := json.Marshal(payloads); strings.Contains(string(raw), "Rana") {
			f.t.Fatalf("an event keeps the person's name: %s", raw)
		}
	}
}
