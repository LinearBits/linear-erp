package workflowsvc

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestActAs(t *testing.T) {
	system := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c"})
	ctx, principal, err := actAs(system, &wftypes.Workflow{ID: "w", Name: "Low stock alert", CreatedBy: "owner-1"})
	if err != nil || nodes.ActingUser(ctx) != "owner-1" || principal != "owner:owner-1" {
		t.Fatalf("automated run acts as %q / %q (err %v), want owner-1", nodes.ActingUser(ctx), principal, err)
	}
	if got := nodes.WorkflowName(ctx); got != "Low stock alert" {
		t.Fatalf("an owner run carries the workflow's name for its error messages, got %q", got)
	}
	// A workflow without an owner cannot run on its own, and the refusal says
	// which workflow and what to do, not "forbidden".
	_, _, err = actAs(system, &wftypes.Workflow{ID: "w", Name: "Orphan"})
	if !apperr.IsForbidden(err) || !strings.Contains(err.Error(), `workflow "Orphan"`) || !strings.Contains(err.Error(), "Duplicate it") {
		t.Fatalf("an automated run of a workflow without an owner must be refused in plain words, got %v", err)
	}
	user := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c", UserID: "u2", Role: "manager"})
	ctx, principal, err = actAs(user, &wftypes.Workflow{ID: "w", CreatedBy: "owner-1"})
	if err != nil || nodes.ActingUser(ctx) != "" || principal != "user:u2" {
		t.Fatalf("a user-started run keeps the user's permissions, got acting user %q / %q (err %v)", nodes.ActingUser(ctx), principal, err)
	}
	if _, _, err := actAs(user, &wftypes.Workflow{ID: "w"}); err != nil {
		t.Fatalf("a user-started run does not need an owner: %v", err)
	}
	// A caller with a role and no user (an internal job) keeps that role.
	job := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c", Role: "platform_admin"})
	if _, principal, err := actAs(job, &wftypes.Workflow{ID: "w", CreatedBy: "owner-1"}); err != nil || principal != "role:platform_admin" {
		t.Fatalf("a role-only caller acts as its role, got %q (err %v)", principal, err)
	}
	// The entry point decides nothing: a webhook, bot or email payload is
	// data, and the run it starts acts as the workflow owner like a schedule
	// or an ERP event would (the signed secret proved the caller).
	external, principal, err := actAs(system, &wftypes.Workflow{ID: "w", Trigger: wftypes.TriggerHTTPHook, CreatedBy: "owner-1"})
	if err != nil || nodes.ActingUser(external) != "owner-1" || tenant.FromContext(external).Role != "" || principal != "owner:owner-1" {
		t.Fatalf("webhook run role=%q acting=%q principal=%q err=%v, want the owner and no role", tenant.FromContext(external).Role, nodes.ActingUser(external), principal, err)
	}
}

func TestCreateWorkflowRequiresOwner(t *testing.T) {
	repo := newMemoryRepo()
	svc := New(Config{Repo: repo, Exec: stubGraphExecutor{}, SyncTriggers: func(context.Context, *wftypes.Workflow) error { return nil }})
	req := wftypes.CreateWorkflowRequest{Name: "w", Trigger: "manual"}
	system := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c"})
	if _, err := svc.CreateWorkflow(system, req); !apperr.IsBadRequest(err) {
		t.Fatalf("create without a signed-in user: want bad request, got %v", err)
	}
	user := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "00000000-0000-0000-0000-000000000001", CompanyID: "c", UserID: "u1", Role: "manager"})
	wf, err := svc.CreateWorkflow(user, req)
	if err != nil {
		t.Fatal(err)
	}
	if wf.CreatedBy != "u1" || repo.workflows[wf.ID].CreatedBy != "u1" {
		t.Fatalf("owner = %q, want u1", wf.CreatedBy)
	}
}

func TestCreateWorkflowFromTemplatePersistsInitialState(t *testing.T) {
	repo := newMemoryRepo()
	var synced *wftypes.Workflow
	svc := New(Config{Repo: repo, Exec: stubGraphExecutor{}, SyncTriggers: func(_ context.Context, wf *wftypes.Workflow) error {
		copy := *wf
		synced = &copy
		return nil
	}})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "00000000-0000-0000-0000-000000000001", CompanyID: "c", UserID: "u1", Role: "manager"})
	req := wftypes.CreateWorkflowRequest{Name: "Starter", Trigger: "manual"}
	prov := &wftypes.TemplateProvenance{PlatformTemplateID: "platform-1", TenantTemplateID: "tenant-1", SourceVersion: 4}
	wf, err := svc.CreateWorkflowFromTemplate(ctx, req, false, "starter-key", prov)
	if err != nil {
		t.Fatal(err)
	}
	stored := repo.workflows[wf.ID]
	if stored.Enabled || synced == nil || synced.Enabled || stored.TemplateKey != "starter-key" ||
		stored.SourcePlatformTemplateID != "platform-1" || stored.SourceTenantTemplateID != "tenant-1" || stored.SourceTemplateVersion != 4 {
		t.Fatalf("template workflow was not created with its initial state: stored=%+v synced=%+v", stored, synced)
	}
	// The template path takes its initial state from the argument alone.
	contradicting := req
	contradicting.Enabled = boolPtr(false)
	live, err := svc.CreateWorkflowFromTemplate(ctx, contradicting, true, "starter-key", prov)
	if err != nil {
		t.Fatal(err)
	}
	if !repo.workflows[live.ID].Enabled || !synced.Enabled || repo.workflows[live.ID].TemplateKey != "starter-key" {
		t.Fatalf("template workflow asked to start enabled: stored=%+v synced=%+v", repo.workflows[live.ID], synced)
	}
	// A plain create carries no lineage and is enabled only when its request says so.
	plain, err := svc.CreateWorkflow(ctx, req)
	if err != nil || plain.Enabled || repo.workflows[plain.ID].Enabled || repo.workflows[plain.ID].TemplateKey != "" {
		t.Fatalf("normal create changed: workflow=%+v err=%v", plain, err)
	}
	req.Enabled = boolPtr(true)
	plain, err = svc.CreateWorkflow(ctx, req)
	if err != nil || !plain.Enabled || !repo.workflows[plain.ID].Enabled || repo.workflows[plain.ID].TemplateKey != "" {
		t.Fatalf("normal create with enabled=true: workflow=%+v err=%v", plain, err)
	}
}

func TestCreateWorkflow_CRUDStatusAllowlist(t *testing.T) {
	repo := newMemoryRepo()
	svc := New(Config{Repo: repo, Exec: stubGraphExecutor{}, SyncTriggers: func(context.Context, *wftypes.Workflow) error { return nil }})
	user := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "00000000-0000-0000-0000-000000000001", CompanyID: "c", UserID: "u1", Role: "manager"})
	if _, err := svc.CreateWorkflow(user, wftypes.CreateWorkflowRequest{Name: "w", Trigger: "manual", Status: "published"}); err == nil {
		t.Fatal("published status accepted on create")
	}
	wf, err := svc.CreateWorkflow(user, wftypes.CreateWorkflowRequest{Name: "w", Trigger: "manual", Status: "archived"})
	if err != nil || wf.Status != "archived" {
		t.Fatalf("archived create: status=%q err=%v", wf.Status, err)
	}
	if _, err := svc.UpdateWorkflow(user, wf.ID, wftypes.UpdateWorkflowRequest{Name: "w", Status: "published"}); err == nil {
		t.Fatal("published status accepted on update")
	}
}
