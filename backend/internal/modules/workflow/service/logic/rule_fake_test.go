package logic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var errRuleNotFound = errors.New("rule fake: not found")

const (
	fakeTenant   = "tenant-1"
	fakeCompany  = "company-a"
	otherCompany = "company-b"
)

// authorCtx and reviewerCtx are two users of the same company; a revision
// needs a reviewer other than its author.
func authorCtx() context.Context   { return userCtx(fakeCompany, "author") }
func reviewerCtx() context.Context { return userCtx(fakeCompany, "reviewer") }

// platformAdminCtx is a platform operator who has companyID selected. Such a
// user may act on the revisions of any company.
func platformAdminCtx(companyID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: fakeTenant, CompanyID: companyID, UserID: "operator", Role: "platform_admin",
	})
}

func userCtx(companyID, userID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: fakeTenant, CompanyID: companyID, UserID: userID, Role: "tenant_admin",
	})
}

// companyRule is the draft of one company rule.
type companyRule struct {
	graph  *wftypes.Workflow
	tables []*decisiontable.DecisionTable
	// deleted holds soft-deleted tables: their ids stay taken.
	deleted map[string]*decisiontable.DecisionTable
}

// ruleFake is an in-memory rule store: company drafts, immutable revisions with
// their approval state, and the inherited templates. It stands in for the
// repository, coderevision.Store and the template resolver.
type ruleFake struct {
	t         *testing.T
	drafts    map[string]*companyRule
	revisions []*coderevision.Revision
	templates map[string]*workflowbundle.Bundle
	gate      bool
	audits    []*LogicExecution
	// graphRefs records the table reference of every decision-table node the
	// fake graph runner evaluated.
	graphRefs  []string
	graphError string
	// publishOwnErr makes the next direct publish fail after the submit.
	publishOwnErr error
	// withdrawals counts the attempts to withdraw a revision.
	withdrawals int
	nextID      int
}

func newRuleFake(t *testing.T) *ruleFake {
	return &ruleFake{t: t, drafts: map[string]*companyRule{}, templates: map[string]*workflowbundle.Bundle{}}
}

func draftKey(ctx context.Context, logicKey string) string {
	return tenant.FromContext(ctx).CompanyID + "|" + logicKey
}

func (f *ruleFake) rule(ctx context.Context, logicKey string) *companyRule {
	key := draftKey(ctx, logicKey)
	if f.drafts[key] == nil {
		f.drafts[key] = &companyRule{deleted: map[string]*decisiontable.DecisionTable{}}
	}
	return f.drafts[key]
}

func (f *ruleFake) id(prefix string) string {
	f.nextID++
	return fmt.Sprintf("%s-%d", prefix, f.nextID)
}

// service wires a logic Service over the fake.
func (f *ruleFake) service() *Service {
	var s *Service
	s = NewService(auditRepo{fake: f}, Hooks{
		CatalogEntryByKey: func(key string) *CatalogEntry {
			entry := workflowcatalog.EntryOrCustomByKey(key)
			if entry == nil {
				return nil
			}
			return &CatalogEntry{
				Title: entry.Title, Kind: entry.Kind, Representation: entry.Representation, MayBeSilent: entry.StandsBeforeAChange(),
				Example: entry.Example, RecordOf: entry.RecordOf,
			}
		},
		ErrNotFound:           func() error { return errRuleNotFound },
		ValidateLogicInput:    func(string, map[string]any) error { return nil },
		ValidateLogicOutput:   func(string, map[string]any) error { return nil },
		CatalogUsesGraph:      fakeUsesGraph,
		DraftBundle:           f.draftBundle,
		InheritedBundle:       f.inheritedBundle,
		EnsureCompanyOverride: f.ensureCompanyOverride,
		ValidateForPublish:    func(context.Context, string, *workflowbundle.Bundle) error { return nil },
		ApprovalGateEnabled:   func(context.Context) bool { return f.gate },
		Revisions:             f,
		Drafts:                f,
		ExecuteGraph: func(ctx context.Context, logicKey string, src *Source, input map[string]any) *SimulateLogicResponse {
			return f.executeGraph(ctx, s, logicKey, src, input)
		},
	})
	return s
}

