//go:build integration

package app

import (
	"bufio"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// hears opens the stream of changes that an open page of this person listens
// to, and returns what waits for the next change of a kind.
func (c *flowCompany) hears(server string) func(what, kind string) {
	c.t.Helper()
	req, err := http.NewRequestWithContext(c.t.Context(), http.MethodGet, server+c.automation("/events/stream"), http.NoBody)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-Company-ID", c.companyID)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK {
		c.t.Fatalf("the stream of changes answered %d", res.StatusCode)
	}
	lines := make(chan string, 64)
	go func() {
		defer close(lines)
		for scanner := bufio.NewScanner(res.Body); scanner.Scan(); {
			if data, ok := strings.CutPrefix(scanner.Text(), "data: "); ok {
				lines <- data
			}
		}
	}()
	return func(what, kind string) {
		c.t.Helper()
		late := time.After(5 * time.Second)
		for {
			select {
			case line, open := <-lines:
				if !open {
					c.t.Fatalf("%s: the stream of changes closed", what)
				}
				if strings.Contains(line, `"kind":"`+kind+`"`) {
					return
				}
			case <-late:
				c.t.Fatalf("%s: an open page heard nothing", what)
			}
		}
	}
}

func TestFlowsWaitingChanges(t *testing.T) {
	owner := newFlowCompany(t, 2)
	second := owner.as("tenant_admin")
	const key = "record.task.create"
	refuses := rule{reads: []string{"title"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{`"Secret"`, `false`, `"No secrets."`},
	}}
	owner.put(key, refuses)

	t.Run("a stored table is changed on its rule's page and nowhere else", func(t *testing.T) {
		c := owner.in(t)
		tables := c.must("read the tables", c.ask(http.MethodGet, c.first, c.automation("/logic/"+key+"/decision-tables"), nil), http.StatusOK)
		id := ""
		if _, after, ok := strings.Cut(tables.body, `"id":"`); ok {
			id, _, _ = strings.Cut(after, `"`)
		}
		if id == "" {
			t.Fatalf("no table in %s", tables.body)
		}
		before := c.count("decision_tables WHERE id = $1 AND deleted_at IS NULL AND name <> 'Mine'", id)
		for _, person := range []*flowCompany{owner.in(t), owner.as("manager").in(t)} {
			for what, got := range map[string]answer{
				"rename": person.edit(person.first, "DecisionTable", id, map[string]any{"name": "Mine"}),
				"write":  person.create(person.first, "DecisionTable", map[string]any{"logic_key": key, "name": "Mine"}),
				"delete": person.ask(http.MethodDelete, person.first, "/api/v1/entities/DecisionTable/"+id, nil),
			} {
				if got.status < 400 || got.status >= 500 {
					t.Errorf("%s through the record API answered %d, want a refusal\n%s", what, got.status, got.body)
				}
			}
		}
		if after := c.count("decision_tables WHERE id = $1 AND deleted_at IS NULL AND name <> 'Mine'", id); before != 1 || after != 1 {
			t.Errorf("the stored table changed: %d before, %d after", before, after)
		}
		if n := c.count("decision_tables WHERE tenant_id = $1 AND name = 'Mine'", c.tenantID); n != 0 {
			t.Errorf("%d tables were written through the record API", n)
		}
	})

	t.Run("open pages hear that a change waits, was sent back or taken back", func(t *testing.T) {
		c, reviewer := owner.in(t), second.in(t)
		c.must("ask for a second person", c.ask(http.MethodPut, c.first, c.automation("/logic/approval-gate"), map[string]any{"enabled": true}), http.StatusOK)
		heard := reviewer.hears(reviewer.second)

		publish := func() string {
			t.Helper()
			got := c.must("send the change", c.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/publish"), map[string]any{"changeSummary": "a test"}), http.StatusOK, http.StatusCreated, http.StatusAccepted)
			revision, _ := got.data["revision"].(map[string]any)
			if revision["status"] != "pending_approval" {
				t.Fatalf("the change does not wait: %s", got.body)
			}
			return fmt.Sprint(revision["id"])
		}
		id := publish()
		heard("a change was sent", "logic")
		reviewer.must("send it back", reviewer.ask(http.MethodPost, reviewer.first, reviewer.automation("/logic/"+key+"/revisions/"+id+"/reject"), map[string]any{"reason": "not yet"}), http.StatusOK)
		heard("it was sent back", "logic")
		id = publish()
		heard("it was sent again", "logic")
		c.must("take it back", c.ask(http.MethodPost, c.first, c.automation("/logic/"+key+"/revisions/"+id+"/withdraw"), map[string]any{"reason": "a mistake"}), http.StatusOK)
		heard("it was taken back", "logic")
	})
}
