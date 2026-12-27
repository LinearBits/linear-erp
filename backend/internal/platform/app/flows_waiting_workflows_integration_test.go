//go:build integration

package app

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
)

// waiting are workflows of a company whose changes need a second person.
type waiting struct{ *flowCompany }

// steps is a workflow that leaves a note on every new task.
func (waiting) steps(note string) map[string]any {
	input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
	return map[string]any{
		"name": "Note on a task", "trigger": "erp_event",
		"nodes": []map[string]any{
			{"id": "trigger", "name": "A task is made", "type": "receive-erp-event", "x": 80, "y": 160, "inputs": []map[string]any{
				input("eventName", "entity.created"), input("entityType", "Task"),
			}},
			{"id": "note", "name": "Leave a note", "type": "erp-update-entity", "x": 420, "y": 160, "inputs": []map[string]any{
				input("entityType", "Task"), input("entityId", "{{entity.id}}"), input("data", map[string]any{"description": note}),
			}},
		},
		"edges": []map[string]any{{"id": "e1", "source": "trigger", "target": "note"}},
	}
}

func (w waiting) path(id any, rest string) string {
	return w.automation("/workflows/" + fmt.Sprint(id) + rest)
}

func (w waiting) version(id any) any {
	w.t.Helper()
	return w.must("open the workflow", w.ask(http.MethodGet, w.first, w.path(id, ""), nil), http.StatusOK).data["updatedAt"]
}

// save changes what the workflow does the way the designer saves it.
func (w waiting) save(id any, note string) answer {
	w.t.Helper()
	body := w.steps(note)
	body["version"] = w.version(id)
	return w.must("save the draft", w.ask(http.MethodPut, w.first, w.path(id, ""), body), http.StatusOK)
}

func (w waiting) turnOn(id any) answer {
	w.t.Helper()
	return w.ask(http.MethodPatch, w.first, w.path(id, "/enabled"), map[string]any{"enabled": true, "version": w.version(id)})
}

// send publishes the draft and returns the revision that waits.
func (w waiting) send(id any) string {
	w.t.Helper()
	got := w.must("send the change", w.ask(http.MethodPost, w.first, w.path(id, "/publish"), map[string]any{
		"changeSummary": "a test", "version": w.version(id),
	}), http.StatusOK)
	revision, _ := got.data["revision"].(map[string]any)
	if revision["status"] != "pending_approval" {
		w.t.Fatalf("the change does not wait: %s", got.body)
	}
	return fmt.Sprint(revision["id"])
}

// leaves is what the workflow does to a new task, asked on the other server.
func (w waiting) leaves(note string) {
	w.t.Helper()
	task := w.must("a task", w.create(w.second, "Task", map[string]any{"title": "Call the bank"}), http.StatusCreated).data
	w.soon("a new task says "+note, func() bool { return w.read("Task", task["id"])["description"] == note })
}

