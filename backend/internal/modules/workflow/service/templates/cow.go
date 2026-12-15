package templates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	embedtpl "github.com/LinearBits/linear-erp/internal/modules/workflow/templates"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// EnsureCompanyLogicOverride materializes a company-scoped copy from the resolved template when none exists.
func (s *Service) EnsureCompanyLogicOverride(ctx context.Context, logicKey string) error {
	// Fast-path check outside the transaction to avoid holding a transaction for the
	// common "already exists" case.
	has, err := s.repo.HasCompanyLogicOverride(ctx, logicKey)
	if err != nil {
		return err
	}
	if has {
		return nil
	}

	// Resolve the template outside the transaction (read-only, idempotent).
	resolved, err := s.ResolveLogicBundle(ctx, logicKey)
	if err != nil {
		return err
	}
	entry := s.catalogEntry(logicKey)
	if entry == nil {
		return s.notFound
	}

	scope := tenant.FromContext(ctx)
	prov := resolved.Provenance

	// READ COMMITTED does not serialize a check-then-insert, so writers of one
	// rule take its resource lock first: only one caller creates the copy.
	return s.revs.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.revs.LockResource(txCtx, coderevision.ResourceLogic, logicKey); err != nil {
			return err
		}
		alreadyHas, err := s.repo.HasCompanyLogicOverride(txCtx, logicKey)
		if err != nil {
			return err
		}
		if alreadyHas {
			return nil
		}

		now := time.Now()
		copiedTableIDs := make([]string, 0, len(resolved.Bundle.Tables))

		for _, snap := range resolved.Bundle.Tables {
			content, err := decisiontable.MarshalDecisionTableContent(snap.Content)
			if err != nil {
				return err
			}
			if err := decisiontable.ValidateJDM(content); err != nil {
				return fmt.Errorf("cow table: %w", err)
			}
			tableName := snap.Name
			if tableName == "" {
				tableName = entry.Title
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
			if err := s.repo.CreateDecisionTable(txCtx, dt); err != nil {
				return err
			}
			if err := s.repo.SetDecisionTableLineage(txCtx, dt.ID, prov.SourceTemplateID, prov.Source, prov.SourceVersion, now); err != nil {
				return fmt.Errorf("set decision table lineage: %w", err)
			}
			copiedTableIDs = append(copiedTableIDs, dt.ID)
		}

		graph := graphWithCopiedTables(resolved.Bundle.Graph, copiedTableIDs)
		if s.hooks.ApplyDefaultEntityTags != nil {
			s.hooks.ApplyDefaultEntityTags(&graph, logicKey)
		}
		entityCount := 0
		if s.hooks.EntityTypesFromTags != nil {
			entityCount = len(s.hooks.EntityTypesFromTags(graph.Tags))
		}
		if len(graph.Nodes) > 0 || entityCount > 0 {
			name := entry.Title
			wf, err := s.repo.UpsertLogicWorkflow(txCtx, logicKey, graph, name)
			if err != nil {
				return err
			}
			if err := s.repo.SetLogicWorkflowLineage(txCtx, wf.ID, prov, logicKey); err != nil {
				return fmt.Errorf("set logic workflow lineage: %w", err)
			}
		}

		return nil
	})
}

// resetReason is recorded on a pending revision that a reset closes.
const resetReason = "rule reset to the inherited template"

// ResetCompanyLogicToInherited removes the company override of a logic rule,
// its draft rows and its open revisions, so tenant → platform inheritance
// applies again. Discarding a draft that was never published needs nothing
// beyond the caller's edit permission; when a revision is live or awaiting
// approval the revision store requires what a publish or an approval requires
// (see coderevision.Store.Retire) and a refused retire leaves the rule as it is.
func (s *Service) ResetCompanyLogicToInherited(ctx context.Context, logicKey string) error {
	if s.catalogEntry(logicKey) == nil {
		return s.notFound
	}
	return s.revs.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.revs.LockResource(txCtx, coderevision.ResourceLogic, logicKey); err != nil {
			return err
		}
		retired, err := s.revs.Retire(txCtx, coderevision.ResourceLogic, logicKey, coderevision.RetireOptions{
			ApprovalRequired: s.approvalRequired(txCtx),
			Reason:           resetReason,
		})
		if err != nil {
			return err
		}
		err = s.repo.DeleteCompanyLogicOverride(txCtx, logicKey)
		if (retired.Published || retired.Pending) && errors.Is(err, s.notFound) {
			return nil
		}
		return err
	})
}

// approvalRequired reports whether production changes need an approver. A
// service wired without the gate lookup takes the strict answer.
func (s *Service) approvalRequired(ctx context.Context) bool {
	return s.hooks.ApprovalGateEnabled == nil || s.hooks.ApprovalGateEnabled(ctx)
}

