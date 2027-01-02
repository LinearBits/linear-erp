package workflowsvc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type revStubPool struct {
	revs map[string]coderevision.Revision
}

func (p *revStubPool) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, pgx.ErrNoRows }
func (p *revStubPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(""), nil
}
func (p *revStubPool) Begin(context.Context) (pgx.Tx, error)                         { return nil, pgx.ErrTxClosed }
func (p *revStubPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return nil, pgx.ErrTxClosed }
func (p *revStubPool) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	id, _ := args[0].(string)
	rev, ok := p.revs[id]
	return revStubRow{rev: rev, ok: ok}
}

var _ db.Pool = (*revStubPool)(nil)

type revStubRow struct {
	rev coderevision.Revision
	ok  bool
}

func (r revStubRow) Scan(dest ...any) error {
	if !r.ok {
		return pgx.ErrNoRows
	}
	*dest[0].(*string) = r.rev.ID
	*dest[1].(*string) = r.rev.TenantID
	*dest[2].(*string) = r.rev.CompanyID
	*dest[3].(*coderevision.ScopeLevel) = r.rev.ScopeLevel
	*dest[4].(*string) = r.rev.ResourceType
	*dest[5].(*string) = r.rev.ResourceID
	*dest[6].(*int) = r.rev.RevisionNumber
	*dest[7].(*json.RawMessage) = r.rev.Content
	*dest[8].(*string) = r.rev.ContentHash
	*dest[9].(*string) = r.rev.ChangeSummary
	*dest[10].(*coderevision.RevisionStatus) = r.rev.Status
	*dest[11].(*string) = r.rev.SubmittedByID
	*dest[12].(**time.Time) = r.rev.SubmittedAt
	*dest[13].(*string) = ""
	*dest[14].(**time.Time) = nil
	*dest[15].(*string) = r.rev.RejectionReason
	*dest[16].(*string) = r.rev.ParentRevisionID
	*dest[17].(*string) = r.rev.CreatedByID
	*dest[18].(*time.Time) = r.rev.CreatedAt
	return nil
}

func TestUpdateAndRollbackWorkflow_NotifySchedulerWithPublishedScheduleNotDraft(t *testing.T) {
	h := newLifecycleHarness(0)
	ctx := lifecycleCtx("owner-1")
	wf, err := h.svc.CreateWorkflow(ctx, scheduledRequest("0 9 * * *"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.SetEnabled(ctx, wf.ID, true, nil); err != nil {
		t.Fatal(err)
	}

	liveSnap, err := json.Marshal(PublishedSnapshot{
		Name:    "Live",
		Trigger: wftypes.TriggerScheduled,
		Nodes:   []wftypes.Node{scheduleNode("trigger", "0 9 * * *")},
		Edges:   []wftypes.Edge{},
	})
	if err != nil {
		t.Fatal(err)
	}
	draftRestoreSnap, err := json.Marshal(PublishedSnapshot{
		Name:    "Old Draft",
		Trigger: wftypes.TriggerScheduled,
		Nodes:   []wftypes.Node{scheduleNode("trigger", "0 11 * * *")},
		Edges:   []wftypes.Edge{},
	})
	if err != nil {
		t.Fatal(err)
	}

	h.svc.cfg.Revs = coderevision.NewStore(&revStubPool{
		revs: map[string]coderevision.Revision{
			"rev-live": {
				ID: "rev-live", TenantID: lifecycleTenant, CompanyID: lifecycleCompany,
				ScopeLevel: coderevision.ScopeCompany,
				ResourceType: coderevision.ResourceWorkflow, ResourceID: wf.ID,
				RevisionNumber: 1, Status: coderevision.StatusPublished, Content: liveSnap,
				CreatedAt: time.Now(),
			},
			"rev-old": {
				ID: "rev-old", TenantID: lifecycleTenant, CompanyID: lifecycleCompany,
				ScopeLevel: coderevision.ScopeCompany,
				ResourceType: coderevision.ResourceWorkflow, ResourceID: wf.ID,
				RevisionNumber: 0, Status: coderevision.StatusSuperseded, Content: draftRestoreSnap,
				CreatedAt: time.Now(),
			},
		},
	}, nil)
	h.repo.workflows[wf.ID].PublishedRevisionID = "rev-live"
	h.scheduler = nil

	updated, err := h.svc.UpdateWorkflow(ctx, wf.ID, wftypes.UpdateWorkflowRequest{
		Name:  "Draft edit",
		Nodes: []wftypes.Node{scheduleNode("trigger", "0 10 * * *")},
	})
	if err != nil {
		t.Fatalf("UpdateWorkflow: %v", err)
	}
	if len(h.scheduler) == 0 || h.scheduler[len(h.scheduler)-1].cron != "0 9 * * *" || h.scheduler[len(h.scheduler)-1].remove {
		t.Fatalf("UpdateWorkflow pushed draft schedule to live scheduler: %+v", h.scheduler)
	}

	h.scheduler = nil
	if _, err := h.svc.RollbackWorkflow(ctx, wf.ID, "rev-old", updated.UpdatedAt); err != nil {
		t.Fatalf("RollbackWorkflow: %v", err)
	}
	if len(h.scheduler) == 0 || h.scheduler[len(h.scheduler)-1].cron != "0 9 * * *" || h.scheduler[len(h.scheduler)-1].remove {
		t.Fatalf("RollbackWorkflow pushed restored draft schedule to live scheduler: %+v", h.scheduler)
	}
}
