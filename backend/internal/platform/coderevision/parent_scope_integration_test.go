//go:build integration

package coderevision

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCodeRevisionParentScopeOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)

	tenantA, tenantB := uuid.NewString(), uuid.NewString()
	companyA, companyB := "co-"+uuid.NewString(), "co-"+uuid.NewString()
	for _, tenantID := range []string{tenantA, tenantB} {
		if _, err := tx.Exec(ctx, `INSERT INTO tenants (id,name) VALUES ($1::uuid,$1)`, tenantID); err != nil {
			t.Fatal(err)
		}
	}
	for _, companyID := range []string{companyA, companyB} {
		if _, err := tx.Exec(ctx, `INSERT INTO companies (id,tenant_id,name,currency) VALUES ($1,$2::uuid,$1,'EGP')`, companyID, tenantA); err != nil {
			t.Fatal(err)
		}
	}
	insert := func(queryCtx context.Context, id, scope, tenantID, companyID, resourceType, resourceID string, number int) error {
		_, err := postgres.Querier(queryCtx, pool).Exec(queryCtx, `
			INSERT INTO code_revisions (id,tenant_id,company_id,scope_level,resource_type,resource_id,revision_number)
			VALUES ($1,$2::uuid,$3,$4,$5,$6,$7)`,
			id, nullableScopeID(tenantID), nullableScopeID(companyID), scope, resourceType, resourceID, number)
		return err
	}
	link := func(queryCtx context.Context, id, parentID string) error {
		_, err := postgres.Querier(queryCtx, pool).Exec(queryCtx,
			`UPDATE code_revisions SET parent_revision_id=$1 WHERE id=$2`, parentID, id)
		return err
	}
	expectCode := func(label, code string, run func(context.Context) error) {
		t.Helper()
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = sp.Rollback(context.Background()) }()
		err = run(db.ContextWithTx(ctx, sp))
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != code {
			t.Fatalf("%s: got %v, want PostgreSQL %s", label, err, code)
		}
	}

	platformA, platformB := uuid.NewString(), uuid.NewString()
	for i, id := range []string{platformA, platformB} {
		if err := insert(ctx, id, "platform", "", "", "platform_workflow_template", "platform-template", i+1); err != nil {
			t.Fatal(err)
		}
	}
	if err := link(ctx, platformB, platformA); err != nil {
		t.Fatalf("platform parent: %v", err)
	}
	tenantA1, tenantA2, tenantB1 := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, row := range []struct {
		id, tenantID string
		number       int
	}{
		{tenantA1, tenantA, 1}, {tenantA2, tenantA, 2}, {tenantB1, tenantB, 1},
	} {
		if err := insert(ctx, row.id, "tenant", row.tenantID, "", "tenant_workflow_template", "tenant-template", row.number); err != nil {
			t.Fatal(err)
		}
	}
	expectCode("cross-tenant parent", "23503", func(c context.Context) error { return link(c, tenantA2, tenantB1) })
	if err := link(ctx, tenantA2, tenantA1); err != nil {
		t.Fatalf("tenant parent: %v", err)
	}
	companyA1, companyA2, companyA3, companyB1, otherResource := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, row := range []struct {
		id, companyID, resourceID string
		number                    int
	}{
		{companyA1, companyA, "workflow-1", 1}, {companyA2, companyA, "workflow-1", 2},
		{companyA3, companyA, "workflow-1", 3}, {companyB1, companyB, "workflow-1", 1},
		{otherResource, companyA, "workflow-2", 1},
	} {
		if err := insert(ctx, row.id, "company", tenantA, row.companyID, "workflow", row.resourceID, row.number); err != nil {
			t.Fatal(err)
		}
	}
	expectCode("cross-company parent", "23503", func(c context.Context) error { return link(c, companyA2, companyB1) })
	expectCode("cross-resource parent", "23503", func(c context.Context) error { return link(c, companyA2, otherResource) })
	expectCode("future parent", "23503", func(c context.Context) error { return link(c, companyA2, companyA3) })
	expectCode("self parent", "23503", func(c context.Context) error { return link(c, companyA2, companyA2) })
	if err := link(ctx, companyA2, companyA1); err != nil {
		t.Fatalf("company parent: %v", err)
	}
	expectCode("immutable parent", "23503", func(c context.Context) error { return link(c, companyA2, companyA3) })
	expectCode("immutable number", "23503", func(c context.Context) error {
		_, err := postgres.Querier(c, pool).Exec(c, `UPDATE code_revisions SET revision_number=9 WHERE id=$1`, companyA1)
		return err
	})
	expectCode("malformed tenant scope", "23514", func(c context.Context) error {
		return insert(c, uuid.NewString(), "tenant", tenantA, companyA, "tenant_workflow_template", "bad-scope", 1)
	})
}
