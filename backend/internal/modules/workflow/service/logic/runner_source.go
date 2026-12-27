package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	decisionTableNodeType = "decision-table"
	// tableIDInput is the input a decision-table node reads its table
	// reference from when it executes.
	tableIDInput = "tableId"
)

// Source is the definition one evaluation of a logic key runs.
//
// Production (requirePublished) runs the company's published revision, an
// immutable snapshot, or the inherited tenant/platform template when the
// company never published. Simulate runs the company draft. The draft rows are
// never read for production.
type Source struct {
	// Graph is the rule's graph. Its decision-table nodes carry resolved
	// table references (see GraphTableJDM), so the graph can be executed later,
	// or by another worker, against exactly the tables it was resolved with.
	Graph wftypes.WorkflowGraph
	// Tables are the rule's decision tables; Tables[0] is the rule's own
	// table, evaluated by table-only rules.
	Tables []workflowbundle.RevisionTable
	// Tier is where the definition comes from: company, tenant or platform.
	Tier string
	// RevisionID is the published company revision; empty for drafts and
	// inherited templates.
	RevisionID string
	// RevisionNumber is that revision's number.
	RevisionNumber int
	// WorkflowID is the company's logic workflow row, when it has one.
	WorkflowID string
	// Draft marks the company draft (simulate).
	Draft bool
}

// Resolved table references: what a decision-table node of a logic graph
// carries at execution time. ResolveSource writes them and only the loader of
// logic-graph runs (GraphTableJDM) reads them. Stored graphs and automation
// workflows name a table by its plain id: a stored graph whose node carries a
// resolved form is refused (bindTableRefs), and so is an automation workflow
// node that names one (WorkflowTableJDM). A run is served only the references
// its own source bound: an evaluation through BoundTables, a process run
// through its snapshot (pinnedTableLoader).
const (
	// draftTableRef names a company draft row (simulate).
	draftTableRef = "draft:"
	// publishedTableRef names a table inside a logic revision: rev:<revision>/<table>.
	publishedTableRef = "rev:"
	// inheritedTableRef names the tenant/platform template table of a logic key.
	inheritedTableRef = "tpl:"
)

func isResolvedTableRef(ref string) bool {
	return strings.HasPrefix(ref, draftTableRef) ||
		strings.HasPrefix(ref, publishedTableRef) ||
		strings.HasPrefix(ref, inheritedTableRef)
}

// ResolveSource returns what an evaluation of logicKey runs.
//
// The production source of a key is read once per business operation
// (rulecache) and, when cross-request caching is enabled, reused across
// requests for a short TTL with immediate invalidation on publish/restore.
// Drafts are always read fresh.
func (s *Service) ResolveSource(ctx context.Context, logicKey string, requirePublished bool) (*Source, error) {
	if s.hooks.CatalogEntryByKey(logicKey) == nil {
		return nil, s.hooks.ErrNotFound()
	}
	if !requirePublished {
		return s.draftSource(ctx, logicKey)
	}
	src, err := rulecache.Load(ctx, cachedSourceKind, logicKey, func() (*Source, error) {
		return s.sourceCache.getOrLoadSource(ctx, logicKey, func() (*Source, error) {
			return s.productionSource(ctx, logicKey)
		})
	})
	if err != nil {
		return nil, err
	}
	// The remembered source is shared by every evaluation of the operation;
	// each one gets its own graph to run (an execution writes node inputs).
	own := *src
	own.Graph = cloneGraph(src.Graph)
	return &own, nil
}

// What the runner remembers per operation, tenant and company (rulecache).
const (
	cachedSourceKind       = "logic.source"
	cachedInheritedJDMKind = "logic.inherited_table"
	cachedPublishedJDMKind = "logic.published_table"
)

