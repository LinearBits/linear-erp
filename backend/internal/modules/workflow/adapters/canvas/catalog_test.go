package canvas

import (
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func sampleLogic() []LogicCatalogEntry {
	return []LogicCatalogEntry{{
		Key:            "pricing.resolve",
		Title:          "Pricing",
		Module:         "sales",
		Representation: "decision_table",
	}}
}

func TestBuildCanvasCatalog(t *testing.T) {
	cat := BuildCanvasCatalog(nodes.Default.Types(), sampleLogic())

	if len(cat.Nodes) == 0 {
		t.Fatal("catalog has no nodes (node registry not populated?)")
	}
	if len(cat.Triggers) == 0 {
		t.Fatal("catalog has no triggers")
	}
	if len(cat.Logic) == 0 {
		t.Fatal("catalog has no logic entries")
	}

	for _, n := range cat.Nodes {
		if n.Key == "" {
			t.Fatalf("node entry with empty key: %+v", n)
		}
		if n.Kind == "" {
			t.Fatalf("node %q has empty kind", n.Key)
		}
		if n.Category == "" {
			t.Fatalf("node %q has empty category", n.Key)
		}
	}

	var haveManual bool
	for _, tr := range cat.Triggers {
		if tr.Type == "" || tr.Title == "" {
			t.Fatalf("trigger with empty type/title: %+v", tr)
		}
		if tr.Type == wftypes.TriggerManual {
			haveManual = true
		}
	}
	if !haveManual {
		t.Error("missing builtin manual trigger")
	}

	for _, l := range cat.Logic {
		if l.Key == "" || l.Title == "" || l.Module == "" || l.Representation == "" {
			t.Fatalf("logic entry missing required field: %+v", l)
		}
	}
}

// The catalog used to guess a node's category and kind from its tags and id,
// which filed the HTTP triggers under "Data" and fetch under logic. Both now
// follow the category the node declares.
func TestNodeCatalog_CategoryAndKindFollowTheDeclaredCategory(t *testing.T) {
	declared := []nodes.NodeType{
		{ID: "http-webhook", Category: nodes.CategoryTrigger, Tags: []string{"Data", "Network"}},
		{ID: "receive-scheduled-trigger", Category: nodes.CategoryTrigger, Tags: []string{"Parameter"}},
		{ID: "fetch", Category: nodes.CategoryIntegration, Tags: []string{"Logic"}},
		{ID: "decision-table", Category: nodes.CategoryLogic},
		{ID: "conditional-fork", Category: nodes.CategoryLogic},
		{ID: "erp-create-entity", Category: nodes.CategoryERP, Tags: []string{"ERP"}},
		{ID: "workflow-delay", Category: nodes.CategoryFlow},
	}
	want := map[string][2]string{
		"http-webhook":              {nodes.CategoryTrigger, "trigger"},
		"receive-scheduled-trigger": {nodes.CategoryTrigger, "trigger"},
		"fetch":                     {nodes.CategoryIntegration, "action"},
		"decision-table":            {nodes.CategoryLogic, "decision_table"},
		"conditional-fork":          {nodes.CategoryLogic, "logic"},
		"erp-create-entity":         {nodes.CategoryERP, "action"},
		"workflow-delay":            {nodes.CategoryFlow, "action"},
	}
	got := buildNodeCatalog(declared)
	if len(got) != len(want) {
		t.Fatalf("catalog has %d nodes, want %d", len(got), len(want))
	}
	for _, entry := range got {
		if pair := [2]string{entry.Category, entry.Kind}; pair != want[entry.Key] {
			t.Errorf("%s: category/kind = %v, want %v", entry.Key, pair, want[entry.Key])
		}
	}
}

func TestTriggerCatalog_CategoriesAreKeys(t *testing.T) {
	for _, tr := range buildTriggerCatalog() {
		want := nodes.CategoryTrigger
		if tr.Type == erpTriggerType {
			want = nodes.CategoryERP
		}
		if tr.Category != want {
			t.Errorf("trigger %q (%s): category = %q, want %q", tr.Title, tr.Type, tr.Category, want)
		}
	}
}

func TestDocumentSummaryMapping(t *testing.T) {
	ts := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	workflows := []struct {
		name     string
		wf       wftypes.Workflow
		wantKind string
	}{
		{
			name:     "legacy automation (empty kind)",
			wf:       wftypes.Workflow{ID: "wf1", Name: "Restock alert", UpdatedAt: ts},
			wantKind: "workflow",
		},
		{
			name:     "logic document",
			wf:       wftypes.Workflow{ID: "wf2", Name: "Pricing", Kind: "logic", LogicKey: "pricing.resolve", Status: "published", Tags: []string{"sales"}, UpdatedAt: ts},
			wantKind: "logic",
		},
		{
			name:     "process document",
			wf:       wftypes.Workflow{ID: "wf3", Name: "Approval", Kind: "process", UpdatedAt: ts},
			wantKind: "process",
		},
	}
	for _, tc := range workflows {
		t.Run(tc.name, func(t *testing.T) {
			s := WorkflowToSummary(tc.wf)
			if s.ID != tc.wf.ID {
				t.Fatalf("id = %q, want %q", s.ID, tc.wf.ID)
			}
			if s.Kind != tc.wantKind {
				t.Fatalf("kind = %q, want %q", s.Kind, tc.wantKind)
			}
			if s.Name != tc.wf.Name {
				t.Fatalf("name = %q, want %q", s.Name, tc.wf.Name)
			}
			if s.UpdatedAt != FormatDocumentTime(ts) {
				t.Fatalf("updatedAt = %q, want %q", s.UpdatedAt, FormatDocumentTime(ts))
			}
			if s.LogicKey != tc.wf.LogicKey {
				t.Fatalf("logicKey = %q, want %q", s.LogicKey, tc.wf.LogicKey)
			}
		})
	}

	ds := DecisionTableToSummary(DecisionTableSummaryInput{
		ID:          "dt1",
		LogicKey:    "sales.credit_check",
		DraftStatus: "draft",
		UpdatedAt:   ts,
	})
	if ds.Kind != "decision_table" {
		t.Fatalf("kind = %q, want decision_table", ds.Kind)
	}
	if ds.Name != "sales.credit_check" {
		t.Fatalf("name fallback = %q, want logicKey", ds.Name)
	}
	if ds.Status != "draft" {
		t.Fatalf("status = %q, want draft", ds.Status)
	}
	if ds.LogicKey != "sales.credit_check" {
		t.Fatalf("logicKey = %q, want sales.credit_check", ds.LogicKey)
	}
	if ds.Representation != "table_only" {
		t.Fatalf("representation = %q, want table_only", ds.Representation)
	}
}

func TestDecisionTableMatchesFilter(t *testing.T) {
	dt := DecisionTableSummaryInput{
		ID:       "dt-noor-pos_checkout_validate",
		LogicKey: "pos.checkout.validate",
		Name:     "Pos Checkout Validate",
	}

	if DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{}) {
		t.Fatal("unfiltered canvas lists should hide table-only rules")
	}
	if DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{Kinds: []string{"workflow", "logic"}}) {
		t.Fatal("hub kind=workflow,logic should hide table-only rules")
	}
	if !DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{Kinds: []string{"decision_table"}}) {
		t.Fatal("kind=decision_table should include the table")
	}
	if DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{Query: "checkout"}) {
		t.Fatal("search without kind=decision_table should hide tables")
	}
	if !DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{Kinds: []string{"decision_table"}, Query: "checkout"}) {
		t.Fatal("query should match name")
	}
	if !DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{Kinds: []string{"decision_table"}, Query: "POS.CHECKOUT"}) {
		t.Fatal("query should match logic key")
	}
	if DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{Query: "discount"}) {
		t.Fatal("unrelated query should exclude the table")
	}
	if DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{EntityType: "Product"}) {
		t.Fatal("entity-scoped lists should exclude untagged tables")
	}
	if DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{Kinds: []string{"decision_table"}, EntityType: "Product"}) {
		t.Fatal("an entity filter excludes tables even when their kind is requested")
	}
	dt.DraftStatus = "draft"
	if DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{Kinds: []string{"decision_table"}, Status: "published"}) {
		t.Fatal("a status filter should exclude tables in another status")
	}
	if !DecisionTableMatchesFilter(dt, CanvasDocumentsFilter{Kinds: []string{"decision_table"}, Status: "Draft"}) {
		t.Fatal("a status filter should keep tables in that status")
	}
}

