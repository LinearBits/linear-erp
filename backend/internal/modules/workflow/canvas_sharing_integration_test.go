//go:build integration

package workflow

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Sharing over the real schema. A collaborator is a user of the tenant and is
// stored under that user's id: workflow_collaborators.user_id references
// users. Adding one used to store "email:<address>", which the foreign key
// refuses, so nobody could be invited. The whole test runs in a transaction
// that is rolled back.
func TestSharing_CollaboratorsAreTenantUsers_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	base, cancel := context.WithTimeout(tenant.BypassContext(context.Background()), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, base)
	tx, err := pool.Begin(base)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	tenantID, companyID := uuid.NewString(), "share-"+uuid.NewString()
	owner, collab := uuid.NewString(), uuid.NewString()
	collabEmail := "Share.Collab+" + collab + "@Test.local"
	// The owner administers the company; the collaborator is a manager, who
	// may edit workflows but holds no workflow manage permission.
	asRole := func(user, role string) context.Context {
		scope := tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: user, Role: role}
		return db.ContextWithTx(tenant.WithScope(base, scope), tx)
	}
	as := func(user string) context.Context { return asRole(user, "manager") }
	ctx := asRole(owner, "tenant_admin")
	if _, err := tx.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Sharing test')`, tenantID); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Sharing test', 'USD')`,
		companyID, tenantID); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1, $3, $4, 'x'), ($2, $3, $5, 'x')`,
		owner, collab, tenantID, "share-owner-"+owner+"@test.local", collabEmail); err != nil {
		t.Fatalf("insert users: %v", err)
	}
	// The collaborator works in the workflow's company; a user of another
	// company of the tenant does not and is refused.
	other := uuid.NewString()
	otherEmail := "share-other-" + other + "@test.local"
	if _, err := tx.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, 'x')`,
		other, tenantID, otherEmail); err != nil {
		t.Fatalf("insert other user: %v", err)
	}
	otherCompany := "share-other-" + uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Other company', 'USD')`,
		otherCompany, tenantID); err != nil {
		t.Fatalf("insert other company: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_roles (id, tenant_id, company_id, member_id, role_type, is_active)
		VALUES ($1, $3, $4, $2, 'cashier', true), ($5, $3, $7, $6, 'cashier', true)`,
		uuid.NewString(), collab, tenantID, companyID, uuid.NewString(), other, otherCompany); err != nil {
		t.Fatalf("insert roles: %v", err)
	}

	repo := NewRepository(pool)
	svc := &Service{repo: repo}
	now := time.Now()
	wf := &wftypes.Workflow{
		ID: uuid.NewString(), Name: "shared", Trigger: wftypes.TriggerManual,
		TenantID: tenantID, CompanyID: companyID, CreatedBy: owner, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateWorkflow(ctx, wf); err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	if _, err := svc.AddShareCollaborator(ctx, wf.ID, "nobody-"+collab+"@test.local", "viewer"); apperr.ToCode(err) != apperr.CodeBadRequest {
		t.Fatalf("an email of no tenant user must be refused, got %v", err)
	}
	if _, err := svc.AddShareCollaborator(ctx, wf.ID, otherEmail, "viewer"); apperr.ToCode(err) != apperr.CodeBadRequest {
		t.Fatalf("a user of another company must be refused, got %v", err)
	}
	// The address is matched whatever its case.
	settings, err := svc.AddShareCollaborator(ctx, wf.ID, strings.ToLower(collabEmail), "viewer")
	if err != nil {
		t.Fatalf("add collaborator: %v", err)
	}
	if len(settings.Members) != 1 || settings.Members[0].UserID != collab || settings.Members[0].Role != "viewer" {
		t.Fatalf("the collaborator must be listed under the user's id as viewer, got %+v", settings.Members)
	}

	// The owner is never made a collaborator: a row could only lower their rights.
	if _, err := svc.AddShareCollaborator(ctx, wf.ID, "share-owner-"+owner+"@test.local", "viewer"); apperr.ToCode(err) != apperr.CodeBadRequest {
		t.Fatalf("adding the owner as a collaborator must be refused, got %v", err)
	}

	// A link opens the workflow only while it is public.
	if _, err := svc.SetShareLink(ctx, wf.ID, true, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("a link on a workflow that is not public must be refused, got %v", err)
	}
	if _, err := svc.SetShareVisibility(ctx, wf.ID, "public"); err != nil {
		t.Fatalf("share publicly: %v", err)
	}
	// The viewer may not change sharing and is not handed the link token,
	// whatever their role lets them do with other workflows.
	if settings, err = svc.SetShareLink(ctx, wf.ID, true, nil); err != nil || settings.ShareLink == "" {
		t.Fatalf("the owner enables the link and reads its token: link=%q err=%v", settings.ShareLink, err)
	}
	if _, err := svc.SetShareVisibility(as(collab), wf.ID, "team"); apperr.ToCode(err) != apperr.CodeForbidden {
		t.Fatalf("a viewer must not change sharing, got %v", err)
	}
	// Who may change the workflow itself: a viewer may not, nor a colleague
	// who merely sees it; the owner and the company's administrators may.
	stored, err := repo.GetWorkflow(ctx, wf.ID)
	if err != nil {
		t.Fatalf("read workflow: %v", err)
	}
	if err := svc.mayChangeWorkflow(as(collab), stored); apperr.ToCode(err) != apperr.CodeForbidden {
		t.Fatalf("a viewer must not change the workflow, got %v", err)
	}
	if err := svc.mayChangeWorkflow(as(other), stored); apperr.ToCode(err) != apperr.CodeForbidden {
		t.Fatalf("a colleague who is not a collaborator must not change the workflow, got %v", err)
	}
	if err := svc.mayChangeWorkflow(ctx, stored); err != nil {
		t.Fatalf("the owner changes the workflow: %v", err)
	}
	if err := svc.mayChangeWorkflow(asRole(other, "company_admin"), stored); err != nil {
		t.Fatalf("a company administrator changes any workflow: %v", err)
	}
	if seen, err := svc.GetShareSettings(as(collab), wf.ID); err != nil || !seen.LinkEnabled || seen.ShareLink != "" {
		t.Fatalf("a viewer learns the link exists but not its token: %+v err=%v", seen, err)
	}

	// Inviting the same user again changes the role; it does not add a member.
	if settings, err = svc.AddShareCollaborator(ctx, wf.ID, collabEmail, "editor"); err != nil ||
		len(settings.Members) != 1 || settings.Members[0].Role != "editor" {
		t.Fatalf("re-inviting must re-role the one member: %+v err=%v", settings.Members, err)
	}
	if seen, err := svc.GetShareSettings(as(collab), wf.ID); err != nil || seen.ShareLink == "" {
		t.Fatalf("an editor reads the link token: %+v err=%v", seen, err)
	}
	// An editor changes the workflow, but sharing stays with the owner.
	if err := svc.mayChangeWorkflow(as(collab), stored); err != nil {
		t.Fatalf("an editor changes the workflow: %v", err)
	}
	if _, err := svc.AddShareCollaborator(as(collab), wf.ID, otherEmail, "editor"); apperr.ToCode(err) != apperr.CodeForbidden {
		t.Fatalf("an editor must not add collaborators, got %v", err)
	}
	// A workflow that stops being public loses its link, token included.
	token := settings.ShareLink
	if settings, err = svc.SetShareVisibility(ctx, wf.ID, "team"); err != nil || settings.LinkEnabled || settings.ShareLink != "" {
		t.Fatalf("leaving public must revoke the link: %+v err=%v", settings, err)
	}
	if _, err := svc.SetShareVisibility(ctx, wf.ID, "public"); err != nil {
		t.Fatalf("share publicly again: %v", err)
	}
	if settings, err = svc.SetShareLink(ctx, wf.ID, true, nil); err != nil || settings.ShareLink == "" || settings.ShareLink == token {
		t.Fatalf("sharing publicly again must mint a new link: %q (old %q) err=%v", settings.ShareLink, token, err)
	}

	// The listed member id is what the role and removal routes take.
	if settings, err = svc.UpdateShareCollaborator(ctx, wf.ID, settings.Members[0].UserID, "viewer"); err != nil ||
		len(settings.Members) != 1 || settings.Members[0].Role != "viewer" {
		t.Fatalf("update role: %+v err=%v", settings.Members, err)
	}
	if settings, err = svc.RemoveShareCollaborator(ctx, wf.ID, collab); err != nil || len(settings.Members) != 0 {
		t.Fatalf("remove collaborator: %+v err=%v", settings.Members, err)
	}
}
