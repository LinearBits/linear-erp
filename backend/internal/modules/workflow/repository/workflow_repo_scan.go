package repository

import (
	"context"
	"encoding/json"
	"fmt"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ---- scan helpers -------------------------------------------------------

func scanWorkflow(ctx context.Context, row rowScanner) (*wftypes.Workflow, error) {
	var w wftypes.Workflow
	var data []byte
	var logicKey, logicStatus, publishedRevisionID string
	if err := row.Scan(
		&w.ID, &w.Name, &w.Description, &w.Trigger, &w.Runtime,
		&w.Enabled, &data, &w.CreatedAt, &w.UpdatedAt,
		&w.Kind, &logicKey, &logicStatus, &publishedRevisionID,
		&w.CreatedBy,
	); err != nil {
		return nil, err
	}
	w.LogicKey = logicKey
	w.LogicStatus = logicStatus
	w.PublishedRevisionID = publishedRevisionID

	if err := applyWorkflowGraphFields(ctx, &w, data); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.scanworkflow_failed", "workflow.repository.WorkflowStore.scanWorkflow", "query", err)
		return nil, err
	}
	return &w, nil
}

func scanWorkflowForTriggerSync(ctx context.Context, row rowScanner) (*wftypes.Workflow, error) {
	var w wftypes.Workflow
	var data []byte
	var logicKey, logicStatus, publishedRevisionID string
	if err := row.Scan(
		&w.ID, &w.Name, &w.Description, &w.Trigger, &w.Runtime,
		&w.Enabled, &data, &w.CreatedAt, &w.UpdatedAt,
		&w.Kind, &logicKey, &logicStatus, &publishedRevisionID,
		&w.CreatedBy,
		&w.TenantID, &w.CompanyID,
	); err != nil {
		return nil, err
	}
	w.LogicKey = logicKey
	w.LogicStatus = logicStatus
	w.PublishedRevisionID = publishedRevisionID

	if err := applyWorkflowGraphFields(ctx, &w, data); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.scanworkflowfortriggersync_failed", "workflow.repository.WorkflowStore.scanWorkflowForTriggerSync", "query", err)
		return nil, err
	}
	return &w, nil
}

func scanExecution(ctx context.Context, row rowScanner) (*wftypes.WorkflowExecution, error) {
	var e wftypes.WorkflowExecution
	var nodeExecs []byte
	var definition []byte
	var input []byte
	if err := row.Scan(
		&e.ID, &e.WorkflowID, &e.Status, &e.Error, &nodeExecs,
		&definition, &e.WorkflowVersion, &e.RuntimeVersion,
		&e.Usage, &e.StartedAt, &e.EndedAt, &e.CreatedAt, &e.UpdatedAt,
		&e.WorkflowName, &e.Mode, &e.RetryOf, &input, &e.DeduplicationKey,
		&e.EntityType, &e.EntityID, &e.WorkflowTrigger, &e.EntityName,
	); err != nil {
		return nil, err
	}
	if len(input) > 0 {
		if err := json.Unmarshal(input, &e.Input); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.execution.unmarshal_input_failed", "workflow.repository.WorkflowStore.scanExecution", "unmarshal", err)
			return nil, fmt.Errorf("unmarshal execution input: %w", err)
		}
	}

	if len(nodeExecs) > 0 {
		if err := json.Unmarshal(nodeExecs, &e.NodeExecutions); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.execution.unmarshal_nodes_failed", "workflow.repository.WorkflowStore.scanExecution", "unmarshal", err)
			return nil, fmt.Errorf("unmarshal node executions: %w", err)
		}
	}
	if len(definition) > 0 {
		var g wftypes.WorkflowGraph
		if err := json.Unmarshal(definition, &g); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.execution.unmarshal_definition_failed", "workflow.repository.WorkflowStore.scanExecution", "unmarshal", err)
			return nil, fmt.Errorf("unmarshal execution definition: %w", err)
		}
		e.Definition = &g
	}
	scope := tenant.FromContext(ctx)
	e.TenantID = scope.TenantID
	e.CompanyID = scope.CompanyID
	return &e, nil
}

func scanTemplate(row rowScanner) (*wftypes.WorkflowTemplate, error) {
	var t wftypes.WorkflowTemplate
	var data []byte
	var tags []byte
	if err := row.Scan(
		&t.ID, &t.Name, &t.Description, &t.Icon, &tags, &t.Trigger,
		&data, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if len(tags) > 0 {
		if err := json.Unmarshal(tags, &t.Tags); err != nil {
			logWorkflowRepoInfra(context.Background(), "workflow.repo.template.unmarshal_tags_failed", "workflow.repository.WorkflowStore.scanTemplate", "unmarshal", err)
			return nil, fmt.Errorf("unmarshal template tags: %w", err)
		}
	}
	var graph wftypes.WorkflowGraph
	if len(data) > 0 {
		if err := json.Unmarshal(data, &graph); err != nil {
			logWorkflowRepoInfra(context.Background(), "workflow.repo.template.unmarshal_graph_failed", "workflow.repository.WorkflowStore.scanTemplate", "unmarshal", err)
			return nil, fmt.Errorf("unmarshal template graph: %w", err)
		}
	}
	t.Nodes = graph.Nodes
	t.Edges = graph.Edges
	t.View = graph.View
	return &t, nil
}