func fakeUsesGraph(logicKey string) bool {
	entry := workflowcatalog.EntryByKey(logicKey)
	if entry == nil {
		return false
	}
	switch strings.ToLower(entry.Representation) {
	case "hybrid", "graph", "process":
		return true
	default:
		return false
	}
}

// executeGraph is a minimal graph runner: it evaluates every decision-table
// node through the loader of logic-graph runs, in node order, and maps the
// last result. It records the table reference each node carried.
func (f *ruleFake) executeGraph(ctx context.Context, s *Service, logicKey string, src *Source, input map[string]any) *SimulateLogicResponse {
	resp := &SimulateLogicResponse{Trace: map[string]any{"mode": "hybrid"}}
	if f.graphError != "" {
		resp.Error = f.graphError
		return resp
	}
	var zenOut map[string]any
	for _, node := range src.Graph.Nodes {
		if node.Type != decisionTableNodeType {
			continue
		}
		ref := node.Metadata["tableId"]
		f.graphRefs = append(f.graphRefs, ref)
		jdm, err := s.GraphTableJDM(ctx, ref)
		if err != nil {
			resp.Error = EvaluationError(err)
			return resp
		}
		zenOut, err = plogic.NewZen().Evaluate(jdm, EnrichLogicTableInput(logicKey, input))
		if err != nil {
			resp.Error = err.Error()
			return resp
		}
	}
	output, err := s.MapLogicOutput(ctx, logicKey, input, zenOut)
	if err != nil {
		resp.Error = EvaluationError(err)
		return resp
	}
	resp.Output = output
	return resp
}

// --- template resolution ---

// setTemplate installs the platform template of a logic key: the embedded
// default table and, for graph rules, an input → table → output graph.
func (f *ruleFake) setTemplate(logicKey string) {
	entry := workflowcatalog.EntryByKey(logicKey)
	if entry == nil {
		f.t.Fatalf("unknown logic key %q", logicKey)
	}
	bundle := &workflowbundle.Bundle{
		Key: logicKey, Representation: entry.Representation, Status: "published",
		Provenance: wftypes.TemplateProvenance{Source: wftypes.TemplateScopePlatform},
	}
	if jdm, ok := logicdefaults.PlatformDefaultTableJDM(logicKey); ok {
		bundle.Tables = []decisiontable.DecisionTable{{
			ID: decisiontable.PlatformDefaultTableID, LogicKey: logicKey, Name: "Platform default", Content: jdm,
		}}
	}
	if fakeUsesGraph(logicKey) {
		bundle.Graph = tableGraph(decisiontable.PlatformDefaultTableID)
	}
	f.templates[logicKey] = bundle
}

// tableGraph is logic-input → one decision-table node per table id → logic-output.
func tableGraph(tableIDs ...string) wftypes.WorkflowGraph {
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "in", Type: "logic-input"}}}
	previous := "in"
	for i, tableID := range tableIDs {
		id := fmt.Sprintf("table-%d", i+1)
		graph.Nodes = append(graph.Nodes, wftypes.Node{ID: id, Type: decisionTableNodeType, Metadata: map[string]string{"tableId": tableID}})
		graph.Edges = append(graph.Edges, wftypes.Edge{Source: previous, Target: id})
		previous = id
	}
	graph.Nodes = append(graph.Nodes, wftypes.Node{ID: "out", Type: "logic-output"})
	graph.Edges = append(graph.Edges, wftypes.Edge{Source: previous, Target: "out"})
	return graph
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func cloneBundle(t *testing.T, bundle *workflowbundle.Bundle) *workflowbundle.Bundle {
	t.Helper()
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	var out workflowbundle.Bundle
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return &out
}

func (f *ruleFake) inheritedBundle(_ context.Context, logicKey string) (*workflowbundle.Bundle, error) {
	template, ok := f.templates[logicKey]
	if !ok {
		return nil, errRuleNotFound
	}
	return cloneBundle(f.t, template), nil
}

func (f *ruleFake) draftBundle(ctx context.Context, logicKey string) (*workflowbundle.Bundle, error) {
	rule := f.rule(ctx, logicKey)
	if rule.graph == nil && len(rule.tables) == 0 {
		return f.inheritedBundle(ctx, logicKey)
	}
	entry := workflowcatalog.EntryOrCustomByKey(logicKey)
	bundle := &workflowbundle.Bundle{
		Key: logicKey, Representation: entry.Representation, Status: "draft",
		Provenance: wftypes.TemplateProvenance{Source: wftypes.TemplateScopeCompany, Customized: true},
	}
	if rule.graph != nil {
		bundle.Graph = rule.graph.Graph()
	}
	for _, table := range rule.tables {
		bundle.Tables = append(bundle.Tables, *table)
	}
	return cloneBundle(f.t, bundle), nil
}