func TestBuildCanvasCatalogWithConfigSchema(t *testing.T) {
	nodeTypes := []nodes.NodeType{
		{
			ID:   "schema-node",
			Name: "Schema Node",
			Type: "schema-node",
			ConfigSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{
						"type": "string",
					},
				},
			},
		},
	}

	cat := BuildCanvasCatalog(nodeTypes, nil)

	if len(cat.Nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(cat.Nodes))
	}

	n := cat.Nodes[0]
	if n.Key != "schema-node" {
		t.Errorf("expected key schema-node, got %q", n.Key)
	}

	expectedSchema := `{"properties":{"url":{"type":"string"}},"type":"object"}`
	if n.ConfigSchema != expectedSchema {
		t.Errorf("expected config schema %q, got %q", expectedSchema, n.ConfigSchema)
	}
}

func TestParseCanvasDocumentsFilter(t *testing.T) {
	values := url.Values{
		"tag":        {"approvals", "ops"},
		"kind":       {"workflow, logic,"},
		"q":          {"reorder"},
		"status":     {"archived"},
		"entityType": {"Product"},
		"entityId":   {"p-1"},
		"page":       {"3"},
		"size":       {"5000"},
	}
	got := ParseCanvasDocumentsFilter(values)
	want := CanvasDocumentsFilter{
		Tags: []string{"approvals", "ops"}, Kinds: []string{"workflow", "logic"},
		Query: "reorder", Status: "archived", EntityType: "Product", EntityID: "p-1",
		Page: 3, Size: maxDocumentsPageSize,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filter = %+v, want %+v", got, want)
	}

	unpaged := ParseCanvasDocumentsFilter(url.Values{"page": {"4"}})
	if unpaged.Page != 0 || unpaged.Size != 0 {
		t.Fatalf("a request without size must stay unpaged, got page=%d size=%d", unpaged.Page, unpaged.Size)
	}
}

