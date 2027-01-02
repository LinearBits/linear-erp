package workflowsvc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) CountWorkflows(ctx context.Context) (int, error) {
	return s.repo().CountWorkflows(ctx)
}

func (s *Service) ListWorkflows(ctx context.Context, page, size int) ([]wftypes.Workflow, error) {
	return s.repo().ListWorkflows(ctx, page, size)
}

func validateWorkflowID(workflowID string) error {
	if strings.TrimSpace(workflowID) == "" {
		return apperr.BadRequest("workflow id is required")
	}
	return nil
}

// GetWorkflow returns a single workflow by id, scoped.
func (s *Service) GetWorkflow(ctx context.Context, id string) (*wftypes.Workflow, error) {
	if err := validateWorkflowID(id); err != nil {
		return nil, err
	}
	wf, err := s.repo().GetWorkflow(ctx, id)
	if err != nil {
		return nil, err
	}
	wf.StepsVersion = wftypes.StepsVersion(wf.Nodes, wf.Edges)
	hasUnpub, pubRevNum, pendingID := s.DescribeWorkflowChanges(ctx, wf)
	wf.PublishedRevisionNumber = pubRevNum
	wf.PendingRevisionID = pendingID
	SetWorkflowDraftStatus(wf, hasUnpub)
	return wf, nil
}

// ResolveWorkflowCompanyID resolves the company_id owning a workflow using
// only (id, the caller's already-trusted tenant_id). Public
// trigger entry points (bot/email/HTTP webhooks) know the workflow id and
// tenant id from the URL but not the company id, and GetWorkflow requires
// company_id as an input filter -- it cannot discover it. Callers use this to
// backfill scope.CompanyID before any company-scoped read (the signing secret,
// GetWorkflow/ExecuteTrigger) so those reads stop silently matching zero rows.
func (s *Service) ResolveWorkflowCompanyID(ctx context.Context, id string) (string, error) {
	if err := validateWorkflowID(id); err != nil {
		return "", err
	}
	scope := tenant.FromContext(ctx)
	return s.repo().GetWorkflowCompanyID(ctx, id, scope.TenantID)
}

// CreateWorkflow creates a workflow, assigning id, scope and timestamps. It is
// created disabled unless the request enables it: a graph that is still being
// built must not fire on live triggers.
func (s *Service) CreateWorkflow(ctx context.Context, req wftypes.CreateWorkflowRequest) (*wftypes.Workflow, error) {
	return s.createWorkflow(ctx, req, req.Enabled != nil && *req.Enabled, "", nil)
}

// CreateWorkflowFromTemplate persists the initial enabled state and trusted
// lineage in the workflow's first insert. enabled is that initial state;
// req.Enabled is not read on this path.
func (s *Service) CreateWorkflowFromTemplate(ctx context.Context, req wftypes.CreateWorkflowRequest, enabled bool, templateKey string, provenance *wftypes.TemplateProvenance) (*wftypes.Workflow, error) {
	if templateKey == "" || provenance == nil {
		return nil, fmt.Errorf("template key and provenance are required")
	}
	return s.createWorkflow(ctx, req, enabled, templateKey, provenance)
}

