package workflow

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/changenotify"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// NewDecisionTableService forwards to the extracted decision-table service constructor.
func NewDecisionTableService(repo decisiontable.Repository) *decisiontable.Service {
	return decisiontable.NewService(repo, decisiontable.Rules{
		Exists:    func(logicKey string) bool { return LogicCatalogOrCustomEntry(logicKey) != nil },
		TableOnly: func(logicKey string) bool { return !catalogUsesGraph(logicKey) },
		Enrich:    logicsvc.EnrichLogicTableInput,
	}, errNotFound)
}

func (s *Service) decisionTableSvc() *decisiontable.Service {
	s.decisionSvcOnce.Do(func() {
		s.decisionSvcCache = NewDecisionTableService(s.repo)
	})
	return s.decisionSvcCache
}

func (r *Repository) decisionTableStore() *decisiontable.Store {
	return decisiontable.NewStore(r.pool)
}

// MarshalDecisionTableContent ensures content is valid JSON bytes.
func MarshalDecisionTableContent(content json.RawMessage) ([]byte, error) {
	return decisiontable.MarshalDecisionTableContent(content)
}

func validateDecisionTableJDM(content []byte) error {
	return decisiontable.ValidateJDM(content)
}

func (r *Repository) ListDecisionTables(ctx context.Context, logicKey string) ([]decisiontable.DecisionTable, error) {
	return r.decisionTableStore().ListDecisionTables(ctx, logicKey)
}

func (r *Repository) ListAllDecisionTables(ctx context.Context, tenantID, companyID string) ([]decisiontable.DecisionTable, error) {
	return r.decisionTableStore().ListAllDecisionTables(ctx, tenantID, companyID)
}

func (r *Repository) ListAllDecisionTablesWithContent(ctx context.Context, tenantID, companyID string) ([]decisiontable.DecisionTable, error) {
	return r.decisionTableStore().ListAllDecisionTablesWithContent(ctx, tenantID, companyID)
}

func (r *Repository) GetDecisionTable(ctx context.Context, id string) (*decisiontable.DecisionTable, error) {
	return r.decisionTableStore().GetDecisionTable(ctx, id)
}

func (r *Repository) GetDecisionTableJDM(ctx context.Context, id string) ([]byte, error) {
	return r.decisionTableStore().GetDecisionTableJDM(ctx, id)
}

func (r *Repository) CreateDecisionTable(ctx context.Context, dt *decisiontable.DecisionTable) error {
	return r.decisionTableStore().CreateDecisionTable(ctx, dt)
}

func (r *Repository) CreateSoleDecisionTable(ctx context.Context, dt *decisiontable.DecisionTable) error {
	return r.decisionTableStore().CreateSoleDecisionTable(ctx, dt)
}

func (r *Repository) UpdateDecisionTable(ctx context.Context, dt *decisiontable.DecisionTable) error {
	return r.decisionTableStore().UpdateDecisionTable(ctx, dt)
}

func (r *Repository) UpdateDecisionTableIfVersion(ctx context.Context, dt *decisiontable.DecisionTable, baseVersion int64) error {
	return r.decisionTableStore().UpdateDecisionTableIfVersion(ctx, dt, baseVersion)
}

func (r *Repository) RestoreDecisionTable(ctx context.Context, dt *decisiontable.DecisionTable) error {
	return r.decisionTableStore().RestoreDecisionTable(ctx, dt)
}

func (r *Repository) MarkDecisionTablesPublished(ctx context.Context, revisionID string, contentByID map[string]json.RawMessage) error {
	return r.decisionTableStore().MarkDecisionTablesPublished(ctx, revisionID, contentByID)
}

func (r *Repository) DeleteDecisionTable(ctx context.Context, id string) error {
	return r.decisionTableStore().DeleteDecisionTable(ctx, id)
}

func (s *Service) ListDecisionTables(ctx context.Context, logicKey string) ([]decisiontable.DecisionTable, error) {
	return s.decisionTableSvc().ListDecisionTables(ctx, logicKey)
}

