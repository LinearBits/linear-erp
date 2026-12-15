package workflow

import (
	"context"
	"sort"
	"strings"
	"time"

	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// canvasDocsMaxUnpaged bounds a request that asks for every document at once;
// meta.total tells the client when there are more. Each row costs a lookup of
// its last run and its run counts, so the bound is what a company's hub shows
// on one screen many times over, not what the table could hold.
const canvasDocsMaxUnpaged = 1000

// CanvasDocuments returns the document list of the Studio open panel and the
// workflow hub. It is read straight from the database on every call: the rows
// depend on who is asking (private workflows) and carry the last run, so a
// shared cache would leak one user's list to another and show stale runs.
func (s *Service) CanvasDocuments(ctx context.Context, filter workflowcanvas.CanvasDocumentsFilter) (workflowcanvas.CanvasDocumentsPage, error) {
	if filter.IncludesDecisionTables() {
		return s.canvasDocumentsWithTables(ctx, filter)
	}
	repoFilter := canvasDocumentFilter(filter)
	repoFilter.Limit = canvasDocsMaxUnpaged
	if filter.Size > 0 {
		repoFilter.Limit = filter.Size
		repoFilter.Offset = workflowrepo.PageOffset(filter.Page, filter.Size)
	}
	rows, total, err := s.repo.ListWorkflowDocuments(ctx, repoFilter)
	if err != nil {
		return workflowcanvas.CanvasDocumentsPage{}, err
	}
	return canvasDocumentsPage(workflowDocumentSummaries(ctx, rows), total, filter), nil
}

// canvasDocumentsWithTables lists workflows and table-only rules together.
// Decision tables live in their own store, so the two sets are merged and
// paged here; both are bounded per company.
func (s *Service) canvasDocumentsWithTables(ctx context.Context, filter workflowcanvas.CanvasDocumentsFilter) (workflowcanvas.CanvasDocumentsPage, error) {
	offset := workflowrepo.PageOffset(filter.Page, filter.Size)
	repoFilter := canvasDocumentFilter(filter)
	repoFilter.Limit = canvasDocsMaxUnpaged
	if filter.Size > 0 && offset < canvasDocsMaxUnpaged-filter.Size {
		// Both sets are newest first, so the requested page of the merged list
		// can only hold workflows from the first offset+size of them.
		repoFilter.Limit = offset + filter.Size
	}
	rows, total, err := s.repo.ListWorkflowDocuments(ctx, repoFilter)
	if err != nil {
		return workflowcanvas.CanvasDocumentsPage{}, err
	}
	type datedDocument struct {
		doc       workflowcanvas.CanvasDocumentSummary
		updatedAt time.Time
	}
	merged := make([]datedDocument, 0, len(rows))
	for i, doc := range workflowDocumentSummaries(ctx, rows) {
		merged = append(merged, datedDocument{doc: doc, updatedAt: rows[i].Workflow.UpdatedAt})
	}

	scope := tenant.FromContext(ctx)
	tables, err := s.repo.ListAllDecisionTables(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return workflowcanvas.CanvasDocumentsPage{}, err
	}
	for _, dt := range tables {
		input := workflowcanvas.DecisionTableSummaryInput{
			ID:          dt.ID,
			LogicKey:    dt.LogicKey,
			Name:        dt.Name,
			DraftStatus: dt.DraftStatus,
			UpdatedAt:   dt.UpdatedAt,
		}
		if workflowcanvas.DecisionTableMatchesFilter(input, filter) {
			merged = append(merged, datedDocument{doc: workflowcanvas.DecisionTableToSummary(input), updatedAt: dt.UpdatedAt})
			total++
		}
	}
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].updatedAt.After(merged[j].updatedAt) })

	if filter.Size > 0 {
		merged = merged[min(offset, len(merged)):]
		merged = merged[:min(filter.Size, len(merged))]
	}
	docs := make([]workflowcanvas.CanvasDocumentSummary, len(merged))
	for i, entry := range merged {
		docs[i] = entry.doc
	}
	return canvasDocumentsPage(docs, total, filter), nil
}

func canvasDocumentsPage(docs []workflowcanvas.CanvasDocumentSummary, total int, filter workflowcanvas.CanvasDocumentsFilter) workflowcanvas.CanvasDocumentsPage {
	meta := wftypes.ListWorkflowsMeta{Total: total, Page: 1, Size: len(docs)}
	if filter.Size > 0 {
		meta.Page, meta.Size = filter.Page, filter.Size
	}
	return workflowcanvas.CanvasDocumentsPage{Documents: docs, Meta: meta}
}

func canvasDocumentFilter(filter workflowcanvas.CanvasDocumentsFilter) workflowrepo.DocumentFilter {
	out := workflowrepo.DocumentFilter{
		Kinds:  filter.Kinds,
		Status: filter.Status,
		Query:  filter.Query,
	}
	if len(filter.Tags) > 0 {
		out.Tags = []workflowrepo.TagMatch{{Family: filter.Tags}}
	}
	if entityType := strings.TrimSpace(filter.EntityType); entityType != "" {
		out.Entity = &workflowrepo.EntityFilter{Type: entityType, ID: strings.TrimSpace(filter.EntityID)}
	}
	return out
}

// workflowDocumentSummaries maps the rows of the list for the caller of ctx:
// each workflow says whether that caller may change and share it (the rule of
// mayChangeWorkflow, answered from the row and one permission check).
func workflowDocumentSummaries(ctx context.Context, rows []workflowrepo.DocumentRow) []workflowcanvas.CanvasDocumentSummary {
	out := make([]workflowcanvas.CanvasDocumentSummary, 0, len(rows))
	userID := tenant.FromContext(ctx).UserID
	// Asked once, and only when a row is someone else's.
	var administers *bool
	for _, row := range rows {
		doc := workflowcanvas.WorkflowToSummary(row.Workflow)
		if isWorkflowKind(row.Workflow.Kind) {
			canShare := userID == "" || row.Workflow.CreatedBy == "" || row.Workflow.CreatedBy == userID
			if !canShare {
				if administers == nil {
					ok := authorizationPort().CheckPermission(ctx, resource, plugincaps.ActionManage) == nil
					administers = &ok
				}
				canShare = *administers
			}
			canChange := canShare || row.CallerRole == collaboratorEditor
			doc.CanChange, doc.CanShare = &canChange, &canShare
		}
		doc.OwnerName = row.OwnerName
		doc.TriggerEntityType = row.TriggerEntityType
		doc.Sharing = &workflowcanvas.DocumentSharing{
			Visibility:    row.Visibility,
			Collaborators: row.Collaborators,
			LinkEnabled:   row.LinkEnabled,
		}
		if run := row.LastRun; run != nil {
			last := &workflowcanvas.DocumentLastRun{
				ID:        run.ID,
				Status:    run.Status,
				Mode:      run.Mode,
				CreatedAt: workflowcanvas.FormatDocumentTime(run.CreatedAt),
			}
			if run.StartedAt != nil {
				last.StartedAt = workflowcanvas.FormatDocumentTime(*run.StartedAt)
			}
			if run.EndedAt != nil {
				last.EndedAt = workflowcanvas.FormatDocumentTime(*run.EndedAt)
			}
			doc.LastRun = last
		}
		doc.RunStats = &workflowcanvas.DocumentRunStats{Runs: row.Runs, Succeeded: row.Succeeded, Failed: row.Failed}
		out = append(out, doc)
	}
	return out
}
