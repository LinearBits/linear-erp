package workflowsvc

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/scheduled" // registers receive-scheduled-trigger
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	lifecycleTenant  = "11111111-1111-1111-1111-111111111111"
	lifecycleCompany = "22222222-2222-2222-2222-222222222222"
)

// scheduleCall is one notification the scheduler / event listener received.
type scheduleCall struct {
	workflowID, tenantID, companyID, cron string
	remove                                bool
}

// lifecycleHarness is a workflow service over the in-memory repository that
// records what the trigger rows and the scheduler were told.
type lifecycleHarness struct {
	svc  *Service
	repo *memoryRepo
	// triggerActive mirrors the "active" flag SyncTriggers writes on a
	// workflow's trigger row.
	triggerActive map[string]bool
	syncErr       error
	scheduler     []scheduleCall
	txRuns        int
}

func newLifecycleHarness(maxNodes int) *lifecycleHarness {
	h := &lifecycleHarness{repo: newMemoryRepo(), triggerActive: map[string]bool{}}
	h.svc = New(Config{
		Repo:             h.repo,
		Crypto:           stubCrypto{},
		NotFound:         errMemoryNotFound,
		MaxWorkflowNodes: maxNodes,
		SyncTriggers: func(_ context.Context, wf *wftypes.Workflow) error {
			if h.syncErr != nil {
				return h.syncErr
			}
			h.triggerActive[wf.ID] = wf.Enabled
			return nil
		},
		RunInTx: func(ctx context.Context, fn func(context.Context) error) error {
			h.txRuns++
			return fn(ctx)
		},
		OnScheduleChange: func(workflowID, tenantID, companyID, cron string, remove bool) {
			h.scheduler = append(h.scheduler, scheduleCall{workflowID, tenantID, companyID, cron, remove})
		},
	})
	return h
}

func (h *lifecycleHarness) lastSchedule(t *testing.T) scheduleCall {
	t.Helper()
	if len(h.scheduler) == 0 {
		t.Fatal("the scheduler was not notified")
	}
	return h.scheduler[len(h.scheduler)-1]
}

func lifecycleCtx(userID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: lifecycleTenant, CompanyID: lifecycleCompany, UserID: userID, Role: "admin",
	})
}

func scheduleNode(id, cron string) wftypes.Node {
	return wftypes.Node{ID: id, Type: "receive-scheduled-trigger", Inputs: []wftypes.Parameter{
		{Name: "scheduleExpression", Type: "string", Value: cron},
	}}
}

func scheduledRequest(cron string) wftypes.CreateWorkflowRequest {
	return wftypes.CreateWorkflowRequest{
		Name: "Nightly", Trigger: wftypes.TriggerScheduled,
		Nodes: []wftypes.Node{scheduleNode("trigger", cron)},
	}
}

func boolPtr(v bool) *bool { return &v }

func TestCreateWorkflow_IsDisabledUnlessTheRequestEnablesIt(t *testing.T) {
	cases := []struct {
		name    string
		enabled *bool
		want    bool
	}{
		{name: "enabled omitted", enabled: nil, want: false},
		{name: "enabled false", enabled: boolPtr(false), want: false},
		{name: "enabled true", enabled: boolPtr(true), want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newLifecycleHarness(0)
			req := scheduledRequest("*/5 * * * *")
			req.Enabled = tc.enabled

			wf, err := h.svc.CreateWorkflow(lifecycleCtx("owner-1"), req)
			if err != nil {
				t.Fatalf("CreateWorkflow: %v", err)
			}
			if wf.Enabled != tc.want || h.repo.workflows[wf.ID].Enabled != tc.want {
				t.Fatalf("enabled = %v (stored %v), want %v", wf.Enabled, h.repo.workflows[wf.ID].Enabled, tc.want)
			}
			if h.triggerActive[wf.ID] != tc.want {
				t.Fatalf("trigger row active = %v, want %v", h.triggerActive[wf.ID], tc.want)
			}
			if got := h.lastSchedule(t); got.remove == tc.want {
				t.Fatalf("scheduler call = %+v, want a job only for an enabled workflow", got)
			}
			if wf.UpdatedBy != "owner-1" {
				t.Fatalf("updatedBy = %q, want the creator", wf.UpdatedBy)
			}
		})
	}
}