// ListAllCompanyDecisionTables lists every stored decision table in the
// company (both standalone custom tables and customized ERP rule tables) with
// publication state and extracted input/output columns for workflow pickers.
func (s *Service) ListAllCompanyDecisionTables(ctx context.Context) ([]decisiontable.CompanyDecisionTableSummary, error) {
	scope := tenant.FromContext(ctx)
	if scope.CompanyID == "" {
		return []decisiontable.CompanyDecisionTableSummary{}, nil
	}
	tables, err := s.repo.ListAllDecisionTablesWithContent(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	publishedByTableID, err := s.logic.PublishedTableIDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]decisiontable.CompanyDecisionTableSummary, 0, len(tables))
	for _, dt := range tables {
		pubRevID, published := publishedByTableID[dt.ID]
		hasUnpublished := !published || dt.DraftStatus != "published" || (dt.PublishedRevisionID != "" && dt.PublishedRevisionID != pubRevID)
		inputs, outputs := workflowcatalog.ExtractJDMColumns(dt.Content)
		entry := LogicCatalogOrCustomEntry(dt.LogicKey)
		name, when := dt.Name, ""
		if entry.StandsBeforeAChange() {
			when = entry.Hook.When
		}
		if name == "" {
			if entry != nil {
				name = entry.Title
			} else {
				name = dt.LogicKey
			}
		}
		out = append(out, decisiontable.CompanyDecisionTableSummary{
			ID:                    dt.ID,
			LogicKey:              dt.LogicKey,
			Name:                  name,
			Description:           dt.Description,
			DraftStatus:           dt.DraftStatus,
			Published:             published,
			HasUnpublishedChanges: hasUnpublished,
			IsCustom:              IsCustomLogicKey(dt.LogicKey),
			When:                  when,
			PublishedRevisionID:   pubRevID,
			Version:               dt.Version,
			Inputs:                inputs,
			Outputs:               outputs,
			UpdatedAt:             dt.UpdatedAt,
		})
	}
	return out, nil
}

func (s *Service) GetDecisionTable(ctx context.Context, id string) (*decisiontable.DecisionTable, error) {
	return s.decisionTableSvc().GetDecisionTable(ctx, id)
}

func (s *Service) notifyDecisionTableChange(ctx context.Context, id string) {
	scope := tenant.FromContext(ctx)
	changenotify.Publish(ctx, s.repoPool(), changenotify.Event{
		Kind:      changenotify.KindDecisionTable,
		TenantID:  scope.TenantID,
		CompanyID: scope.CompanyID,
		ID:        id,
	})
}

// CreateDecisionTable adds a draft table to a rule. A rule that runs a graph
// gets its company draft first (the inherited graph and tables): a table
// added to a rule the company never edited would otherwise be its whole
// draft, tables without steps, which cannot be published.
func (s *Service) CreateDecisionTable(ctx context.Context, logicKey string, req decisiontable.UpsertDecisionTableRequest) (*decisiontable.DecisionTable, error) {
	if LogicCatalogOrCustomEntry(logicKey) == nil || !catalogUsesGraph(logicKey) {
		created, err := s.decisionTableSvc().CreateDecisionTable(ctx, logicKey, req)
		if err == nil && created != nil {
			s.notifyDecisionTableChange(ctx, created.ID)
		}
		return created, err
	}
	var created *decisiontable.DecisionTable
	err := s.writeLogicDraft(ctx, logicKey, func(txCtx context.Context, materialized bool) error {
		tables := s.decisionTableSvc()
		if materialized {
			// The company's version was made a moment ago with the inherited
			// table, which its steps read. The company's own table takes its
			// place: beside it, no step would read it.
			inherited, err := tables.ListDecisionTables(txCtx, logicKey)
			if err != nil {
				return err
			}
			if len(inherited) == 1 {
				created, err = tables.UpdateDecisionTable(txCtx, inherited[0].ID, req)
				return err
			}
		}
		var err error
		created, err = tables.CreateDecisionTable(txCtx, logicKey, req)
		return err
	})
	if err == nil && created != nil {
		s.notifyDecisionTableChange(ctx, created.ID)
	}
	return created, err
}

// UpdateDecisionTable and DeleteDecisionTable change a rule's draft, so they
// take the rule's lock like every other writer of it (a graph save, a
// template install, a restore): two of them at once must not interleave.
func (s *Service) UpdateDecisionTable(ctx context.Context, id string, req decisiontable.UpsertDecisionTableRequest) (*decisiontable.DecisionTable, error) {
	var updated *decisiontable.DecisionTable
	err := s.withRuleOfTableLocked(ctx, id, func(txCtx context.Context, _ string) error {
		var err error
		updated, err = s.decisionTableSvc().UpdateDecisionTable(txCtx, id, req)
		return err
	})
	if err == nil && updated != nil {
		s.notifyDecisionTableChange(ctx, updated.ID)
	}
	return updated, err
}

