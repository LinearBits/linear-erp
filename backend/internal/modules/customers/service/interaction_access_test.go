package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// onlyCustomers grants the customer permission and nothing else.
type onlyCustomers struct{ authztest.DenyAll }

func (onlyCustomers) CheckPermission(_ context.Context, resource, _ string) error {
	if strings.EqualFold(resource, "customer") {
		return nil
	}
	return apperr.Forbidden("no " + resource + " permission")
}

// PassesDataScope reaches the customers of every branch but the south one.
func (onlyCustomers) PassesDataScope(_ context.Context, _ string, row map[string]any) bool {
	return row["branch_id"] != "south"
}

// notesDeps are the dependencies of a service that keeps notes about the given
// customers for a caller of authz.
func notesDeps(repo *testutil.MockEntityRepository, authz plugincaps.AuthorizationPort, customers ...map[string]any) pluginkit.ServiceDeps {
	entitypolicy.RegisterEntitySupport("Customer", entitypolicy.SupportImplemented)
	for _, c := range customers {
		c["tenant_id"], c["company_id"] = "tenant-test", "company-test"
	}
	repo.Seed("Customer", customers...)
	deps := customersPushDeps(repo)
	deps.Registry.Register(plugincaps.CapAuthorization, authz)
	return deps
}

type namedUsers struct{ plugincaps.UserLookupPort }

func (namedUsers) FindByID(_ context.Context, id string) (map[string]any, error) {
	return map[string]any{"id": id, "full_name": "Mona Ali"}, nil
}

// A note is signed with the signed-in user's name, and notes about employees
// and suppliers need those modules' permissions, not just the customer one.
func TestInteractions_SignedByTheUserAndGatedByEntity(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := testutil.NewMockEntityRepository()
	deps := notesDeps(repo, onlyCustomers{}, map[string]any{"id": "cust-1", "branch_id": "north"}, map[string]any{"id": "cust-2", "branch_id": "south"})
	deps.Registry.Register(plugincaps.CapUserLookup, namedUsers{})
	svc := NewService(deps)

	out, err := svc.LogInteraction(ctx, types.LogInteractionRequest{EntityType: "customer", EntityID: "cust-1", Channel: "call", Body: "called"})
	if err != nil || out.Interaction.PerformedByName != "Mona Ali" {
		t.Fatalf("logged %+v (%v), want it signed Mona Ali", out, err)
	}
	for _, entityType := range []string{"employee", "supplier"} {
		if _, err := svc.LogInteraction(ctx, types.LogInteractionRequest{EntityType: entityType, EntityID: "x-1", Body: "note"}); !apperr.IsForbidden(err) {
			t.Fatalf("log a %s note: %v, want forbidden", entityType, err)
		}
		if _, err := svc.ListInteractions(ctx, types.ListInteractionsRequest{EntityType: entityType, EntityID: "x-1"}); !apperr.IsForbidden(err) {
			t.Fatalf("list %s notes: %v, want forbidden", entityType, err)
		}
	}
	for _, id := range []string{"cust-2", "missing"} {
		if _, err := svc.LogInteraction(ctx, types.LogInteractionRequest{EntityType: "customer", EntityID: id, Body: "note"}); !apperr.IsNotFound(err) {
			t.Fatalf("log a note about customer %s: %v, want not found", id, err)
		}
		if _, err := svc.ListInteractions(ctx, types.ListInteractionsRequest{EntityType: "customer", EntityID: id}); !apperr.IsNotFound(err) {
			t.Fatalf("list the notes about customer %s: %v, want not found", id, err)
		}
	}
	if stored, _ := repo.Count(ctx, "CustomerInteraction", nil); stored != 1 {
		t.Fatalf("%d notes are stored, want the one about the customer in reach", stored)
	}
	if _, err := svc.ListInteractions(ctx, types.ListInteractionsRequest{}); err == nil {
		t.Fatal("listing every entity's notes at once was allowed")
	}
}

// hidesCreditLimit lets the caller read every customer field but the limit.
type hidesCreditLimit struct{ onlyCustomers }

func (hidesCreditLimit) StripReadRestrictedFields(_ context.Context, _ string, row map[string]any) map[string]any {
	delete(row, "credit_limit")
	return row
}

// getCustomer leaves out fields the caller's role may not read.
func TestGetCustomerVisible_LeavesOutHiddenFields(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "tenant-test", "company_id": "company-test", "full_name": "Ali", "credit_limit": 5000.0})
	deps := customersPushDeps(repo)
	deps.Registry.Register(plugincaps.CapAuthorization, hidesCreditLimit{})
	svc := NewService(deps)
	out, err := svc.GetCustomerVisible(ctx, types.GetCustomerRequest{ID: "cust-1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, shown := out.Customer["credit_limit"]; shown || out.Customer["full_name"] != "Ali" {
		t.Fatalf("customer = %+v", out.Customer)
	}
}