// The studio's toggle sequence: disable, edit (autosave), enable. The enable
// must reactivate the trigger row and put the job back on the scheduler.
func TestSetEnabled_ResyncsTriggerRowsAndScheduler(t *testing.T) {
	h := newLifecycleHarness(0)
	ctx := lifecycleCtx("owner-1")
	req := scheduledRequest("*/5 * * * *")
	req.Enabled = boolPtr(true)
	wf, err := h.svc.CreateWorkflow(ctx, req)
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}

	disabledAt, err := h.svc.SetEnabled(ctx, wf.ID, false, &wf.UpdatedAt)
	if err != nil {
		t.Fatalf("disable: %v", err)
	}
	if h.triggerActive[wf.ID] {
		t.Fatal("disabling left the trigger row active")
	}
	if got := h.lastSchedule(t); !got.remove {
		t.Fatalf("disabling did not remove the scheduler job: %+v", got)
	}

	edited, err := h.svc.UpdateWorkflow(ctx, wf.ID, wftypes.UpdateWorkflowRequest{
		Name: "Nightly", Version: &disabledAt,
		Nodes: []wftypes.Node{scheduleNode("trigger", "0 2 * * *")},
	})
	if err != nil {
		t.Fatalf("autosave while disabled: %v", err)
	}

	if _, err := h.svc.SetEnabled(ctx, wf.ID, true, &edited.UpdatedAt); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if !h.triggerActive[wf.ID] {
		t.Fatal("enabling did not reactivate the trigger row: the schedule would never fire")
	}
	want := scheduleCall{workflowID: wf.ID, tenantID: lifecycleTenant, companyID: lifecycleCompany, cron: "0 2 * * *"}
	if got := h.lastSchedule(t); got != want {
		t.Fatalf("scheduler call after enabling = %+v, want %+v", got, want)
	}
}

func TestSetEnabled_RollsBackWhenTriggerSyncFails(t *testing.T) {
	h := newLifecycleHarness(0)
	ctx := lifecycleCtx("owner-1")
	wf, err := h.svc.CreateWorkflow(ctx, scheduledRequest("*/5 * * * *"))
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	notified := len(h.scheduler)
	h.syncErr = errors.New("trigger table unavailable")

	if _, err := h.svc.SetEnabled(ctx, wf.ID, true, &wf.UpdatedAt); err == nil {
		t.Fatal("SetEnabled succeeded although the trigger rows could not be written")
	}
	if h.txRuns < 2 {
		t.Fatalf("the flag and the trigger rows were not written through one transaction (tx runs = %d)", h.txRuns)
	}
	if len(h.scheduler) != notified {
		t.Fatalf("the scheduler was notified of a toggle that failed: %+v", h.scheduler[notified:])
	}
}

func TestDeleteWorkflow_DropsTheSchedulerJob(t *testing.T) {
	h := newLifecycleHarness(0)
	ctx := lifecycleCtx("owner-1")
	req := scheduledRequest("*/5 * * * *")
	req.Enabled = boolPtr(true)
	wf, err := h.svc.CreateWorkflow(ctx, req)
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}

	if err := h.svc.DeleteWorkflow(ctx, wf.ID); err != nil {
		t.Fatalf("DeleteWorkflow: %v", err)
	}
	want := scheduleCall{workflowID: wf.ID, tenantID: lifecycleTenant, companyID: lifecycleCompany, remove: true}
	if got := h.lastSchedule(t); got != want {
		t.Fatalf("scheduler call after delete = %+v, want %+v", got, want)
	}
	if _, stillThere := h.repo.workflows[wf.ID]; stillThere {
		t.Fatal("the workflow was not deleted")
	}
}