func (s *Service) DeleteDecisionTable(ctx context.Context, id string) error {
	err := s.withRuleOfTableLocked(ctx, id, func(txCtx context.Context, logicKey string) error {
		if err := s.decisionTableSvc().DeleteDecisionTable(txCtx, id); err != nil {
			return err
		}
		return s.releaseStepsOfTable(txCtx, logicKey, id)
	})
	if err == nil {
		s.notifyDecisionTableChange(ctx, id)
	}
	return err
}

// releaseStepsOfTable lets the steps of a rule's draft that name a deleted
// table read the rule's own table instead: the one it has left, else the one it
// inherits.
func (s *Service) releaseStepsOfTable(ctx context.Context, logicKey, tableID string) error {
	if !catalogUsesGraph(logicKey) {
		return nil
	}
	draft, err := s.companyLogicWorkflow(ctx, logicKey)
	if err != nil || draft == nil {
		return err
	}
	graph, released := draft.Graph(), false
	graph.Nodes = slices.Clone(graph.Nodes)
	for i, node := range graph.Nodes {
		if node.Type != "decision-table" || strings.TrimSpace(node.Metadata["tableId"]) != tableID {
			continue
		}
		metadata := maps.Clone(node.Metadata)
		metadata["tableId"] = decisiontable.PlatformDefaultTableID
		graph.Nodes[i].Metadata, released = metadata, true
	}
	if !released {
		return nil
	}
	_, err = s.repo.UpsertLogicWorkflow(ctx, logicKey, graph, draft.Name)
	return err
}

// withRuleOfTableLocked runs write in a transaction that holds the lock of the
// rule the table belongs to, and hands it that rule's key.
func (s *Service) withRuleOfTableLocked(ctx context.Context, tableID string, write func(txCtx context.Context, logicKey string) error) error {
	table, err := s.decisionTableSvc().GetDecisionTable(ctx, tableID)
	if err != nil {
		return err
	}
	return s.revs.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.revs.LockResource(txCtx, coderevision.ResourceLogic, table.LogicKey); err != nil {
			return err
		}
		return write(txCtx, table.LogicKey)
	})
}

func (s *Service) EvaluateDecisionTable(ctx context.Context, id string, input map[string]any) (*decisiontable.EvaluateDecisionTableResponse, error) {
	return s.decisionTableSvc().EvaluateDecisionTable(ctx, id, input, s)
}

// DecisionTableJDM implements nodes.DecisionTableLoader for automation
// workflows: a decision-table node names a stored table by id and evaluates
// that table's published copy. Logic-graph runs use logicGraphTables instead.
// EvaluateDecisionDraft evaluates a decision document for logicKey that is
// not stored, with its trace.
func (s *Service) EvaluateDecisionDraft(ctx context.Context, logicKey string, content []byte, input map[string]any) (*decisiontable.EvaluateDecisionTableResponse, error) {
	return s.decisionTableSvc().EvaluateDecisionDraft(ctx, logicKey, content, input, s)
}

func (s *Service) DecisionTableJDM(ctx context.Context, tableID string) ([]byte, error) {
	return s.logic.WorkflowTableJDM(ctx, tableID)
}

func (s *Service) DecisionTableJDMForTest(ctx context.Context, tableID string) ([]byte, string, error) {
	return s.logic.WorkflowTableJDMForTest(ctx, tableID)
}

func (s *Service) ValidateLogicInput(logicKey string, input map[string]any) error {
	entry := LogicCatalogEntryByKey(logicKey)
	if entry == nil || len(entry.InputSchema) == 0 {
		return nil
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	return logic.ValidateJSONSchema(entry.InputSchema, raw)
}

func (s *Service) ValidateLogicOutput(logicKey string, output map[string]any) error {
	entry := LogicCatalogEntryByKey(logicKey)
	if entry == nil || len(entry.OutputSchema) == 0 {
		return nil
	}
	raw, err := json.Marshal(output)
	if err != nil {
		return err
	}
	return logic.ValidateJSONSchema(entry.OutputSchema, raw)
}