// ensureCompanyOverride copies the template into the company draft, like the
// copy-on-write of the template service: tables get company ids and the graph
// nodes that named the template table name the copy.
func (f *ruleFake) ensureCompanyOverride(ctx context.Context, logicKey string) error {
	rule := f.rule(ctx, logicKey)
	if rule.graph != nil || len(rule.tables) > 0 {
		return nil
	}
	template, err := f.inheritedBundle(ctx, logicKey)
	if err != nil {
		return err
	}
	for _, table := range template.Tables {
		f.addDraftTable(ctx, logicKey, table.Name, table.Content)
	}
	if len(template.Graph.Nodes) > 0 {
		graph := template.Graph
		for i := range graph.Nodes {
			if graph.Nodes[i].Type == decisionTableNodeType && len(rule.tables) > 0 {
				graph.Nodes[i].Metadata["tableId"] = rule.tables[0].ID
			}
		}
		rule.graph = &wftypes.Workflow{ID: f.id("wf"), LogicKey: logicKey}
		rule.graph.ApplyGraph(graph)
	}
	return nil
}

// --- draft editing (what the HTTP layer does through the table service) ---

func (f *ruleFake) addDraftTable(ctx context.Context, logicKey, name string, content []byte) *decisiontable.DecisionTable {
	scope := tenant.FromContext(ctx)
	table := &decisiontable.DecisionTable{
		ID: f.id("tbl"), LogicKey: logicKey, Name: name, Content: content, DraftStatus: "draft",
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Version: 1,
	}
	rule := f.rule(ctx, logicKey)
	rule.tables = append(rule.tables, table)
	return table
}

func (f *ruleFake) editDraftTable(ctx context.Context, logicKey, tableID string, content []byte) {
	for _, table := range f.rule(ctx, logicKey).tables {
		if table.ID == tableID {
			table.Content = content
			table.DraftStatus = "draft"
			table.Version++
			return
		}
	}
	f.t.Fatalf("draft table %q not found", tableID)
}

func (f *ruleFake) setDraftGraph(ctx context.Context, logicKey string, graph wftypes.WorkflowGraph) {
	rule := f.rule(ctx, logicKey)
	if rule.graph == nil {
		rule.graph = &wftypes.Workflow{ID: f.id("wf"), LogicKey: logicKey}
	}
	rule.graph.ApplyGraph(graph)
}

// --- DraftStore ---

func (f *ruleFake) GetLogicWorkflow(ctx context.Context, logicKey string) (*wftypes.Workflow, error) {
	if graph := f.rule(ctx, logicKey).graph; graph != nil {
		return graph, nil
	}
	return nil, errRuleNotFound
}

func (f *ruleFake) UpsertLogicWorkflow(ctx context.Context, logicKey string, graph wftypes.WorkflowGraph, _ string) (*wftypes.Workflow, error) {
	f.setDraftGraph(ctx, logicKey, graph)
	return f.rule(ctx, logicKey).graph, nil
}

func (f *ruleFake) DeleteLogicWorkflow(ctx context.Context, logicKey string) error {
	rule := f.rule(ctx, logicKey)
	if rule.graph == nil {
		return errRuleNotFound
	}
	rule.graph = nil
	return nil
}

func (f *ruleFake) ListDecisionTables(ctx context.Context, logicKey string) ([]decisiontable.DecisionTable, error) {
	var out []decisiontable.DecisionTable
	for _, table := range f.rule(ctx, logicKey).tables {
		out = append(out, *table)
	}
	return out, nil
}

func (f *ruleFake) RestoreDecisionTable(ctx context.Context, dt *decisiontable.DecisionTable) error {
	rule := f.rule(ctx, dt.LogicKey)
	for _, table := range rule.tables {
		if table.ID == dt.ID {
			table.Name, table.Description, table.Content, table.DraftStatus = dt.Name, dt.Description, dt.Content, dt.DraftStatus
			table.Version++
			return nil
		}
	}
	restored := *dt
	if deleted, ok := rule.deleted[dt.ID]; ok {
		restored.Version = deleted.Version + 1
		delete(rule.deleted, dt.ID)
	}
	rule.tables = append(rule.tables, &restored)
	return nil
}

