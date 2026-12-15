//go:build integration

package crud

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestEntityRevisionRollbackScopeOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	tenantA, tenantB := uuid.NewString(), uuid.NewString()
	companyA, companyB := "co-"+uuid.NewString(), "co-"+uuid.NewString()
	for _, row := range []struct {
		id, name string
	}{
		{tenantA, "Revision Tenant A"}, {tenantB, "Revision Tenant B"},
	} {
		if _, err := tx.Exec(ctx, `INSERT INTO tenants (id,name) VALUES ($1::uuid,$2)`, row.id, row.name); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []struct {
		id, tenant string
	}{
		{companyA, tenantA}, {companyB, tenantA},
	} {
		if _, err := tx.Exec(ctx, `INSERT INTO companies (id,tenant_id,name,currency) VALUES ($1,$2::uuid,$1,'EGP')`, row.id, row.tenant); err != nil {
			t.Fatal(err)
		}
	}

	insert := func(id, tenantID string, companyID any, entityName, entityID string, rollbackID any) error {
		_, err := tx.Exec(ctx, `INSERT INTO entity_revisions (id,tenant_id,company_id,entity_name,entity_id,rollback_from_id)
			VALUES ($1,$2::uuid,$3,$4,$5,$6)`, id, tenantID, companyID, entityName, entityID, rollbackID)
		return err
	}
	sharedParent, companyParent := uuid.NewString(), uuid.NewString()
	if err := insert(sharedParent, tenantA, nil, "Product", "product-1", nil); err != nil {
		t.Fatal(err)
	}
	if err := insert(companyParent, tenantA, companyA, "Product", "product-1", nil); err != nil {
		t.Fatal(err)
	}
	if err := insert(uuid.NewString(), tenantA, nil, "Product", "product-1", sharedParent); err != nil {
		t.Fatalf("tenant-wide rollback: %v", err)
	}
	if err := insert(uuid.NewString(), tenantA, companyA, "Product", "product-1", companyParent); err != nil {
		t.Fatalf("company rollback: %v", err)
	}

	expectFailure := func(label string, run func() error) {
		t.Helper()
		savepoint, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = savepoint.Rollback(context.Background()) }()
		if err := run(); err == nil {
			t.Fatalf("%s unexpectedly succeeded", label)
		}
	}
	expectInsertFailure := func(label, tenantID string, companyID any, entityName, entityID string, rollbackID any) {
		t.Helper()
		expectFailure(label, func() error {
			_, err := tx.Exec(ctx, `INSERT INTO entity_revisions (id,tenant_id,company_id,entity_name,entity_id,rollback_from_id)
				VALUES ($1,$2::uuid,$3,$4,$5,$6)`, uuid.NewString(), tenantID, companyID, entityName, entityID, rollbackID)
			return err
		})
	}
	expectInsertFailure("tenant-wide to company", tenantA, nil, "Product", "product-1", companyParent)
	expectInsertFailure("wrong company", tenantA, companyB, "Product", "product-1", companyParent)
	expectInsertFailure("wrong tenant", tenantB, nil, "Product", "product-1", sharedParent)
	expectInsertFailure("wrong entity type", tenantA, nil, "Sale", "product-1", sharedParent)
	expectInsertFailure("wrong entity id", tenantA, nil, "Product", "product-2", sharedParent)
	expectFailure("self rollback", func() error {
		id := uuid.NewString()
		_, err := tx.Exec(ctx, `INSERT INTO entity_revisions (id,tenant_id,entity_name,entity_id,rollback_from_id)
			VALUES ($1,$2::uuid,'Product','product-1',$1)`, id, tenantA)
		return err
	})
	expectFailure("revision owner update", func() error {
		_, err := tx.Exec(ctx, `UPDATE entity_revisions SET company_id=$2 WHERE id=$1`, companyParent, companyB)
		return err
	})
}