// ForkPlatformLogicToTenant copies a platform template into tenant_logic_templates.
func (s *Service) ForkPlatformLogicToTenant(ctx context.Context, platformTemplateIDOrKey string) (*wftypes.TenantLogicTemplate, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		return nil, fmt.Errorf("tenant scope required")
	}
	platformTpl, err := s.repo.GetPlatformLogicTemplate(ctx, platformTemplateIDOrKey)
	if err != nil {
		if !errors.Is(err, s.notFound) {
			return nil, err
		}
		platformTpl, err = s.repo.GetPlatformLogicTemplateByKey(ctx, platformTemplateIDOrKey, "")
		if err != nil {
			return nil, err
		}
	}
	// The row may hold an edit that still waits for approval: the tenant gets
	// what tenants run, the published revision, as every other read does.
	if err := s.overlayPublishedPlatformLogicTemplate(ctx, platformTpl); err != nil {
		return nil, err
	}
	tenantTpl := &wftypes.TenantLogicTemplate{
		PlatformLogicTemplate: wftypes.PlatformLogicTemplate{
			ID:             uuid.New().String(),
			LogicKey:       platformTpl.LogicKey,
			VariantKey:     platformTpl.VariantKey,
			Name:           platformTpl.Name,
			Description:    platformTpl.Description,
			Tags:           platformTpl.Tags,
			Representation: platformTpl.Representation,
			TableContent:   platformTpl.TableContent,
			GraphData:      platformTpl.GraphData,
			InputSchema:    platformTpl.InputSchema,
			OutputSchema:   platformTpl.OutputSchema,
			Version:        1,
			Status:         "published",
		},
		TenantID:                 scope.TenantID,
		SourcePlatformTemplateID: platformTpl.ID,
		SourcePlatformVersion:    platformTpl.Version,
	}
	if err := s.repo.UpsertTenantLogicTemplate(ctx, tenantTpl); err != nil {
		return nil, err
	}
	return tenantTpl, nil
}

// ForkPlatformWorkflowToTenant copies a platform workflow template into tenant_workflow_templates.
func (s *Service) ForkPlatformWorkflowToTenant(ctx context.Context, platformTemplateID string) (*wftypes.TenantWorkflowTemplate, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		return nil, fmt.Errorf("tenant scope required")
	}
	platformTpl, err := s.repo.GetPlatformWorkflowTemplate(ctx, platformTemplateID)
	if err != nil {
		return nil, err
	}
	if err := s.overlayPublishedPlatformWorkflowTemplate(ctx, platformTpl); err != nil {
		return nil, err
	}
	tenantTpl := &wftypes.TenantWorkflowTemplate{
		PlatformWorkflowTemplate: wftypes.PlatformWorkflowTemplate{
			ID:          uuid.New().String(),
			TemplateKey: platformTpl.TemplateKey,
			Name:        platformTpl.Name,
			Description: platformTpl.Description,
			Icon:        platformTpl.Icon,
			Tags:        platformTpl.Tags,
			Trigger:     platformTpl.Trigger,
			Category:    platformTpl.Category,
			Data:        platformTpl.Data,
			Version:     1,
			Status:      "published",
		},
		TenantID:                 scope.TenantID,
		SourcePlatformTemplateID: platformTpl.ID,
		SourcePlatformVersion:    platformTpl.Version,
	}
	if err := s.repo.UpsertTenantWorkflowTemplate(ctx, tenantTpl); err != nil {
		return nil, err
	}
	return tenantTpl, nil
}

// CreateWorkflowFromTemplate creates a company workflow instance from a
// resolved template. The create writes the enabled flag and the template
// lineage with the workflow row, so the workflow is never live before it was
// asked to be and never stored without its origin.
func (s *Service) CreateWorkflowFromTemplate(ctx context.Context, templateKey string, name string, enabled bool) (*wftypes.Workflow, error) {
	tpl, prov, err := s.ResolveWorkflowTemplate(ctx, templateKey)
	if err != nil {
		return nil, err
	}
	if tpl.TemplateKey == "" || prov == nil {
		return nil, fmt.Errorf("resolved workflow template has no key or provenance")
	}
	if embedtpl.IsApprovalWorkflowTemplate(tpl.Category, tpl.Data) {
		return nil, apperr.Validation(fmt.Sprintf("template %q is an approval chain starter; install an approval chain document instead", templateKey))
	}
	var graph wftypes.WorkflowGraph
	if len(tpl.Data) > 0 {
		if err := json.Unmarshal(tpl.Data, &graph); err != nil {
			return nil, err
		}
	}
	wfName := name
	if wfName == "" {
		wfName = tpl.Name
	}
	if s.hooks.CreateWorkflow == nil {
		return nil, fmt.Errorf("workflow create hook not configured")
	}
	wf, err := s.hooks.CreateWorkflow(ctx, CreateWorkflowRequest{
		Name:        wfName,
		Trigger:     tpl.Trigger,
		Nodes:       graph.Nodes,
		Edges:       graph.Edges,
		Enabled:     enabled,
		TemplateKey: tpl.TemplateKey,
		Provenance:  prov,
	})
	if err != nil {
		return nil, err
	}
	return wf, nil
}
