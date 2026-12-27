package workflowsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// PublishedSnapshot is the immutable content stored in a workflow's published
// coderevision snapshot.
type PublishedSnapshot struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Trigger     string         `json:"trigger"`
	Runtime     string         `json:"runtime,omitempty"`
	Nodes       []wftypes.Node `json:"nodes"`
	Edges       []wftypes.Edge `json:"edges"`
}

// resolveExecutionWorkflow returns the definition that a run should execute.
// Test runs always execute the draft graph so authors can validate edits
// before publishing. Live runs execute the immutable published revision
// snapshot whenever PublishedRevisionID is set; legacy enabled workflows
// created before publish gating fall back cleanly to their stored row.
func (s *Service) resolveExecutionWorkflow(ctx context.Context, wf *wftypes.Workflow, mode string) (*wftypes.Workflow, error) {
	if wf == nil || mode == wftypes.ExecutionModeTest || wf.PublishedRevisionID == "" || s.revs() == nil {
		return wf, nil
	}
	snap, err := s.LoadPublishedWorkflow(ctx, wf)
	if err != nil {
		return nil, err
	}
	return snap, nil
}

// LoadPublishedWorkflow returns a copy of wf overlaid with its published
// coderevision snapshot. If wf has no PublishedRevisionID, wf is returned as-is.
func (s *Service) LoadPublishedWorkflow(ctx context.Context, wf *wftypes.Workflow) (*wftypes.Workflow, error) {
	if wf == nil || wf.PublishedRevisionID == "" || s.revs() == nil {
		return wf, nil
	}
	rev, err := s.revs().Get(ctx, wf.PublishedRevisionID)
	if err != nil {
		return nil, fmt.Errorf("load published workflow revision %s: %w", wf.PublishedRevisionID, err)
	}
	if rev.ResourceType != coderevision.ResourceWorkflow || rev.ResourceID != wf.ID {
		return nil, fmt.Errorf("published revision %s does not belong to workflow %s", wf.PublishedRevisionID, wf.ID)
	}
	var snap PublishedSnapshot
	if err := json.Unmarshal(rev.Content, &snap); err != nil {
		return nil, fmt.Errorf("decode published workflow revision %s: %w", wf.PublishedRevisionID, err)
	}
	live := *wf
	if snap.Name != "" {
		live.Name = snap.Name
	}
	live.Description = snap.Description
	if snap.Trigger != "" {
		live.Trigger = snap.Trigger
	}
	if snap.Runtime != "" {
		live.Runtime = snap.Runtime
	}
	live.Nodes = orEmptyNodes(snap.Nodes)
	live.Edges = orEmptyEdges(snap.Edges)
	followGraphTrigger(&live)
	live.StepsVersion = wftypes.StepsVersion(live.Nodes, live.Edges)
	return &live, nil
}

// publishedOrDraftForTriggers returns the workflow copy whose triggers and
// schedule should be live: the immutable published snapshot once a workflow has
// been published, or the draft itself for legacy unpublished workflows. A
// snapshot that cannot be loaded is an error: the draft must not go live.
func (s *Service) publishedOrDraftForTriggers(ctx context.Context, wf *wftypes.Workflow) (*wftypes.Workflow, error) {
	if wf == nil || wf.PublishedRevisionID == "" || s.revs() == nil {
		return wf, nil
	}
	return s.LoadPublishedWorkflow(ctx, wf)
}

// DescribeWorkflowChanges reports whether a workflow draft differs from its
// live published revision and returns the published revision number.
func (s *Service) DescribeWorkflowChanges(ctx context.Context, wf *wftypes.Workflow) (hasUnpublished bool, pubRevNumber int, pendingRevID string) {
	if wf == nil || s.revs() == nil {
		return false, 0, ""
	}
	if pending, err := s.revs().PendingRevisionID(ctx, coderevision.ResourceWorkflow, wf.ID); err == nil {
		pendingRevID = pending
	}
	if wf.PublishedRevisionID == "" {
		return true, 0, pendingRevID
	}
	rev, err := s.revs().Get(ctx, wf.PublishedRevisionID)
	if err != nil {
		return false, 0, pendingRevID
	}
	pubRevNumber = rev.RevisionNumber
	live, err := s.LoadPublishedWorkflow(ctx, wf)
	if err != nil {
		return false, pubRevNumber, pendingRevID
	}
	draftVersion := wftypes.StepsVersion(wf.Nodes, wf.Edges)
	liveVersion := wftypes.StepsVersion(live.Nodes, live.Edges)
	if draftVersion != liveVersion || wf.Name != live.Name || wf.Description != live.Description {
		return true, pubRevNumber, pendingRevID
	}
	return false, pubRevNumber, pendingRevID
}

// SetWorkflowDraftStatus updates draft_status metadata when returning a saved
// workflow so the designer immediately sees "draft" vs "published".
func SetWorkflowDraftStatus(wf *wftypes.Workflow, hasUnpublished bool) {
	if wf == nil {
		return
	}
	if wf.PublishedRevisionID == "" {
		wf.DraftStatus = "draft"
		wf.Status = "draft"
		wf.HasUnpublishedChanges = true
		return
	}
	wf.HasUnpublishedChanges = hasUnpublished
	if hasUnpublished {
		wf.DraftStatus = "draft"
		wf.Status = "draft"
	} else {
		wf.DraftStatus = "published"
		wf.Status = "published"
	}
}

// unused time import guard
var _ = time.Time{}
