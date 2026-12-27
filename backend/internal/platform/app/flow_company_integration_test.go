//go:build integration

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// flowCompany is a company with every module on, worked on over HTTP as its
// people do: the tests that change its rules and workflows and look at what the
// modules do then. first and second are two servers that share a database and
// nothing else, or one server twice.
type flowCompany struct {
	t             *testing.T
	pool          *pgxpool.Pool
	first, second string
	tenantID      string
	companyID     string
	userID        string
	token         string
}

func newFlowCompany(t *testing.T, servers int) *flowCompany {
	ctx := t.Context()
	c := &flowCompany{t: t, pool: testutil.OpenIntegrationPool(t, ctx), tenantID: uuid.NewString(), companyID: uuid.NewString()}
	// They also run the work beside the requests, as deployed servers do.
	c.first = startServerProcess(t, serverBackground+"=1")
	if c.second = c.first; servers > 1 {
		c.second = startServerProcess(t, serverBackground+"=1")
	}
	c.exec(`INSERT INTO tenants (id, name) VALUES ($1, 'Connected flows')`, c.tenantID)
	t.Cleanup(func() {
		_, _ = c.pool.Exec(context.WithoutCancel(ctx), `DELETE FROM tenants WHERE id = $1`, c.tenantID)
	})
	c.exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Shop', 'USD')`, c.companyID, c.tenantID)
	c.exec(`INSERT INTO tenant_modules (id, tenant_id, module_id, module_code, enabled, status, subscription_type, raw_payload)
		SELECT gen_random_uuid()::text, $1::uuid, id, code, true, 'active', 'included', '{}'::jsonb
		FROM modules WHERE deleted_at IS NULL AND COALESCE(code, '') <> ''`, c.tenantID)
	return c.as("tenant_admin")
}

// as is the company worked on by another person, who holds role: "manager",
// "cashier", "accountant" and so on.
func (c *flowCompany) as(role string) *flowCompany {
	c.t.Helper()
	other := *c
	other.userID = uuid.NewString()
	var company any
	if role != "tenant_admin" {
		company = c.companyID
	}
	c.exec(`INSERT INTO workspace_members (id, tenant_id, email, full_name, status) VALUES ($1, $2, $3, $4, 'active')`,
		other.userID, c.tenantID, other.userID+"@test.local", "The "+role)
	c.exec(`INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, true, NOW(), NOW())`, other.userID, c.tenantID, company, role)
	query := url.Values{"user": {other.userID}, "tenant": {c.tenantID}, "role": {role}}
	status, body := call(c.t, http.MethodGet, c.first+"/test/token?"+query.Encode(), "", "")
	if status != http.StatusOK {
		c.t.Fatalf("token: %d %s", status, body)
	}
	other.token = body
	return &other
}

// in is the company in a subtest.
func (c *flowCompany) in(t *testing.T) *flowCompany {
	own := *c
	own.t = t
	return &own
}

func (c *flowCompany) exec(sql string, args ...any) {
	c.t.Helper()
	if _, err := c.pool.Exec(c.t.Context(), sql, args...); err != nil {
		c.t.Fatalf("%v\n%s", err, sql)
	}
}

func (c *flowCompany) count(from string, args ...any) int {
	c.t.Helper()
	var n int
	if err := c.pool.QueryRow(c.t.Context(), "SELECT count(*) FROM "+from, args...).Scan(&n); err != nil {
		c.t.Fatalf("%v\n%s", err, from)
	}
	return n
}

type answer struct {
	status int
	body   string
	data   map[string]any
	// message and details are of a refusal.
	message string
	details map[string]any
}

func (c *flowCompany) ask(method, server, path string, body any) answer {
	c.t.Helper()
	raw := ""
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		raw = string(encoded)
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, server+path, strings.NewReader(raw))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+req.Host)
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-Company-ID", c.companyID)
	status, text := send(c.t, req)
	out := answer{status: status, body: text}
	var envelope struct {
		Data  map[string]any `json:"data"`
		Error struct {
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(text), &envelope) == nil {
		out.data, out.message, out.details = envelope.Data, envelope.Error.Message, envelope.Error.Details
	}
	if out.data == nil {
		_ = json.Unmarshal([]byte(text), &out.data)
	}
	return out
}

