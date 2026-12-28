package workflow

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// applyLogicTemplateBundle makes the company draft of the bundle's rule a copy
// of the bundle, in one transaction: a template that cannot be stored whole
// leaves the draft as it was. The tables go first, because a decision-table
// node that names one of them has to name the table as it is stored here.
func (s *Service) applyLogicTemplateBundle(ctx context.Context, bundle *workflowbundle.Bundle) error {
	entry := LogicCatalogOrCustomEntry(bundle.Key)
	if entry == nil {
		return errNotFound
	}
	// RunInTx joins an ambient RLS tx when present; a raw pool.Begin nested on
	// the RLS pool errors non-retryably.
	return postgres.RunInTx(ctx, s.repo.Pool(), func(tx pgx.Tx) error {
		txCtx := db.ContextWithTx(ctx, tx)
		if err := s.revs.LockResource(txCtx, coderevision.ResourceLogic, bundle.Key); err != nil {
			return err
		}
		// A template that carries tables only (a variant of a rule's table)
		// changes the tables of the rule's graph, so the company needs that
		// graph first: without a version of its own it would be left with a
		// draft of tables and no steps, which cannot be published.
		if len(bundle.Graph.Nodes) == 0 && catalogUsesGraph(bundle.Key) {
			if err := s.EnsureCompanyLogicOverride(txCtx, bundle.Key); err != nil {
				return err
			}
		}
		storedIDs, err := s.applyTemplateDecisionTables(txCtx, bundle.Key, bundle.Tables)
		if err != nil {
			return err
		}
		if len(bundle.Graph.Nodes) == 0 {
			return nil
		}
		graph := graphWithStoredTables(bundle.Graph, storedIDs)
		if _, err := s.repo.UpsertLogicWorkflow(txCtx, bundle.Key, graph, entry.Title); err != nil {
			return err
		}
		if err := s.repo.SetLogicWorkflowStatus(txCtx, bundle.Key, "draft"); err != nil && !errors.Is(err, errNotFound) {
			return err
		}
		return nil
	})
}

// applyTemplateDecisionTables writes the template's tables over the rule's
// draft tables, in order, and creates the ones the rule does not have yet. It
// returns, by the id a table has in the template, the id it is kept under here.
func (s *Service) applyTemplateDecisionTables(ctx context.Context, logicKey string, tables []decisiontable.DecisionTable) (map[string]string, error) {
	if len(tables) == 0 {
		return nil, nil
	}
	existing, err := s.repo.ListDecisionTables(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	now := time.Now()
	storedIDs := make(map[string]string, len(tables))
	for i, snap := range tables {
		content, err := MarshalDecisionTableContent(snap.Content)
		if err != nil {
			return nil, err
		}
		if err := validateDecisionTableJDM(content); err != nil {
			return nil, fmt.Errorf("template table: %w", err)
		}
		tableName := snap.Name
		if tableName == "" {
			tableName = "Imported table"
		}
		if i < len(existing) {
			existing[i].Name = tableName
			existing[i].Description = snap.Description
			existing[i].Content = content
			existing[i].DraftStatus = "draft"
			existing[i].UpdatedAt = now
			if err := s.repo.UpdateDecisionTable(ctx, &existing[i]); err != nil {
				return nil, err
			}
			storedIDs[snap.ID] = existing[i].ID
			continue
		}
		dt := &decisiontable.DecisionTable{
			ID:          uuid.New().String(),
			LogicKey:    logicKey,
			Name:        tableName,
			Description: snap.Description,
			Content:     content,
			DraftStatus: "draft",
			TenantID:    scope.TenantID,
			CompanyID:   scope.CompanyID,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := s.repo.CreateDecisionTable(ctx, dt); err != nil {
			return nil, err
		}
		storedIDs[snap.ID] = dt.ID
	}
	return storedIDs, nil
}

// graphWithStoredTables returns the template graph for the company draft: a
// decision-table node that names one of the template's tables by the id it had
// where the template was made (an export, a saved or a marketplace template)
// names the table that holds its content here. Without it the node would point
// at a table this company does not have. A node that carries a placeholder
// ("platform-default", "template-table") means the rule's own table and keeps it.
func graphWithStoredTables(graph wftypes.WorkflowGraph, storedIDs map[string]string) wftypes.WorkflowGraph {
	nodes := make([]wftypes.Node, len(graph.Nodes))
	for i, node := range graph.Nodes {
		tableID := strings.TrimSpace(node.Metadata["tableId"])
		if storedID, ok := storedIDs[tableID]; ok && node.Type == "decision-table" && !decisiontable.IsSyntheticTableID(tableID) {
			node.Metadata = maps.Clone(node.Metadata)
			node.Metadata["tableId"] = storedID
		}
		nodes[i] = node
	}
	graph.Nodes = nodes
	return graph
}