// An update that is part of a larger transaction (a revision approval) must not
// reach the scheduler while that transaction can still roll back:
// StoreWorkflowUpdate writes the row and its trigger rows and notifies nobody;
// the caller notifies with the result once it has committed.
func TestStoreWorkflowUpdate_LeavesTheSchedulerToItsCaller(t *testing.T) {
	h := newLifecycleHarness(0)
	ctx := lifecycleCtx("owner-1")
	req := scheduledRequest("*/5 * * * *")
	req.Enabled = boolPtr(true)
	wf, err := h.svc.CreateWorkflow(ctx, req)
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	h.scheduler = nil
	h.triggerActive = map[string]bool{}

	stored, err := h.svc.StoreWorkflowUpdate(ctx, wf.ID, wftypes.UpdateWorkflowRequest{
		Name: "Nightly", Nodes: []wftypes.Node{scheduleNode("trigger", "0 6 * * *")},
	})
	if err != nil {
		t.Fatalf("StoreWorkflowUpdate: %v", err)
	}
	if got := wftypes.ScheduleExpression(h.repo.workflows[wf.ID].Nodes); got != "0 6 * * *" {
		t.Fatalf("stored schedule = %q, want the update written", got)
	}
	if !h.triggerActive[wf.ID] {
		t.Fatal("the trigger rows were not reconciled with the stored update")
	}
	if len(h.scheduler) != 0 {
		t.Fatalf("the scheduler was told %+v before the caller's transaction committed", h.scheduler)
	}

	h.svc.NotifyScheduleChange(stored)
	want := scheduleCall{workflowID: wf.ID, tenantID: lifecycleTenant, companyID: lifecycleCompany, cron: "0 6 * * *"}
	if len(h.scheduler) != 1 || h.scheduler[0] != want {
		t.Fatalf("scheduler calls after the caller's notification = %+v, want only %+v", h.scheduler, want)
	}

	// UpdateWorkflow is the same write followed by exactly one notification.
	h.scheduler = nil
	if _, err := h.svc.UpdateWorkflow(ctx, wf.ID, wftypes.UpdateWorkflowRequest{
		Name: "Nightly", Nodes: []wftypes.Node{scheduleNode("trigger", "0 7 * * *")},
	}); err != nil {
		t.Fatalf("UpdateWorkflow: %v", err)
	}
	want.cron = "0 7 * * *"
	if len(h.scheduler) != 1 || h.scheduler[0] != want {
		t.Fatalf("scheduler calls after UpdateWorkflow = %+v, want only %+v", h.scheduler, want)
	}
}

func conflictDetails(t *testing.T, err error) map[string]any {
	t.Helper()
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusConflict {
		t.Fatalf("error = %v, want a 409 conflict", err)
	}
	details, ok := appErr.Details.(map[string]any)
	if !ok {
		t.Fatalf("conflict details = %#v, want the current version and editor", appErr.Details)
	}
	return details
}

func TestStaleWrites_ReportTheCurrentVersionAndEditor(t *testing.T) {
	current := time.Date(2026, 10, 5, 9, 0, 0, 123456000, time.UTC)
	stale := current.Add(-time.Minute)

	writes := map[string]func(*Service, context.Context) error{
		"update": func(svc *Service, ctx context.Context) error {
			_, err := svc.UpdateWorkflow(ctx, "wf-1", wftypes.UpdateWorkflowRequest{Name: "Old tab", Version: &stale})
			return err
		},
		"set enabled": func(svc *Service, ctx context.Context) error {
			_, err := svc.SetEnabled(ctx, "wf-1", true, &stale)
			return err
		},
	}
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			h := newLifecycleHarness(0)
			h.repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Name: "Current", UpdatedAt: current, UpdatedBy: "user-b"}

			details := conflictDetails(t, write(h.svc, lifecycleCtx("user-a")))
			if got, ok := details["version"].(time.Time); !ok || !got.Equal(current) {
				t.Fatalf("conflict version = %v, want the stored updatedAt %v", details["version"], current)
			}
			if got, ok := details["updatedAt"].(time.Time); !ok || !got.Equal(current) {
				t.Fatalf("conflict updatedAt = %v, want %v", details["updatedAt"], current)
			}
			if details["updatedBy"] != "user-b" {
				t.Fatalf("conflict updatedBy = %v, want the last editor", details["updatedBy"])
			}
			stored := h.repo.workflows["wf-1"]
			if stored.Name != "Current" || stored.Enabled {
				t.Fatalf("the stale write changed the workflow: %+v", stored)
			}
		})
	}
}

func validationFailure(t *testing.T, err error) []wftypes.GraphIssue {
	t.Helper()
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %v, want a typed validation error", err)
	}
	if appErr.Status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d (%v), want 422", appErr.Status, err)
	}
	details, _ := appErr.Details.(map[string]any)
	issues, _ := details["issues"].([]wftypes.GraphIssue)
	return issues
}

func hasIssue(issues []wftypes.GraphIssue, code string) bool {
	for _, issue := range issues {
		if issue.Code == code && issue.Severity == wftypes.IssueSeverityError {
			return true
		}
	}
	return false
}