func (f *ruleFake) DeleteDecisionTable(ctx context.Context, id string) error {
	for _, rule := range f.drafts {
		for i, table := range rule.tables {
			if table.ID == id && table.CompanyID == tenant.FromContext(ctx).CompanyID {
				rule.deleted[id] = table
				rule.tables = append(rule.tables[:i], rule.tables[i+1:]...)
				return nil
			}
		}
	}
	return errRuleNotFound
}

func (f *ruleFake) MarkDecisionTablesPublished(ctx context.Context, revisionID string, contentByID map[string]json.RawMessage) error {
	for _, rule := range f.drafts {
		for _, table := range rule.tables {
			content, ok := contentByID[table.ID]
			if ok && table.CompanyID == tenant.FromContext(ctx).CompanyID && sameJSON(f.t, content, table.Content) {
				table.DraftStatus = "published"
				table.PublishedRevisionID = revisionID
			}
		}
	}
	return nil
}

func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var left, right bytes.Buffer
	if err := json.Compact(&left, a); err != nil {
		t.Fatal(err)
	}
	if err := json.Compact(&right, b); err != nil {
		t.Fatal(err)
	}
	return left.String() == right.String()
}

// --- RevisionStore ---

func (f *ruleFake) inScope(ctx context.Context, rev *coderevision.Revision) bool {
	scope := tenant.FromContext(ctx)
	return rev.TenantID == scope.TenantID && rev.CompanyID == scope.CompanyID
}

func (f *ruleFake) SubmitForApproval(ctx context.Context, resourceType, resourceID string, content any, summary string) (*coderevision.Revision, error) {
	number := 1
	for _, rev := range f.revisions {
		if !f.inScope(ctx, rev) || rev.ResourceID != resourceID {
			continue
		}
		if rev.Status == coderevision.StatusPendingApproval {
			return nil, apperr.Validation("a revision is already pending approval for this resource")
		}
		number++
	}
	raw, err := json.Marshal(content)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	now := time.Now()
	rev := &coderevision.Revision{
		ID: f.id("rev"), TenantID: scope.TenantID, CompanyID: scope.CompanyID, ScopeLevel: coderevision.ScopeCompany,
		ResourceType: resourceType, ResourceID: resourceID, RevisionNumber: number, Content: raw,
		ChangeSummary: summary, Status: coderevision.StatusPendingApproval,
		SubmittedByID: scope.UserID, SubmittedAt: &now, CreatedAt: now,
	}
	f.revisions = append(f.revisions, rev)
	return rev, nil
}

