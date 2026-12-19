package knowledge

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A live document without owner_id is a knowledge-base article or an entity
// attachment, not an orphaned upload: only soft-deleted documents are purged.
func TestPurgeDeletedDocuments_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)

	_, _ = db.Exec(ctx, `DELETE FROM document_versions WHERE id LIKE 'test-version-%'`)
	_, _ = db.Exec(ctx, `DELETE FROM documents WHERE id LIKE 'test-doc-%'`)
	tenantID := uuid.NewString()
	companyID := "test-company-" + uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Retention test tenant')`, tenantID); err != nil {
		t.Fatalf("insert test tenant: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = db.Exec(cleanupCtx, `DELETE FROM document_versions WHERE id LIKE 'test-version-%'`)
		_, _ = db.Exec(cleanupCtx, `DELETE FROM documents WHERE id LIKE 'test-doc-%'`)
		_, _ = db.Exec(cleanupCtx, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	if _, err := db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Retention test company', 'USD')`, companyID, tenantID); err != nil {
		t.Fatalf("insert test company: %v", err)
	}

	oldCutoff := time.Now().UTC().AddDate(0, 0, -35)
	_, err := db.Exec(ctx, `
		INSERT INTO documents (id, tenant_id, company_id, owner_id, title, status, created_at, deleted_at)
		VALUES ('test-doc-orphan-old', $1, $2, NULL, 'Old ownerless doc', 'active', $3, NULL)
	`, tenantID, companyID, oldCutoff)
	if err != nil {
		t.Fatalf("insert old orphan doc: %v", err)
	}
	_, err = db.Exec(ctx, `
		INSERT INTO document_versions (id, tenant_id, company_id, document_id, version_number, content, created_at)
		VALUES ('test-version-orphan-old', $1, $2, 'test-doc-orphan-old', '1', '{}'::jsonb, $3)
	`, tenantID, companyID, oldCutoff)
	if err != nil {
		t.Fatalf("insert old orphan doc version: %v", err)
	}

	newCutoff := time.Now().UTC().AddDate(0, 0, -10)
	_, err = db.Exec(ctx, `
		INSERT INTO documents (id, tenant_id, company_id, owner_id, title, status, created_at, deleted_at)
		VALUES ('test-doc-orphan-new', $1, $2, NULL, 'New ownerless doc', 'active', $3, NULL)
	`, tenantID, companyID, newCutoff)
	if err != nil {
		t.Fatalf("insert new orphan doc: %v", err)
	}
	_, err = db.Exec(ctx, `
		INSERT INTO document_versions (id, tenant_id, company_id, document_id, version_number, content, created_at)
		VALUES ('test-version-orphan-new', $1, $2, 'test-doc-orphan-new', '1', '{}'::jsonb, $3)
	`, tenantID, companyID, newCutoff)
	if err != nil {
		t.Fatalf("insert new orphan doc version: %v", err)
	}

	_, err = db.Exec(ctx, `
		INSERT INTO documents (id, tenant_id, company_id, owner_id, title, status, created_at, deleted_at)
		VALUES ('test-doc-softdeleted-old', $1, $2, NULL, 'Old SoftDeleted Doc', 'active', $3, $3)
	`, tenantID, companyID, oldCutoff)
	if err != nil {
		t.Fatalf("insert old soft deleted doc: %v", err)
	}
	_, err = db.Exec(ctx, `
		INSERT INTO document_versions (id, tenant_id, company_id, document_id, version_number, content, created_at)
		VALUES ('test-version-softdeleted-old', $1, $2, 'test-doc-softdeleted-old', '1', '{}'::jsonb, $3)
	`, tenantID, companyID, oldCutoff)
	if err != nil {
		t.Fatalf("insert old soft deleted doc version: %v", err)
	}

	if err := PurgeDeletedDocuments(ctx, db, 30); err != nil {
		t.Fatalf("PurgeDeletedDocuments failed: %v", err)
	}

	for _, tc := range []struct {
		query string
		want  int
	}{
		{"SELECT COUNT(*) FROM documents WHERE id = 'test-doc-orphan-old'", 1},
		{"SELECT COUNT(*) FROM document_versions WHERE id = 'test-version-orphan-old'", 1},
		{"SELECT COUNT(*) FROM documents WHERE id = 'test-doc-orphan-new'", 1},
		{"SELECT COUNT(*) FROM document_versions WHERE id = 'test-version-orphan-new'", 1},
		{"SELECT COUNT(*) FROM documents WHERE id = 'test-doc-softdeleted-old'", 0},
		{"SELECT COUNT(*) FROM document_versions WHERE id = 'test-version-softdeleted-old'", 0},
	} {
		var count int
		if err := db.QueryRow(ctx, tc.query).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != tc.want {
			t.Errorf("%s = %d, want %d", tc.query, count, tc.want)
		}
	}
}