func TestSave_RejectsInvalidDefinitionsAsValidationErrors(t *testing.T) {
	cycle := wftypes.CreateWorkflowRequest{
		Name: "Loop", Trigger: wftypes.TriggerManual,
		Nodes: []wftypes.Node{scheduleNode("a", "manual-execution"), scheduleNode("b", "manual-execution")},
		Edges: []wftypes.Edge{
			{ID: "e1", Source: "a", Target: "b", SourceOutput: "timezone", TargetInput: "timezone"},
			{ID: "e2", Source: "b", Target: "a", SourceOutput: "timezone", TargetInput: "timezone"},
		},
	}
	tooMany := wftypes.CreateWorkflowRequest{
		Name: "Big", Trigger: wftypes.TriggerManual,
		Nodes: []wftypes.Node{{ID: "n1", Type: "sticky-note"}, {ID: "n2", Type: "sticky-note"}, {ID: "n3", Type: "sticky-note"}},
	}
	cases := []struct {
		name      string
		req       wftypes.CreateWorkflowRequest
		wantIssue string
	}{
		{name: "cycle", req: cycle, wantIssue: wftypes.IssueCycle},
		{name: "malformed cron", req: scheduledRequest("61 25 * *")},
		{name: "node limit", req: tooMany, wantIssue: wftypes.IssueNodeLimitExceeded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newLifecycleHarness(2)
			ctx := lifecycleCtx("owner-1")

			_, err := h.svc.CreateWorkflow(ctx, tc.req)
			issues := validationFailure(t, err)
			if tc.wantIssue != "" && !hasIssue(issues, tc.wantIssue) {
				t.Fatalf("issues = %+v, want one with code %q", issues, tc.wantIssue)
			}
			if len(h.repo.workflows) != 0 {
				t.Fatal("an invalid workflow was stored")
			}

			// The same rules guard an update of an existing workflow.
			version := time.Now().UTC().Truncate(time.Microsecond)
			h.repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Name: "Ok", Trigger: wftypes.TriggerManual, UpdatedAt: version}
			_, err = h.svc.UpdateWorkflow(ctx, "wf-1", wftypes.UpdateWorkflowRequest{
				Name: "Ok", Trigger: tc.req.Trigger, Version: &version, Nodes: tc.req.Nodes, Edges: tc.req.Edges,
			})
			validationFailure(t, err)
			if len(h.repo.workflows["wf-1"].Nodes) != 0 {
				t.Fatal("an invalid graph was stored by the update")
			}
		})
	}
}

func TestView_RoundTripsThroughCreateAndSparseUpdate(t *testing.T) {
	h := newLifecycleHarness(0)
	ctx := lifecycleCtx("owner-1")
	view := map[string]any{
		"viewport": map[string]any{"x": 120.5, "y": -64.0, "zoom": 0.75},
		"layout":   map[string]any{"direction": "LR", "edgeStyle": "smoothstep"},
	}
	req := wftypes.CreateWorkflowRequest{
		Name: "Layout", Trigger: wftypes.TriggerManual, View: view,
		Nodes: []wftypes.Node{{ID: "note", Type: "sticky-note"}},
	}
	wf, err := h.svc.CreateWorkflow(ctx, req)
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	if !reflect.DeepEqual(h.repo.workflows[wf.ID].View, view) {
		t.Fatalf("stored view = %v, want %v", h.repo.workflows[wf.ID].View, view)
	}
	definitionBefore := wf.Graph()

	renamed, err := h.svc.UpdateWorkflow(ctx, wf.ID, wftypes.UpdateWorkflowRequest{Name: "Renamed", Version: &wf.UpdatedAt})
	if err != nil {
		t.Fatalf("rename without a view: %v", err)
	}
	if !reflect.DeepEqual(renamed.View, view) {
		t.Fatalf("a save without a view dropped the stored one: %v", renamed.View)
	}

	moved := map[string]any{"viewport": map[string]any{"x": 0.0, "y": 0.0, "zoom": 2.0}}
	panned, err := h.svc.UpdateWorkflow(ctx, wf.ID, wftypes.UpdateWorkflowRequest{Name: "Renamed", Version: &renamed.UpdatedAt, View: moved})
	if err != nil {
		t.Fatalf("save a new view: %v", err)
	}
	if !reflect.DeepEqual(panned.View, moved) {
		t.Fatalf("view = %v, want the new one %v", panned.View, moved)
	}
	if got := panned.Graph(); !reflect.DeepEqual(got, definitionBefore) {
		t.Fatalf("moving the viewport changed the definition: %+v -> %+v", definitionBefore, got)
	}
}