func (f *ruleFake) pending(ctx context.Context, revisionID string) (*coderevision.Revision, error) {
	rev, err := f.GetScoped(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.Status != coderevision.StatusPendingApproval {
		return nil, apperr.Validation("revision is not pending approval")
	}
	return rev, nil
}

func (f *ruleFake) publish(ctx context.Context, rev *coderevision.Revision) *coderevision.Revision {
	for _, other := range f.revisions {
		if other.TenantID == rev.TenantID && other.CompanyID == rev.CompanyID &&
			other.ResourceID == rev.ResourceID && other.Status == coderevision.StatusPublished {
			other.Status = coderevision.StatusSuperseded
		}
	}
	now := time.Now()
	rev.Status = coderevision.StatusPublished
	rev.ApprovedByID = tenant.FromContext(ctx).UserID
	rev.ApprovedAt = &now
	return rev
}

func (f *ruleFake) Approve(ctx context.Context, revisionID string) (*coderevision.Revision, error) {
	rev, err := f.pending(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.SubmittedByID == tenant.FromContext(ctx).UserID {
		return nil, apperr.Forbidden("approver must differ from submitter")
	}
	return f.publish(ctx, rev), nil
}

func (f *ruleFake) PublishOwn(ctx context.Context, revisionID string) (*coderevision.Revision, error) {
	if err := f.publishOwnErr; err != nil {
		f.publishOwnErr = nil
		return nil, err
	}
	rev, err := f.pending(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.SubmittedByID != tenant.FromContext(ctx).UserID {
		return nil, apperr.Forbidden("only the submitter can publish a revision without approval")
	}
	return f.publish(ctx, rev), nil
}

func (f *ruleFake) Reject(ctx context.Context, revisionID, reason string) (*coderevision.Revision, error) {
	rev, err := f.pending(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	rev.Status, rev.RejectionReason = coderevision.StatusRejected, reason
	return rev, nil
}

func (f *ruleFake) Withdraw(ctx context.Context, revisionID, reason string) (*coderevision.Revision, error) {
	f.withdrawals++
	return f.Reject(ctx, revisionID, reason)
}

func (f *ruleFake) RequestLiveRestore(ctx context.Context, sourceRevisionID, summary string) (*coderevision.Revision, error) {
	source, err := f.GetScoped(ctx, sourceRevisionID)
	if err != nil {
		return nil, err
	}
	return f.SubmitForApproval(ctx, source.ResourceType, source.ResourceID, source.Content, summary)
}

// GetScoped admits a revision of the caller's company and, like the real
// store, any revision for a super or setup admin.
func (f *ruleFake) GetScoped(ctx context.Context, id string) (*coderevision.Revision, error) {
	scope := tenant.FromContext(ctx)
	spansCompanies := scope.IsSuperAdmin() || scope.IsSetupAdmin()
	for _, rev := range f.revisions {
		if rev.ID == id && (spansCompanies || f.inScope(ctx, rev)) {
			return rev, nil
		}
	}
	return nil, apperr.NotFoundMsg("code revision not found")
}

func (f *ruleFake) List(ctx context.Context, _, resourceID string, _ int) ([]coderevision.Revision, error) {
	var out []coderevision.Revision
	for i := len(f.revisions) - 1; i >= 0; i-- {
		if rev := f.revisions[i]; f.inScope(ctx, rev) && rev.ResourceID == resourceID {
			out = append(out, *rev)
		}
	}
	return out, nil
}

func (f *ruleFake) ListPending(ctx context.Context, _ string, _ int) ([]coderevision.Revision, error) {
	var out []coderevision.Revision
	for _, rev := range f.revisions {
		if f.inScope(ctx, rev) && rev.Status == coderevision.StatusPendingApproval {
			out = append(out, *rev)
		}
	}
	return out, nil
}

func (f *ruleFake) PublishedRef(ctx context.Context, _, resourceID string) (coderevision.PublishedRef, bool, error) {
	for _, rev := range f.revisions {
		if f.inScope(ctx, rev) && rev.ResourceID == resourceID && rev.Status == coderevision.StatusPublished {
			return coderevision.PublishedRef{ID: rev.ID, RevisionNumber: rev.RevisionNumber}, true, nil
		}
	}
	return coderevision.PublishedRef{}, false, nil
}

func (f *ruleFake) ListPublishedRefs(ctx context.Context, _ string) (map[string]coderevision.PublishedRef, error) {
	refs := map[string]coderevision.PublishedRef{}
	for _, rev := range f.revisions {
		if f.inScope(ctx, rev) && rev.Status == coderevision.StatusPublished {
			refs[rev.ResourceID] = coderevision.PublishedRef{ID: rev.ID, RevisionNumber: rev.RevisionNumber}
		}
	}
	return refs, nil
}

func (f *ruleFake) PendingRevisionID(ctx context.Context, _, resourceID string) (string, error) {
	for _, rev := range f.revisions {
		if f.inScope(ctx, rev) && rev.ResourceID == resourceID && rev.Status == coderevision.StatusPendingApproval {
			return rev.ID, nil
		}
	}
	return "", nil
}

func (f *ruleFake) FindPublishedContaining(ctx context.Context, _ string, fragment json.RawMessage) (coderevision.PublishedRef, bool, error) {
	var want struct {
		Tables []struct {
			ID string `json:"id"`
		} `json:"tables"`
	}
	if err := json.Unmarshal(fragment, &want); err != nil || len(want.Tables) != 1 {
		return coderevision.PublishedRef{}, false, fmt.Errorf("rule fake: unsupported fragment %s", fragment)
	}
	for _, rev := range f.revisions {
		if !f.inScope(ctx, rev) || rev.Status != coderevision.StatusPublished {
			continue
		}
		var content workflowbundle.RevisionContent
		if err := json.Unmarshal(rev.Content, &content); err != nil {
			return coderevision.PublishedRef{}, false, err
		}
		for _, table := range content.Tables {
			if table.ID == want.Tables[0].ID {
				return coderevision.PublishedRef{ID: rev.ID, RevisionNumber: rev.RevisionNumber}, true, nil
			}
		}
	}
	return coderevision.PublishedRef{}, false, nil
}

func (f *ruleFake) LockResource(context.Context, string, string) error { return nil }

func (f *ruleFake) Retire(ctx context.Context, _, resourceID string, _ coderevision.RetireOptions) (coderevision.Retirement, error) {
	var done coderevision.Retirement
	for _, rev := range f.revisions {
		if !f.inScope(ctx, rev) || rev.ResourceID != resourceID {
			continue
		}
		switch rev.Status {
		case coderevision.StatusPublished:
			rev.Status, done.Published = coderevision.StatusSuperseded, true
		case coderevision.StatusPendingApproval:
			rev.Status, done.Pending = coderevision.StatusRejected, true
		}
	}
	return done, nil
}

func (f *ruleFake) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

// retirePublished is what a reset to the inherited template does to revisions.
func (f *ruleFake) retirePublished(ctx context.Context, logicKey string) {
	for _, rev := range f.revisions {
		if f.inScope(ctx, rev) && rev.ResourceID == logicKey && rev.Status == coderevision.StatusPublished {
			rev.Status = coderevision.StatusSuperseded
		}
	}
}

// auditRepo is the Repository of the fake: draft table reads and the execution
// audit. The process-run methods are not used by these tests.
type auditRepo struct {
	Repository
	fake *ruleFake
}

func (r auditRepo) GetDecisionTableJDM(ctx context.Context, id string) ([]byte, error) {
	for _, rule := range r.fake.drafts {
		for _, table := range rule.tables {
			if table.ID == id && table.CompanyID == tenant.FromContext(ctx).CompanyID {
				return table.Content, nil
			}
		}
	}
	return nil, errRuleNotFound
}

func (r auditRepo) CreateLogicExecution(_ context.Context, ex *LogicExecution) error {
	r.fake.audits = append(r.fake.audits, ex)
	return nil
}

// --- JDM builders ---

type jdmRule struct {
	// when maps an input field to its condition; a missing field matches anything.
	when map[string]string
	// then maps an output field to its expression.
	then map[string]string
}

// decisionJDM builds a one-table JDM document.
func decisionJDM(t *testing.T, hitPolicy string, inputs, outputs []string, rules ...jdmRule) []byte {
	t.Helper()
	columns := func(prefix string, fields []string) []map[string]any {
		out := make([]map[string]any, len(fields))
		for i, field := range fields {
			out[i] = map[string]any{"id": prefix + field, "field": field, "name": field, "type": "expression"}
		}
		return out
	}
	rows := make([]map[string]any, len(rules))
	for i, rule := range rules {
		row := map[string]any{"_id": fmt.Sprintf("rule-%d", i+1)}
		for _, field := range inputs {
			row["in_"+field] = rule.when[field]
		}
		for _, field := range outputs {
			row["out_"+field] = rule.then[field]
		}
		rows[i] = row
	}
	doc := map[string]any{
		"nodes": []map[string]any{
			{"id": "input", "type": "inputNode", "name": "Request", "position": map[string]int{"x": 0, "y": 0}},
			{"id": "table", "type": "decisionTableNode", "name": "Rules", "position": map[string]int{"x": 200, "y": 0},
				"content": map[string]any{
					"hitPolicy": hitPolicy, "inputs": columns("in_", inputs), "outputs": columns("out_", outputs), "rules": rows,
				}},
			{"id": "output", "type": "outputNode", "name": "Response", "position": map[string]int{"x": 400, "y": 0}},
		},
		"edges": []map[string]any{
			{"id": "e1", "type": "edge", "sourceId": "input", "targetId": "table"},
			{"id": "e2", "type": "edge", "sourceId": "table", "targetId": "output"},
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// constantJDM is a table whose single catch-all row returns the given outputs.
func constantJDM(t *testing.T, then map[string]string) []byte {
	t.Helper()
	outputs := make([]string, 0, len(then))
	for field := range then {
		outputs = append(outputs, field)
	}
	sort.Strings(outputs)
	return decisionJDM(t, "first", []string{"any_input"}, outputs, jdmRule{then: then})
}
