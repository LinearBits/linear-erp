package workflow

import (
	"context"
	"encoding/json"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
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
		if entry != nil && entry.Hook != nil {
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

// CreateDecisionTable adds a draft table to a rule. A rule that runs a graph
// gets its company draft first (the inherited graph and tables): a table
// added to a rule the company never edited would otherwise be its whole
// draft, tables without steps, which cannot be published.
func (s *Service) CreateDecisionTable(ctx context.Context, logicKey string, req decisiontable.UpsertDecisionTableRequest) (*decisiontable.DecisionTable, error) {
	if LogicCatalogOrCustomEntry(logicKey) == nil || !catalogUsesGraph(logicKey) {
		return s.decisionTableSvc().CreateDecisionTable(ctx, logicKey, req)
	}
	var created *decisiontable.DecisionTable
	err := s.writeLogicDraft(ctx, logicKey, func(txCtx context.Context, _ bool) error {
		var err error
		created, err = s.decisionTableSvc().CreateDecisionTable(txCtx, logicKey, req)
		return err
	})
	return created, err
}

// UpdateDecisionTable and DeleteDecisionTable change a rule's draft, so they
// take the rule's lock like every other writer of it (a graph save, a
// template install, a restore): two of them at once must not interleave.
func (s *Service) UpdateDecisionTable(ctx context.Context, id string, req decisiontable.UpsertDecisionTableRequest) (*decisiontable.DecisionTable, error) {
	var updated *decisiontable.DecisionTable
	err := s.withRuleOfTableLocked(ctx, id, func(txCtx context.Context) error {
		var err error
		updated, err = s.decisionTableSvc().UpdateDecisionTable(txCtx, id, req)
		return err
	})
	return updated, err
}

func (s *Service) DeleteDecisionTable(ctx context.Context, id string) error {
	return s.withRuleOfTableLocked(ctx, id, func(txCtx context.Context) error {
		return s.decisionTableSvc().DeleteDecisionTable(txCtx, id)
	})
}

// withRuleOfTableLocked runs write in a transaction that holds the lock of the
// rule the table belongs to.
func (s *Service) withRuleOfTableLocked(ctx context.Context, tableID string, write func(txCtx context.Context) error) error {
	table, err := s.decisionTableSvc().GetDecisionTable(ctx, tableID)
	if err != nil {
		return err
	}
	return s.revs.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.revs.LockResource(txCtx, coderevision.ResourceLogic, table.LogicKey); err != nil {
			return err
		}
		return write(txCtx)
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