// productionSource is the company's published revision, or the inherited
// tenant/platform template when the company never published.
func (s *Service) productionSource(ctx context.Context, logicKey string) (*Source, error) {
	src, ok, err := s.publishedSource(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	if ok {
		return src, nil
	}
	return s.inheritedSource(ctx, logicKey)
}

func (s *Service) publishedSource(ctx context.Context, logicKey string) (*Source, bool, error) {
	ref, ok, err := s.hooks.Revisions.PublishedRef(ctx, coderevision.ResourceLogic, logicKey)
	if err != nil || !ok {
		return nil, false, err
	}
	snap, err := s.snapshot(ctx, ref.ID)
	if err != nil {
		return nil, false, err
	}
	src := &Source{
		Graph:          cloneGraph(snap.content.Graph),
		Tables:         snap.content.Tables,
		Tier:           wftypes.TemplateScopeCompany,
		RevisionID:     ref.ID,
		RevisionNumber: ref.RevisionNumber,
		WorkflowID:     snap.workflowID,
	}
	if err := src.bindTableRefs(logicKey); err != nil {
		return nil, false, err
	}
	return src, true, nil
}

func (s *Service) inheritedSource(ctx context.Context, logicKey string) (*Source, error) {
	bundle, err := s.hooks.InheritedBundle(ctx, logicKey)
	if errors.Is(err, s.hooks.ErrNotFound()) {
		return nil, notPublished(logicKey)
	}
	if err != nil {
		return nil, err
	}
	src := sourceFromBundle(bundle)
	if len(src.Graph.Nodes) == 0 && len(src.Tables) == 0 {
		return nil, notPublished(logicKey)
	}
	if err := src.bindTableRefs(logicKey); err != nil {
		return nil, err
	}
	return src, nil
}

func (s *Service) draftSource(ctx context.Context, logicKey string) (*Source, error) {
	bundle, err := s.hooks.DraftBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	src := sourceFromBundle(bundle)
	src.Draft = true
	if src.Tier == wftypes.TemplateScopeCompany {
		wf, err := s.hooks.Drafts.GetLogicWorkflow(ctx, logicKey)
		switch {
		case err == nil:
			src.WorkflowID = wf.ID
		case !errors.Is(err, s.hooks.ErrNotFound()):
			return nil, err
		}
	}
	if err := src.bindTableRefs(logicKey); err != nil {
		return nil, err
	}
	return src, nil
}

// ErrNotPublished says that a rule has nothing live to run: it was never
// published, or was turned off a moment ago.
var ErrNotPublished = errors.New("logic is not published")

func notPublished(logicKey string) error {
	conflict := apperr.Conflict(fmt.Sprintf("logic %q is not published", logicKey))
	conflict.Err = ErrNotPublished
	return conflict
}

func sourceFromBundle(bundle *workflowbundle.Bundle) *Source {
	src := &Source{Graph: cloneGraph(bundle.Graph), Tier: bundle.Provenance.Source}
	for _, table := range bundle.Tables {
		src.Tables = append(src.Tables, workflowbundle.RevisionTable{
			ID: table.ID, Name: table.Name, Description: table.Description, Content: table.Content,
		})
	}
	return src
}

// cloneGraph copies the parts of a graph an execution writes to (node inputs
// and metadata), so a cached snapshot is never modified.
func cloneGraph(graph wftypes.WorkflowGraph) wftypes.WorkflowGraph {
	nodes := make([]wftypes.Node, len(graph.Nodes))
	for i, node := range graph.Nodes {
		if node.Metadata != nil {
			metadata := make(map[string]string, len(node.Metadata))
			for key, value := range node.Metadata {
				metadata[key] = value
			}
			node.Metadata = metadata
		}
		node.Inputs = append([]wftypes.Parameter(nil), node.Inputs...)
		nodes[i] = node
	}
	graph.Nodes = nodes
	return graph
}

// bindTableRefs replaces the table id of every decision-table node with the
// reference of the table this source evaluates for it. A node names its table
// by id; a node that names no stored table (empty or a template id such as
// "platform-default") means the rule's own table. A stored node never carries
// a resolved reference: one that does was written by a user to reach a table
// the source does not give it, and the source is refused. So is a graph that
// feeds a node its table over an edge (CheckTableInputs), which would replace
// the reference bound here when the node runs.
func (src *Source) bindTableRefs(logicKey string) error {
	if err := CheckTableInputs(src.Graph); err != nil {
		return apperr.Validation(fmt.Sprintf("logic %q: %s", logicKey, err))
	}
	for i := range src.Graph.Nodes {
		node := &src.Graph.Nodes[i]
		if node.Type != decisionTableNodeType {
			continue
		}
		stored := strings.TrimSpace(node.Metadata["tableId"])
		if isResolvedTableRef(stored) {
			return apperr.Validation(fmt.Sprintf("decision-table node %q of logic %q names %q, which is not a table id", node.ID, logicKey, stored))
		}
		if node.Metadata == nil {
			node.Metadata = map[string]string{}
		}
		node.Metadata["tableId"] = src.tableRef(logicKey, src.nodeTableID(stored))
	}
	return nil
}

// CheckTableInputs refuses a logic graph in which an edge delivers the table
// reference of a decision-table node. The table such a node evaluates is the
// one its settings name, which the source that runs the graph binds to a
// table of its own (bindTableRefs). A value arriving over an edge replaces a
// node's input when it executes, so the node would evaluate whatever the step
// before it produced instead: the draft row of a published rule, for one.
func CheckTableInputs(graph wftypes.WorkflowGraph) error {
	for _, edge := range graph.Edges {
		if edge.TargetInput != tableIDInput {
			continue
		}
		for _, node := range graph.Nodes {
			if node.ID == edge.Target && node.Type == decisionTableNodeType {
				return fmt.Errorf(
					"decision-table node %q has a connection from node %q into its %s input; the node evaluates the table named in its settings, so remove the connection",
					node.ID, edge.Source, tableIDInput,
				)
			}
		}
	}
	return nil
}

func (src *Source) nodeTableID(nodeRef string) string {
	if !decisiontable.IsSyntheticTableID(nodeRef) || len(src.Tables) == 0 {
		return nodeRef
	}
	return src.Tables[0].ID
}

func (src *Source) tableRef(logicKey, tableID string) string {
	switch {
	case decisiontable.IsSyntheticTableID(tableID):
		return inheritedTableRef + logicKey
	case src.RevisionID != "":
		return publishedTableRef + src.RevisionID + "/" + tableID
	case src.Draft:
		return draftTableRef + tableID
	default:
		return tableID
	}
}

// table returns the source table with the given id.
func (src *Source) table(tableID string) (workflowbundle.RevisionTable, bool) {
	for _, table := range src.Tables {
		if table.ID == tableID {
			return table, true
		}
	}
	return workflowbundle.RevisionTable{}, false
}

// GraphTableJDM loads the JDM document a decision-table node of a logic graph
// evaluates. It serves logic-graph runs only (rule evaluation and process
// runs), whose nodes carry the reference ResolveSource bound: a draft row, a
// table inside one revision, or the inherited template table. A node of an
// inherited graph that names a stored table gets that table's published copy.
func (s *Service) GraphTableJDM(ctx context.Context, ref string) ([]byte, error) {
	ref = strings.TrimSpace(ref)
	switch {
	case strings.HasPrefix(ref, draftTableRef):
		return s.repo.GetDecisionTableJDM(ctx, strings.TrimPrefix(ref, draftTableRef))
	case strings.HasPrefix(ref, publishedTableRef):
		revisionID, tableID, _ := strings.Cut(strings.TrimPrefix(ref, publishedTableRef), "/")
		return s.snapshotTableJDM(ctx, revisionID, tableID)
	case strings.HasPrefix(ref, inheritedTableRef):
		return s.inheritedTableJDM(ctx, strings.TrimPrefix(ref, inheritedTableRef))
	default:
		return s.WorkflowTableJDM(ctx, ref)
	}
}

// WorkflowTableJDM loads the JDM document a decision-table node of an
// automation workflow evaluates. The node names a stored table by id and gets
// that table's published copy; it fails when the table's rule was never
// published. The table id of such a node is user input, so the resolved
// references of logic graphs are refused here: honouring "draft:<id>" would
// run a table in production that was never validated, approved or published.
func (s *Service) WorkflowTableJDM(ctx context.Context, tableID string) ([]byte, error) {
	tableID = strings.TrimSpace(tableID)
	switch {
	case isResolvedTableRef(tableID):
		return nil, apperr.Validation(fmt.Sprintf("decision table %q is not a table id", tableID))
	case decisiontable.IsSyntheticTableID(tableID):
		return nil, apperr.Validation(fmt.Sprintf("decision table %q is a template placeholder, not a stored table", tableID))
	default:
		return s.publishedTableJDM(ctx, tableID)
	}
}

// WorkflowTableJDMForTest loads a decision table for a workflow test run: it
// prefers the published snapshot so test runs match production, and falls back
// to the company's draft table when the rule has not been published yet.
// Resolved references and synthetic placeholders are still rejected.
func (s *Service) WorkflowTableJDMForTest(ctx context.Context, tableID string) ([]byte, string, error) {
	tableID = strings.TrimSpace(tableID)
	switch {
	case isResolvedTableRef(tableID):
		return nil, "", apperr.Validation(fmt.Sprintf("decision table %q is not a table id", tableID))
	case decisiontable.IsSyntheticTableID(tableID):
		return nil, "", apperr.Validation(fmt.Sprintf("decision table %q is a template placeholder, not a stored table", tableID))
	}
	jdm, err := s.publishedTableJDM(ctx, tableID)
	if err == nil {
		return jdm, "published", nil
	}
	if !apperr.IsConflict(err) {
		return nil, "", err
	}
	draftJDM, draftErr := s.repo.GetDecisionTableJDM(ctx, tableID)
	if draftErr != nil {
		return nil, "", err
	}
	return draftJDM, "draft", nil
}

func (s *Service) snapshotTableJDM(ctx context.Context, revisionID, tableID string) ([]byte, error) {
	snap, err := s.snapshot(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	for _, table := range snap.content.Tables {
		if table.ID == tableID {
			return decisiontable.MarshalDecisionTableContent(table.Content)
		}
	}
	return nil, apperr.NotFoundMsg(fmt.Sprintf("decision table %q is not part of the published rule", tableID))
}

func (s *Service) inheritedTableJDM(ctx context.Context, logicKey string) ([]byte, error) {
	return rulecache.Load(ctx, cachedInheritedJDMKind, logicKey, func() ([]byte, error) {
		return s.sourceCache.getOrLoadInheritedTable(ctx, logicKey, func() ([]byte, error) {
			bundle, err := s.hooks.InheritedBundle(ctx, logicKey)
			if err != nil {
				return nil, err
			}
			if len(bundle.Tables) == 0 {
				return nil, apperr.NotFoundMsg(fmt.Sprintf("logic %q has no template decision table", logicKey))
			}
			return decisiontable.MarshalDecisionTableContent(bundle.Tables[0].Content)
		})
	})
}

func (s *Service) publishedTableJDM(ctx context.Context, tableID string) ([]byte, error) {
	return rulecache.Load(ctx, cachedPublishedJDMKind, tableID, func() ([]byte, error) {
		return s.sourceCache.getOrLoadPublishedTable(ctx, tableID, func() ([]byte, error) {
			fragment, err := json.Marshal(map[string]any{"tables": []map[string]string{{"id": tableID}}})
			if err != nil {
				return nil, fmt.Errorf("encode table lookup: %w", err)
			}
			ref, ok, err := s.hooks.Revisions.FindPublishedContaining(ctx, coderevision.ResourceLogic, fragment)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, apperr.Conflict(fmt.Sprintf("decision table %q is not published; publish its logic rule to use it in workflows", tableID))
			}
			return s.snapshotTableJDM(ctx, ref.ID, tableID)
		})
	})
}

// snapshot returns the content of a logic revision that is or was live for
// the caller's company. Revision content never changes, so it is cached by id.
func (s *Service) snapshot(ctx context.Context, revisionID string) (*snapshot, error) {
	scope := tenant.FromContext(ctx)
	if snap, ok := s.snapshots.get(revisionID); ok && snap.tenantID == scope.TenantID && snap.companyID == scope.CompanyID {
		return snap, nil
	}
	rev, err := s.hooks.Revisions.GetScoped(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.ResourceType != coderevision.ResourceLogic {
		return nil, apperr.NotFoundMsg("code revision not found")
	}
	if rev.Status != coderevision.StatusPublished && rev.Status != coderevision.StatusSuperseded {
		return nil, apperr.Conflict("revision was never published")
	}
	snap := &snapshot{tenantID: rev.TenantID, companyID: rev.CompanyID}
	if err := json.Unmarshal(rev.Content, &snap.content); err != nil {
		return nil, fmt.Errorf("unmarshal logic revision %s: %w", rev.ID, err)
	}
	wf, err := s.hooks.Drafts.GetLogicWorkflow(ctx, rev.ResourceID)
	switch {
	case err == nil:
		snap.workflowID = wf.ID
	case !errors.Is(err, s.hooks.ErrNotFound()):
		return nil, err
	}
	s.snapshots.put(revisionID, snap)
	return snap, nil
}