// page and size are free text from the query string. Whatever they hold, the
// filter is a valid page: both capped, so the page's offset always fits.
func TestParseCanvasDocumentsFilter_PageAndSizeAreBounded(t *testing.T) {
	cases := []struct {
		name               string
		page, size         string
		wantPage, wantSize int
	}{
		{name: "page defaults to the first", size: "20", wantPage: 1, wantSize: 20},
		{name: "page kept", page: "7", size: "20", wantPage: 7, wantSize: 20},
		{name: "page zero", page: "0", size: "20", wantPage: 1, wantSize: 20},
		{name: "negative page", page: "-3", size: "20", wantPage: 1, wantSize: 20},
		{name: "page is not a number", page: "two", size: "20", wantPage: 1, wantSize: 20},
		{name: "page far below any int", page: "-99999999999999999999", size: "20", wantPage: 1, wantSize: 20},
		{name: "largest page", page: "2147483647", size: "200", wantPage: maxDocumentsPage, wantSize: 200},
		{name: "page above the cap", page: "2147483648", size: "200", wantPage: maxDocumentsPage, wantSize: 200},
		{name: "page whose offset would overflow", page: "9223372036854775807", size: "200", wantPage: maxDocumentsPage, wantSize: 200},
		{name: "page beyond any int", page: "99999999999999999999", size: "200", wantPage: maxDocumentsPage, wantSize: 200},
		{name: "size above the cap", page: "2", size: "201", wantPage: 2, wantSize: maxDocumentsPageSize},
		{name: "size beyond any int", page: "2", size: "99999999999999999999", wantPage: 2, wantSize: maxDocumentsPageSize},
		{name: "size zero is unpaged", page: "2", size: "0"},
		{name: "negative size is unpaged", page: "2", size: "-5"},
		{name: "size is not a number", page: "2", size: "all"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values := url.Values{}
			if tc.page != "" {
				values.Set("page", tc.page)
			}
			if tc.size != "" {
				values.Set("size", tc.size)
			}
			got := ParseCanvasDocumentsFilter(values)
			if got.Page != tc.wantPage || got.Size != tc.wantSize {
				t.Fatalf("page=%d size=%d, want page=%d size=%d", got.Page, got.Size, tc.wantPage, tc.wantSize)
			}
		})
	}
}

