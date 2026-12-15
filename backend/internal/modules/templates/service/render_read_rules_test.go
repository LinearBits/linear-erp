package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/templates/repository"
	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// clerkAuthz is the real authorization with a role's field rules (hidden
// fields per entity) and, when noCustomers, no right to view customers.
type clerkAuthz struct {
	plugincaps.AuthorizationPort
	hidden      map[string]string
	noCustomers bool
}

func (a clerkAuthz) CheckPermission(ctx context.Context, resource, action string) error {
	if a.noCustomers && strings.EqualFold(resource, "customer") {
		return apperr.Forbidden("no customers")
	}
	return a.AuthorizationPort.CheckPermission(ctx, resource, action)
}

func (a clerkAuthz) StripReadRestrictedFields(_ context.Context, entity string, item map[string]any) map[string]any {
	out := make(map[string]any, len(item))
	for k, v := range item {
		if a.hidden[entity] != k {
			out[k] = v
		}
	}
	return out
}

func printAs(t *testing.T, authz plugincaps.AuthorizationPort) string {
	t.Helper()
	repo, _ := newRenderFixture(t)
	repo.Seed("Customer", map[string]any{"id": "cust-2", "tenant_id": "t1", "company_id": "c1", "full_name": "Omar Saleh",
		"email": "omar@example.com", "tax_id": "TX-998877"})
	repo.Seed("Invoice", map[string]any{"id": "inv-2", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-2",
		"customer_id": "cust-2", "customer_name": "Omar Saleh", "currency": "EGP", "total": 10.0, "status": "sent",
		"notes": "Discount approved because he is the manager's brother"})
	reg := pluginkit.NewServiceRegistry()
	port := crud.NewCRUDPort(repo)
	reg.Register(plugincaps.CapAuthorization, authz)
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: reg}), noPartials{repository.NewRepository(nil, port)}, templateengine.NewPartialRegistry())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	got, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-2"})
	if err != nil {
		t.Fatal(err)
	}
	return got.HTML
}

// A printout shows what the caller may read, as the document's and the
// customer's own views do: it used to print every stored field of both.
func TestRenderDocument_FollowsTheRolesReadRules(t *testing.T) {
	rbac := authztest.RealAuthorizationPort()

	all := printAs(t, clerkAuthz{AuthorizationPort: rbac})
	for _, want := range []string{"Omar Saleh", "brother", "TX-998877", "omar@example.com"} {
		if !strings.Contains(all, want) {
			t.Fatalf("full-access printout lacks %q:\n%s", want, all)
		}
	}

	hidden := printAs(t, clerkAuthz{AuthorizationPort: rbac, hidden: map[string]string{"Invoice": "notes", "Customer": "tax_id"}})
	if strings.Contains(hidden, "brother") || strings.Contains(hidden, "TX-998877") {
		t.Fatalf("printout shows fields the role may not read:\n%s", hidden)
	}
	if !strings.Contains(hidden, "Omar Saleh") || !strings.Contains(hidden, "omar@example.com") {
		t.Fatalf("printout lost fields the role may read:\n%s", hidden)
	}

	noCustomers := printAs(t, clerkAuthz{AuthorizationPort: rbac, noCustomers: true})
	if strings.Contains(noCustomers, "omar@example.com") || strings.Contains(noCustomers, "TX-998877") {
		t.Fatalf("printout read the customer record for a role that may not view customers:\n%s", noCustomers)
	}
	if !strings.Contains(noCustomers, "Omar Saleh") {
		t.Fatalf("printout lost the name the invoice carries:\n%s", noCustomers)
	}
}