func (c *flowCompany) must(what string, got answer, want ...int) answer {
	c.t.Helper()
	for _, status := range want {
		if got.status == status {
			return got
		}
	}
	c.t.Fatalf("%s: answered %d, want %v\n%s", what, got.status, want, got.body)
	return got
}

func (c *flowCompany) automation(path string) string {
	return "/api/v1/workflow/tenants/" + c.tenantID + path
}

func (c *flowCompany) create(server, entity string, fields map[string]any) answer {
	c.t.Helper()
	return c.ask(http.MethodPost, server, "/api/v1/entities/"+entity+"/", fields)
}

func (c *flowCompany) edit(server, entity string, id any, fields map[string]any) answer {
	c.t.Helper()
	return c.ask(http.MethodPatch, server, fmt.Sprintf("/api/v1/entities/%s/%v", entity, id), fields)
}

func (c *flowCompany) read(entity string, id any) map[string]any {
	c.t.Helper()
	return c.must("read a "+entity, c.ask(http.MethodGet, c.first, fmt.Sprintf("/api/v1/entities/%s/%v", entity, id), nil), http.StatusOK).data
}

// do calls a function of the ERP, as a button of a screen does.
func (c *flowCompany) do(server, function string, payload map[string]any) answer {
	c.t.Helper()
	return c.ask(http.MethodPost, server, "/api/v1/functions/"+function, payload)
}

// rule is a decision table of the company under test. A cell is written as in
// the editor: `"US"`, `> 100`, `false`. An empty cell of an input matches
// anything, `null` a field that is empty.
type rule struct {
	reads, answers []string
	rows           [][]string
}

func (r rule) document() map[string]any {
	columns := func(prefix string, fields []string) []map[string]any {
		out := make([]map[string]any, len(fields))
		for i, field := range fields {
			out[i] = map[string]any{"id": fmt.Sprintf("%s%d", prefix, i), "name": field, "field": field}
		}
		return out
	}
	rows := make([]map[string]any, len(r.rows))
	for i, row := range r.rows {
		cells := map[string]any{"_id": fmt.Sprintf("row%d", i)}
		for at, cell := range row {
			if at < len(r.reads) {
				cells[fmt.Sprintf("in%d", at)] = cell
			} else {
				cells[fmt.Sprintf("out%d", at-len(r.reads))] = cell
			}
		}
		rows[i] = cells
	}
	return map[string]any{
		"nodes": []map[string]any{
			{"id": "input", "type": "inputNode", "name": "Request", "position": map[string]any{"x": 0, "y": 0}},
			{
				"id": "table", "type": "decisionTableNode", "name": "Rule", "position": map[string]any{"x": 300, "y": 0},
				"content": map[string]any{"hitPolicy": "first", "inputs": columns("in", r.reads), "outputs": columns("out", r.answers), "rules": rows},
			},
			{"id": "output", "type": "outputNode", "name": "Answer", "position": map[string]any{"x": 600, "y": 0}},
		},
		"edges": []map[string]any{
			{"id": "e1", "type": "edge", "sourceId": "input", "targetId": "table"},
			{"id": "e2", "type": "edge", "sourceId": "table", "targetId": "output"},
		},
	}
}

// put saves a rule of the company's own under its key and publishes it, through
// the first server: a built-in key ("sales.credit_check") or a hook
// ("record.vendor.create", "action.sellMembership").
func (c *flowCompany) put(key string, r rule) {
	c.t.Helper()
	c.must("publish "+key, c.tryPut(key, r), http.StatusOK)
}