// createWorkflow is the one create: the row it inserts already carries the
// enabled flag and, for a template instance, the lineage, and its trigger
// rows are written in the same transaction.
func (s *Service) createWorkflow(ctx context.Context, req wftypes.CreateWorkflowRequest, enabled bool, templateKey string, provenance *wftypes.TemplateProvenance) (*wftypes.Workflow, error) {
	scope := tenant.FromContext(ctx)
	if scope.UserID == "" {
		return nil, apperr.BadRequest("a workflow needs a signed-in owner")
	}
	if err := validateWorkflowText(req.Name, req.Description); err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	kind := req.Kind
	if kind == "" {
		kind = "automation"
	}
	status, err := crudWorkflowStatus(req.Status)
	if err != nil {
		return nil, err
	}
	w := &wftypes.Workflow{
		ID:          uuid.New().String(),
		Name:        req.Name,
		Description: req.Description,
		Trigger:     defaultTrigger(req.Trigger),
		Runtime:     req.Runtime,
		Kind:        kind,
		Status:      status,
		Tags:        wftypes.NormalizeTags(req.Tags),
		Enabled:     enabled,
		Nodes:       orEmptyNodes(req.Nodes),
		Edges:       orEmptyEdges(req.Edges),
		View:        req.View,
		TenantID:    scope.TenantID,
		CompanyID:   scope.CompanyID,
		CreatedBy:   scope.UserID,
		UpdatedBy:   scope.UserID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	followGraphTrigger(w)
	if err := s.mayTurnOn(ctx, w); err != nil {
		return nil, err
	}
	if provenance != nil {
		w.TemplateKey = templateKey
		w.SourcePlatformTemplateID = provenance.PlatformTemplateID
		w.SourceTenantTemplateID = provenance.TenantTemplateID
		w.SourceTemplateVersion = provenance.SourceVersion
	}
	warnings, err := s.definitionWarnings(ctx, w)
	if err != nil {
		return nil, err
	}
	if err := s.saveWithTriggers(ctx, w, s.repo().CreateWorkflow); err != nil {
		return nil, err
	}
	w.Issues = warnings
	s.NotifyScheduleChange(w)
	return w, nil
}

// UpdateWorkflow updates a workflow's editable fields and graph and tells the
// scheduler and the event listener about it. req.Version is the updatedAt the
// edit is based on; a workflow that changed since then is a conflict that
// names the current version and its author. Like CreateWorkflow, it answers
// with the saved workflow and, in Issues, the warnings validation has about
// it, so the canvas can show them without a failed save.
func (s *Service) UpdateWorkflow(ctx context.Context, id string, req wftypes.UpdateWorkflowRequest) (*wftypes.Workflow, error) {
	wf, err := s.StoreWorkflowUpdate(ctx, id, req)
	if err != nil {
		return nil, err
	}
	if live, liveErr := s.publishedOrDraftForTriggers(ctx, wf); liveErr == nil {
		s.NotifyScheduleChange(live)
	}
	s.recordLiveVersion(ctx, wf, "Saved while live")
	return wf, nil
}

// StoreWorkflowUpdate is the database half of UpdateWorkflow: it writes the
// workflow and its trigger rows and notifies nobody. It is for a caller that
// makes the update part of a larger transaction. The scheduler and the event
// listener live outside the database and cannot be rolled back, so that
// caller passes the result to NotifyScheduleChange once its transaction has
// committed.
func (s *Service) StoreWorkflowUpdate(ctx context.Context, id string, req wftypes.UpdateWorkflowRequest) (*wftypes.Workflow, error) {
	if err := validateWorkflowID(id); err != nil {
		return nil, err
	}
	existing, err := s.repo().GetWorkflow(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.mayChange(ctx, existing); err != nil {
		return nil, err
	}
	if changesKind(existing.Kind, req.Kind) {
		return nil, errKindChange
	}
	if req.Version != nil && !existing.UpdatedAt.Equal(*req.Version) {
		return nil, VersionConflict(existing)
	}
	previousUpdatedAt := existing.UpdatedAt
	running := *existing
	existing.ExpectedUpdatedAt = req.Version
	scope := tenant.FromContext(ctx)

	description := ""
	if req.Description != nil {
		description = *req.Description
	}
	if err := validateWorkflowText(req.Name, description); err != nil {
		return nil, err
	}
	if req.Name != "" {
		existing.Name = req.Name
	}
	if req.Description != nil {
		existing.Description = *req.Description
	}
	// Sparse updates: only replace trigger/runtime/graph/view when the request
	// supplies them. Omitting nodes/edges (nil) must not wipe the persisted graph.
	if strings.TrimSpace(req.Trigger) != "" {
		existing.Trigger = defaultTrigger(req.Trigger)
	}
	if strings.TrimSpace(req.Runtime) != "" {
		existing.Runtime = req.Runtime
	}
	if req.Kind != "" {
		existing.Kind = req.Kind
	}
	if req.Status != "" {
		status, err := crudWorkflowStatus(req.Status)
		if err != nil {
			return nil, err
		}
		existing.Status = status
	}
	if req.Tags != nil {
		existing.Tags = wftypes.NormalizeTags(req.Tags)
	}
	if req.Enabled != nil {
		existing.Enabled = *req.Enabled
	}
	if req.Nodes != nil {
		existing.Nodes = orEmptyNodes(req.Nodes)
	}
	if req.Edges != nil {
		existing.Edges = orEmptyEdges(req.Edges)
	}
	if req.View != nil {
		existing.View = req.View
	}
	// Every save, a rename too, puts a stored trigger column back in line with the graph.
	followGraphTrigger(existing)
	if scope.UserID != "" {
		existing.UpdatedBy = scope.UserID
	}
	existing.TenantID = scope.TenantID
	existing.CompanyID = scope.CompanyID
	existing.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if !existing.UpdatedAt.After(previousUpdatedAt) {
		existing.UpdatedAt = previousUpdatedAt.Add(time.Microsecond)
	}

	if existing.PublishedRevisionID != "" && req.Status == "" {
		existing.Status = "draft"
	}
	write := s.repo().UpdateWorkflow
	switch {
	case !existing.Enabled:
	case !running.Enabled:
		if err := s.mayTurnOn(ctx, existing); err != nil {
			return nil, err
		}
	case s.runsUnapproved(ctx, existing):
		write = s.keepRunning(&running, write)
	}
	warnings, err := s.definitionWarnings(ctx, existing)
	if err != nil {
		return nil, err
	}
	if err := s.saveWithTriggers(ctx, existing, write); err != nil {
		return nil, s.describeVersionConflict(ctx, id, err)
	}
	existing.Issues = warnings
	hasUnpub, pubRevNum, pendingID := s.DescribeWorkflowChanges(ctx, existing)
	existing.PublishedRevisionNumber = pubRevNum
	existing.PendingRevisionID = pendingID
	SetWorkflowDraftStatus(existing, hasUnpub)
	return existing, nil
}

// SetEnabled toggles a workflow's enabled flag and brings its trigger rows and
// the scheduler in line, exactly as a save does. expected is the updatedAt the
// toggle is based on.
func (s *Service) SetEnabled(ctx context.Context, id string, enabled bool, expected *time.Time) (time.Time, error) {
	if err := validateWorkflowID(id); err != nil {
		return time.Time{}, err
	}
	// GetWorkflow applies private visibility: callers who cannot see the
	// workflow cannot toggle it either.
	wf, err := s.repo().GetWorkflow(ctx, id)
	if err != nil {
		return time.Time{}, err
	}
	if err := s.mayChange(ctx, wf); err != nil {
		return time.Time{}, err
	}
	if expected != nil && !wf.UpdatedAt.Equal(*expected) {
		return time.Time{}, VersionConflict(wf)
	}
	scope := tenant.FromContext(ctx)
	wf.TenantID = scope.TenantID
	wf.CompanyID = scope.CompanyID
	turnsOn := enabled && !wf.Enabled
	wf.Enabled = enabled
	if turnsOn {
		if err := s.mayTurnOn(ctx, wf); err != nil {
			return time.Time{}, err
		}
	}
	var live *wftypes.Workflow
	err = s.inTx(ctx, func(txCtx context.Context) error {
		updatedAt, err := s.repo().SetEnabled(txCtx, id, enabled, expected)
		if err != nil {
			return err
		}
		wf.UpdatedAt = updatedAt
		if live, err = s.publishedOrDraftForTriggers(txCtx, wf); err != nil {
			if enabled {
				return err
			}
			live = wf // turned off, whatever its published version says
		}
		live.Enabled = enabled
		return s.syncTriggers(txCtx, live)
	})
	if err != nil {
		return time.Time{}, s.describeVersionConflict(ctx, id, err)
	}
	s.NotifyScheduleChange(live)
	if enabled {
		s.recordLiveVersion(ctx, wf, "Turned on")
	}
	return wf.UpdatedAt, nil
}

// DeleteWorkflow soft-deletes a workflow together with its trigger rows and
// drops it from the scheduler and the event listener.
func (s *Service) DeleteWorkflow(ctx context.Context, id string) error {
	if err := validateWorkflowID(id); err != nil {
		return err
	}
	wf, err := s.repo().GetWorkflow(ctx, id)
	if err != nil {
		return err
	}
	if err := s.mayChange(ctx, wf); err != nil {
		return err
	}
	if err := s.repo().DeleteWorkflow(ctx, id); err != nil {
		return err
	}
	scope := tenant.FromContext(ctx)
	wf.TenantID = scope.TenantID
	wf.CompanyID = scope.CompanyID
	wf.Enabled = false
	s.NotifyScheduleChange(wf)
	return nil
}