func TestFlowsWaitingWorkflows(t *testing.T) {
	owner := waiting{newFlowCompany(t, 2)}
	second := waiting{owner.as("tenant_admin")}
	needApproval := func(on bool) {
		t.Helper()
		owner.must("ask for a second person", owner.ask(http.MethodPut, owner.first, owner.automation("/logic/approval-gate"), map[string]any{"enabled": on}), http.StatusOK)
	}
	in := func(t *testing.T) (waiting, waiting) {
		return waiting{owner.in(t)}, waiting{second.in(t)}
	}

	t.Run("nobody turns on what only its author has seen", func(t *testing.T) {
		c, reviewer := in(t)
		needApproval(true)
		on := c.steps("unseen")
		on["enabled"] = true
		if got := c.ask(http.MethodPost, c.first, c.automation("/workflows"), on); got.status != http.StatusUnprocessableEntity {
			t.Fatalf("made turned on: %d %s", got.status, got.body)
		}
		id := c.must("make it", c.ask(http.MethodPost, c.first, c.automation("/workflows"), c.steps("unseen")), http.StatusCreated).data["id"]
		defer c.ask(http.MethodDelete, c.first, c.path(id, ""), nil)

		never := "Changes need a second person's approval here. Publish this workflow first. You can turn it on once it is approved."
		if got := c.turnOn(id); got.status != http.StatusUnprocessableEntity || got.message != never {
			t.Fatalf("turned on before it was published: %d %s", got.status, got.body)
		}
		saved := maps.Clone(on)
		saved["version"] = c.version(id)
		if got := c.ask(http.MethodPut, c.first, c.path(id, ""), saved); got.status != http.StatusUnprocessableEntity || got.message != never {
			t.Fatalf("turned on with a save: %d %s", got.status, got.body)
		}
		revision := c.send(id)
		if got := c.turnOn(id); got.status != http.StatusUnprocessableEntity || got.message != "This workflow waits for approval. You can turn it on once it is approved." {
			t.Fatalf("turned on while it waits: %d %s", got.status, got.body)
		}
		if n := c.count("workflows WHERE id = $1 AND enabled", id); n != 0 {
			t.Fatal("it is on all the same")
		}
		if got := c.ask(http.MethodPost, c.first, c.path(id, "/revisions/"+revision+"/approve"), nil); got.status != http.StatusForbidden {
			t.Fatalf("its author approved it: %d %s", got.status, got.body)
		}
		reviewer.must("approve it", reviewer.ask(http.MethodPost, reviewer.second, reviewer.path(id, "/revisions/"+revision+"/approve"), nil), http.StatusOK)
		c.must("turn it on", c.turnOn(id), http.StatusOK)
		c.leaves("unseen")
	})

	t.Run("what is approved runs, and what its author went on with stays a draft", func(t *testing.T) {
		c, reviewer := in(t)
		needApproval(true)
		id := c.must("make it", c.ask(http.MethodPost, c.first, c.automation("/workflows"), c.steps("one")), http.StatusCreated).data["id"]
		defer c.ask(http.MethodDelete, c.first, c.path(id, ""), nil)
		approve := func(revision string) answer {
			t.Helper()
			return reviewer.must("approve it", reviewer.ask(http.MethodPost, reviewer.first, reviewer.path(id, "/revisions/"+revision+"/approve"), nil), http.StatusOK)
		}
		approve(c.send(id))
		c.must("turn it on", c.turnOn(id), http.StatusOK)
		c.leaves("one")

		c.save(id, "two")
		revision := c.send(id)
		c.save(id, "three")
		c.leaves("one")
		approve(revision)
		c.leaves("two")
		if draft := c.must("open the draft", c.ask(http.MethodGet, c.first, c.path(id, ""), nil), http.StatusOK); !strings.Contains(draft.body, `"three"`) || strings.Contains(draft.body, `"two"`) {
			t.Fatalf("the draft is not what its author saved last: %s", draft.body)
		}
	})

	t.Run("what ran before goes on until a change is approved", func(t *testing.T) {
		c, reviewer := in(t)
		needApproval(false)
		on := c.steps("before")
		on["enabled"] = true
		id := c.must("make it turned on", c.ask(http.MethodPost, c.first, c.automation("/workflows"), on), http.StatusCreated).data["id"]
		defer c.ask(http.MethodDelete, c.first, c.path(id, ""), nil)
		c.leaves("before")
		needApproval(true)
		c.leaves("before")
		c.save(id, "after")
		c.leaves("before")
		revision := c.send(id)
		c.leaves("before")
		reviewer.must("approve it", reviewer.ask(http.MethodPost, reviewer.first, reviewer.path(id, "/revisions/"+revision+"/approve"), nil), http.StatusOK)
		c.leaves("after")
	})

	t.Run("a version that cannot run any more is not approved, and goes on waiting", func(t *testing.T) {
		c, reviewer := in(t)
		needApproval(true)
		id := c.must("make it", c.ask(http.MethodPost, c.first, c.automation("/workflows"), c.steps("later")), http.StatusCreated).data["id"]
		defer c.ask(http.MethodDelete, c.first, c.path(id, ""), nil)
		revision := c.send(id)
		app := func(on bool) {
			t.Helper()
			c.must("switch the app of the tasks", c.ask(http.MethodPost, c.first, "/api/v1/plugins/toggle/collaboration", map[string]any{"enabled": on, "company_id": c.companyID}), http.StatusOK)
		}
		app(false)
		defer app(true)
		approve := reviewer.path(id, "/revisions/"+revision+"/approve")
		if got := reviewer.ask(http.MethodPost, reviewer.first, approve, nil); got.status != http.StatusUnprocessableEntity {
			t.Fatalf("approved a workflow on an app that is off: %d %s", got.status, got.body)
		}
		if status := c.text("SELECT status FROM code_revisions WHERE id = $1", revision); status != "pending_approval" {
			t.Fatalf("the version is %s now", status)
		}
		app(true)
		reviewer.must("approve it", reviewer.ask(http.MethodPost, reviewer.first, approve, nil), http.StatusOK)
	})

	t.Run("its author takes a version back, and sends another one", func(t *testing.T) {
		c, reviewer := in(t)
		needApproval(true)
		id := c.must("make it", c.ask(http.MethodPost, c.first, c.automation("/workflows"), c.steps("too soon")), http.StatusCreated).data["id"]
		defer c.ask(http.MethodDelete, c.first, c.path(id, ""), nil)
		revision := c.send(id)
		waits := func() bool {
			t.Helper()
			list := reviewer.must("list what waits", reviewer.ask(http.MethodGet, reviewer.second, reviewer.automation("/workflows/revisions/pending"), nil), http.StatusOK)
			return strings.Contains(list.body, revision)
		}
		if !waits() {
			t.Fatal("the version is not among those that wait")
		}
		back := "/revisions/" + revision + "/withdraw"
		if got := reviewer.ask(http.MethodPost, reviewer.first, reviewer.path(id, back), nil); got.status != http.StatusForbidden {
			t.Fatalf("somebody else took it back: %d %s", got.status, got.body)
		}
		taken := c.must("take it back", c.ask(http.MethodPost, c.first, c.path(id, back), nil), http.StatusOK).data
		if taken["status"] != "rejected" || taken["rejectedById"] != taken["submittedById"] {
			t.Fatalf("the version is %v, closed by %v", taken["status"], taken["rejectedById"])
		}
		if waits() {
			t.Fatal("it still waits")
		}
		if got := reviewer.ask(http.MethodPost, reviewer.first, reviewer.path(id, "/revisions/"+revision+"/approve"), nil); got.status == http.StatusOK {
			t.Fatalf("approved what its author took back: %s", got.body)
		}
		c.save(id, "ready")
		reviewer.must("approve the next one", reviewer.ask(http.MethodPost, reviewer.first, reviewer.path(id, "/revisions/"+c.send(id)+"/approve"), nil), http.StatusOK)
		c.must("turn it on", c.turnOn(id), http.StatusOK)
		c.leaves("ready")
	})

	t.Run("a draft somebody else saved meanwhile is not published", func(t *testing.T) {
		c, _ := in(t)
		needApproval(false)
		id := c.must("make it", c.ask(http.MethodPost, c.first, c.automation("/workflows"), c.steps("mine")), http.StatusCreated).data["id"]
		defer c.ask(http.MethodDelete, c.first, c.path(id, ""), nil)
		seen := c.version(id)
		c.save(id, "theirs")
		got := c.ask(http.MethodPost, c.first, c.path(id, "/publish"), map[string]any{"version": seen})
		if got.status != http.StatusConflict {
			t.Fatalf("published what nobody looked at: %d %s", got.status, got.body)
		}
		if n := c.count("code_revisions WHERE resource_type = 'workflow' AND resource_id = $1", id); n != 0 {
			t.Fatalf("%d versions were kept", n)
		}
		c.must("publish what is there", c.ask(http.MethodPost, c.first, c.path(id, "/publish"), map[string]any{"version": c.version(id)}), http.StatusOK)
	})
}