func (c *flowCompany) tryPut(key string, r rule) answer {
	c.t.Helper()
	path := c.automation("/logic/" + key + "/decision-tables")
	saved := map[string]any{"name": "Company rule", "content": r.document()}
	listed := c.must("read the tables of "+key, c.ask(http.MethodGet, c.first, path, nil), http.StatusOK)
	if tables, _ := listed.data["decisionTables"].([]any); len(tables) > 0 {
		table, _ := tables[0].(map[string]any)
		saved["version"] = table["version"]
		c.must("save "+key, c.ask(http.MethodPut, c.first, c.automation("/decision-tables/"+fmt.Sprint(table["id"])), saved), http.StatusOK)
	} else {
		c.must("save "+key, c.ask(http.MethodPost, c.first, path, saved), http.StatusCreated)
	}
	return c.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/publish"), map[string]any{"changeSummary": "a test"})
}

func (c *flowCompany) turnOff(key string) {
	c.t.Helper()
	c.must("turn off "+key, c.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/unpublish"), nil), http.StatusOK)
}

// soon waits for a change made through one server to count on another.
func (c *flowCompany) soon(what string, ok func() bool) {
	c.t.Helper()
	// Give the shared outbox poller room to drain under CI load.
	until := time.Now().Add(60 * time.Second)
	for !ok() {
		if time.Now().After(until) {
			c.t.Fatalf("waited in vain for: %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (c *flowCompany) refused(what string, got answer, key, message string) {
	c.t.Helper()
	if got.status != http.StatusUnprocessableEntity || got.message != message || got.details["rule"] != key {
		c.t.Fatalf("%s: answered %d %q %v, want a refusal by %s: %q\n%s", what, got.status, got.message, got.details, key, message, got.body)
	}
}

// text is the one value a query answers.
func (c *flowCompany) text(sql string, args ...any) string {
	c.t.Helper()
	var out *string
	if err := c.pool.QueryRow(c.t.Context(), sql, args...).Scan(&out); err != nil {
		c.t.Fatalf("%v\n%s", err, sql)
	}
	if out == nil {
		return ""
	}
	return *out
}

// offers fails unless a workflow on one of these record types, which only
// workflows know of, can be published and is offered exactly the fields that
// its events carry. The test has caused every kind of event of each by then.
func (c *flowCompany) offers(types ...string) {
	c.t.Helper()
	always := []string{"id", "tenant_id", "company_id", "entity_type", "entity_name", "_actor_id",
		events.PayloadRecordChange, events.PayloadOldStatus, events.PayloadNewStatus}
	for _, entity := range types {
		carried := strings.Fields(c.text(`SELECT string_agg(DISTINCT field, ' ') FROM event_outbox, jsonb_object_keys(payload_json) AS field
			WHERE tenant_id = $1 AND payload_json->>'entity_type' = $2`, c.tenantID, entity))
		carried = slices.DeleteFunc(carried, func(name string) bool { return slices.Contains(always, name) })
		var offered []string
		fields, _ := c.must("the fields of "+entity, c.ask(http.MethodGet, c.first, c.automation("/record-fields/"+entity), nil), http.StatusOK).data["fields"].([]any)
		for _, field := range fields {
			offered = append(offered, fmt.Sprint(field.(map[string]any)["name"]))
		}
		slices.Sort(carried)
		slices.Sort(offered)
		if !slices.Equal(carried, offered) {
			c.t.Errorf("%s: a workflow is offered %q and gets %q", entity, offered, carried)
		}
		input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
		made := c.must("a workflow on "+entity, c.ask(http.MethodPost, c.first, c.automation("/workflows"), map[string]any{
			"name": "On " + entity, "trigger": "erp_event",
			"nodes": []map[string]any{
				{"id": "start", "name": "It is new", "type": "receive-erp-event", "x": 80, "y": 160, "inputs": []map[string]any{input("eventName", "entity.created"), input("entityType", entity)}},
				{"id": "task", "name": "Add a task", "type": "erp-create-entity", "x": 420, "y": 160, "inputs": []map[string]any{input("entityType", "Task"), input("data", map[string]any{"title": "Look at it"})}},
			},
			"edges": []map[string]any{{"id": "e1", "source": "start", "target": "task"}},
		}), http.StatusCreated)
		c.must("publish a workflow on "+entity, c.ask(http.MethodPost, c.first, c.automation("/workflows/"+fmt.Sprint(made.data["id"])+"/publish"), map[string]any{}), http.StatusOK)
	}
}