// A document's updatedAt is the version the client sends back with its next
// write, so the list must not round it to seconds.
func TestWorkflowToSummary_KeepsVersionPrecision(t *testing.T) {
	ts := time.Date(2026, 6, 1, 12, 0, 0, 123456000, time.UTC)
	got := WorkflowToSummary(wftypes.Workflow{ID: "wf-1", UpdatedAt: ts, CreatedBy: "user-a", Trigger: "manual", Description: "d"})
	parsed, err := time.Parse(time.RFC3339Nano, got.UpdatedAt)
	if err != nil {
		t.Fatalf("updatedAt %q does not parse: %v", got.UpdatedAt, err)
	}
	if !parsed.Equal(ts) {
		t.Fatalf("updatedAt = %s, want %s to the microsecond", parsed, ts)
	}
	if got.OwnerID != "user-a" || got.Trigger != "manual" || got.Description != "d" {
		t.Fatalf("summary = %+v, want owner, trigger and description", got)
	}
}

func TestWorkflowSummaryStatus(t *testing.T) {
	if got := WorkflowSummaryStatus(wftypes.Workflow{Kind: "logic", LogicStatus: "published"}); got != "published" {
		t.Fatalf("logic published = %q", got)
	}
	if got := WorkflowSummaryStatus(wftypes.Workflow{PublishedRevisionID: "rev-1"}); got != "published" {
		t.Fatalf("revision published = %q", got)
	}
	if got := WorkflowSummaryStatus(wftypes.Workflow{Status: "archived"}); got != "archived" {
		t.Fatalf("metadata archived = %q", got)
	}
}

func TestBuildCanvasCatalog_IncludesERPTriggers(t *testing.T) {
	cat := BuildCanvasCatalog(nodes.Default.Types(), nil)
	if !catalogHasNodeKey(cat.Nodes, "receive-erp-event") {
		t.Fatal("receive-erp-event should appear in the palette")
	}
	if !catalogHasERPTrigger(cat.Triggers, "sale.created") {
		t.Fatal("expected ERP trigger catalog entries")
	}
}

func catalogHasERPTrigger(triggers []TriggerCatalogEntry, eventName string) bool {
	for _, tr := range triggers {
		if tr.ERPEvent == eventName {
			return true
		}
	}
	return false
}

func TestFormatERPEventTitle(t *testing.T) {
	if got := formatERPEventTitle("sale.created"); got != "Sale Created" {
		t.Fatalf("title = %q", got)
	}
	if got := formatERPEventTitle("auth.login.succeeded"); got != "Auth Login Succeeded" {
		t.Fatalf("title = %q", got)
	}
}

func catalogHasNodeKey(nodes []NodeCatalogEntry, key string) bool {
	for _, n := range nodes {
		if n.Key == key {
			return true
		}
	}
	return false
}
