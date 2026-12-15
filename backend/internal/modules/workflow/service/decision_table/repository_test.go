package decision_table

import (
	"context"
	"errors"
	"testing"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestListDecisionTables_EmptyCompanyIDReturnsEmptyWithoutQuery(t *testing.T) {
	store := &Store{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})

	out, err := store.ListDecisionTables(ctx, "sales.discount_approval")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Fatalf("expected empty slice, got %v", out)
	}
}

func TestGetDecisionTable_EmptyCompanyIDReturnsNotFoundWithoutQuery(t *testing.T) {
	store := &Store{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})

	_, err := store.GetDecisionTable(ctx, "dt-1")
	if err == nil {
		t.Fatal("expected not found for empty company_id")
	}
	if !errors.Is(err, workflowrepo.NotFound()) {
		t.Fatalf("expected NotFound, got %v", err)
	}
}

func TestListAllDecisionTables_EmptyCompanyIDReturnsEmptyWithoutQuery(t *testing.T) {
	store := &Store{}

	out, err := store.ListAllDecisionTables(context.Background(), "tenant-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Fatalf("expected empty slice, got %v", out)
	}
}