func erpEventNode(event string) wftypes.Node {
	return wftypes.Node{ID: "trigger", Type: "receive-erp-event", Inputs: []wftypes.Parameter{
		{Name: "eventName", Type: "string", Value: event},
	}}
}

// The trigger column says what the graph's trigger node does, whatever the
// client sent: record pages find event workflows by it, as they find the
// seeded ones, and the scheduler and trigger rows follow it.
func TestSave_TriggerColumnFollowsTheGraph(t *testing.T) {
	h := newLifecycleHarness(0)
	ctx := lifecycleCtx("owner-1")

	wf, err := h.svc.CreateWorkflow(ctx, wftypes.CreateWorkflowRequest{
		Name: "Welcome customers", Trigger: wftypes.TriggerManual,
		Nodes: []wftypes.Node{erpEventNode("customer.created")},
	})
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	if got := h.repo.workflows[wf.ID].Trigger; got != "customer.created" {
		t.Fatalf("created trigger column = %q, want the event of the trigger step", got)
	}

	// The designer saves the graph with a new event.
	edited, err := h.svc.UpdateWorkflow(ctx, wf.ID, wftypes.UpdateWorkflowRequest{
		Name: "Welcome customers", Version: &wf.UpdatedAt, Trigger: wftypes.TriggerManual,
		Nodes: []wftypes.Node{erpEventNode("customer.updated")},
	})
	if err != nil {
		t.Fatalf("UpdateWorkflow: %v", err)
	}
	if got := h.repo.workflows[wf.ID].Trigger; got != "customer.updated" {
		t.Fatalf("saved trigger column = %q, want customer.updated", got)
	}

	// A row stored before this rule is corrected by its next save, a rename too.
	h.repo.workflows[wf.ID].Trigger = wftypes.TriggerManual
	if _, err := h.svc.UpdateWorkflow(ctx, wf.ID, wftypes.UpdateWorkflowRequest{
		Name: "Welcome new customers", Version: &edited.UpdatedAt,
	}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if got := h.repo.workflows[wf.ID].Trigger; got != "customer.updated" {
		t.Fatalf("trigger column after a rename = %q, want it back in line with the graph", got)
	}

	// Switching the trigger step to a schedule moves the column, and the scheduler with it.
	current := h.repo.workflows[wf.ID].UpdatedAt
	if _, err := h.svc.UpdateWorkflow(ctx, wf.ID, wftypes.UpdateWorkflowRequest{
		Name: "Welcome new customers", Version: &current,
		Nodes: []wftypes.Node{scheduleNode("trigger", "0 9 * * *")},
	}); err != nil {
		t.Fatalf("switch to a schedule: %v", err)
	}
	if got := h.repo.workflows[wf.ID].Trigger; got != wftypes.TriggerScheduled {
		t.Fatalf("trigger column = %q, want scheduled", got)
	}
}

type unreadableRevisions struct{ db.Pool }

func (unreadableRevisions) QueryRow(context.Context, string, ...any) pgx.Row { return failedRow{} }

type failedRow struct{}

func (failedRow) Scan(...any) error { return errors.New("connection reset") }

// A published workflow whose published version cannot be loaded does not run
// its draft instead. It can still be turned off.
func TestSetEnabled_NeverPutsTheDraftLiveForAPublishedWorkflow(t *testing.T) {
	h := newLifecycleHarness(0)
	h.svc.cfg.Revs = coderevision.NewStore(unreadableRevisions{}, nil)
	ctx := lifecycleCtx("owner-1")
	wf, err := h.svc.CreateWorkflow(ctx, scheduledRequest("*/5 * * * *"))
	if err != nil {
		t.Fatal(err)
	}
	h.repo.workflows[wf.ID].PublishedRevisionID = "rev-1"

	h.triggerActive[wf.ID] = false
	if _, err := h.svc.SetEnabled(ctx, wf.ID, true, nil); err == nil || h.triggerActive[wf.ID] {
		t.Fatalf("the draft went live (active %v), err %v", h.triggerActive[wf.ID], err)
	}
	h.triggerActive[wf.ID] = true
	if _, err := h.svc.SetEnabled(ctx, wf.ID, false, nil); err != nil || h.triggerActive[wf.ID] {
		t.Fatalf("turning it off: active %v, err %v", h.triggerActive[wf.ID], err)
	}
}
