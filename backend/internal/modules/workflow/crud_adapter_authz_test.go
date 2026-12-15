package workflow

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// principal decides whose permissions a run's ERP nodes use.
func TestERPAdapterPrincipal(t *testing.T) {
	f := newAdapterFixture(t, probeAuthz())

	signedIn := userCtx("u1", "manager")
	pctx, subject, err := f.adapter.principal(signedIn)
	if err != nil || subject != "workflow run" || tenant.FromContext(pctx).UserID != "u1" {
		t.Fatalf("a signed-in user keeps their own identity: subject %q scope %#v err %v", subject, tenant.FromContext(pctx), err)
	}

	// A run pinned to a role (an internal job) keeps it and is not upgraded to
	// the workflow owner.
	pinned := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "platform_admin"})
	pctx, _, err = f.adapter.principal(nodes.WithActingUser(pinned, "owner-manager"))
	if err != nil || tenant.FromContext(pctx).Role != "platform_admin" || tenant.FromContext(pctx).UserID != "" {
		t.Fatalf("a run pinned to a role must not be upgraded to its owner, got %#v err %v", tenant.FromContext(pctx), err)
	}

	pctx, subject, err = f.adapter.principal(ownerCtx("owner-rep"))
	if err != nil || subject != "workflow owner" {
		t.Fatalf("an automated run acts as its owner: subject %q err %v", subject, err)
	}
	if scope := tenant.FromContext(pctx); scope.UserID != "owner-rep" || scope.Role != "rep" || scope.TenantID != "t1" || scope.CompanyID != "c1" {
		t.Fatalf("the owner context must carry the owner's own role in the run's company, got %#v", scope)
	}

	system := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, _, err := f.adapter.principal(system); !apperr.IsForbidden(err) {
		t.Fatalf("a run with neither a user nor an owner must be refused, got %v", err)
	}
	// An owner who lost their role is refused in plain words that name the
	// workflow and say what to do, not with a raw permission error.
	_, _, err = f.adapter.principal(nodes.WithWorkflowName(ownerCtx("removed-user"), "Low stock alert"))
	if !apperr.IsForbidden(err) || !strings.Contains(err.Error(), `The owner of workflow "Low stock alert" can no longer act in this company`) ||
		!strings.Contains(err.Error(), "duplicate the workflow") {
		t.Fatalf("an owner who lost their role must be refused with the workflow named and a next step, got %v", err)
	}
	if _, _, err := f.adapter.principal(ownerCtx("removed-user")); !strings.Contains(err.Error(), "The owner of this workflow") {
		t.Fatalf("without a name the refusal still reads as a sentence, got %v", err)
	}
}
