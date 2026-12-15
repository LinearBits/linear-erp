package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// onlyCustomers grants the customer permission and nothing else.
type onlyCustomers struct{ authztest.DenyAll }

func (onlyCustomers) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == "customer" {
		return nil
	}
	return apperr.Forbidden("no " + resource + " permission")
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
	deps := customersPushDeps(repo)
	deps.Registry.Register(plugincaps.CapAuthorization, onlyCustomers{})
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
