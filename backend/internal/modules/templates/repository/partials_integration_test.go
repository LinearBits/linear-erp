//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A partial saved with a description keeps it, a save without one leaves it
// as it was, and a new description replaces it. The description used to be
// dropped on every save.
func TestUpsertPartialStoresDescription(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)

	tn, co := uuid.NewString(), "co-"+uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Partials Tenant')`, tn); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Partials Co', 'EGP')`, co, tn); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(db.NewRLSPool(pool, db.WithBypassPool(pool)), nil)
	save := func(content, description string) {
		t.Helper()
		if err := repo.UpsertPartial(ctx, templateengine.TemplatePartial{
			TenantID: tn, CompanyID: co, Name: "bank_details", Content: content, Description: description,
		}); err != nil {
			t.Fatal(err)
		}
	}
	read := func() templateengine.TemplatePartial {
		t.Helper()
		partials, err := repo.ListPartials(ctx, tn, co)
		if err != nil || len(partials) != 1 {
			t.Fatalf("partials = %v, %v; want one", partials, err)
		}
		return partials[0]
	}

	save("<p>IBAN 1</p>", "The bank account on invoices")
	if got := read(); got.Description != "The bank account on invoices" || got.Content != "<p>IBAN 1</p>" {
		t.Fatalf("saved partial = %+v, want its description", got)
	}
	save("<p>IBAN 2</p>", "")
	if got := read(); got.Description != "The bank account on invoices" || got.Content != "<p>IBAN 2</p>" {
		t.Fatalf("partial saved without a description = %+v, want the description kept", got)
	}
	save("<p>IBAN 3</p>", "Second account")
	if got := read(); got.Description != "Second account" {
		t.Fatalf("partial = %+v, want the new description", got)
	}
}
