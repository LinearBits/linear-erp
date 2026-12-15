package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// templateTx is the ambient transaction a platform template write joins. It
// records the statements and answers the create statement with createdID, or
// with no row when the key is already taken.
type templateTx struct {
	pgx.Tx
	statements []string
	args       [][]any
	createdID  string
}

func (tx *templateTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	tx.statements = append(tx.statements, sql)
	tx.args = append(tx.args, args)
	return pgconn.NewCommandTag("SELECT 1"), nil
}

func (tx *templateTx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	tx.statements = append(tx.statements, sql)
	tx.args = append(tx.args, args)
	return workflowScanFunc(func(dest ...any) error {
		if tx.createdID == "" {
			return pgx.ErrNoRows
		}
		*(dest[0].(*string)) = tx.createdID
		return nil
	})
}

type workflowScanFunc func(dest ...any) error

func (f workflowScanFunc) Scan(dest ...any) error { return f(dest...) }

func TestCreatePlatformLogicTemplate_OneLiveTemplatePerKey(t *testing.T) {
	tests := []struct {
		name       string
		variantKey string
		createdID  string
		wantCode   apperr.Code
	}{
		{name: "free default key is stored", createdID: "stored-id"},
		{name: "taken default key is a conflict", wantCode: apperr.CodeConflict},
		{name: "taken variant key is a conflict", variantKey: "variant:pricing.resolve.simple", wantCode: apperr.CodeConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := &templateTx{createdID: tt.createdID}
			store := NewTemplateStore(&workflowRepoFakePool{})
			tpl := &types.PlatformLogicTemplate{ID: "new-id", LogicKey: "pricing.resolve", VariantKey: tt.variantKey, Name: "Pricing"}

			err := store.CreatePlatformLogicTemplate(db.ContextWithTx(context.Background(), tx), tpl)

			if tt.wantCode != "" {
				if apperr.ToCode(err) != tt.wantCode {
					t.Fatalf("expected %s, got %v", tt.wantCode, err)
				}
				return
			}
			if err != nil || tpl.ID != tt.createdID {
				t.Fatalf("id=%q err=%v", tpl.ID, err)
			}
			if len(tx.statements) != 2 || !strings.Contains(tx.statements[0], "pg_advisory_xact_lock") {
				t.Fatalf("the create must take the key lock first: %q", tx.statements)
			}
			create := tx.statements[1]
			if !strings.Contains(create, "variant_key IS NOT DISTINCT FROM $3::text") {
				t.Fatalf("a NULL variant must match the existing default:\n%s", create)
			}
			if strings.Contains(create, "ON CONFLICT") {
				t.Fatalf("the unique key cannot arbitrate NULL variants:\n%s", create)
			}
			if variant := tx.args[1][2]; variant != nil {
				t.Fatalf("the default template is stored with a NULL variant, got %v", variant)
			}
		})
	}
}

func TestUpdatePlatformLogicTemplate_WritesTheRowByID(t *testing.T) {
	const id = "0b0b7a4e-5a53-4a55-9a52-0d4d6c0e1f10"
	pool := &workflowRepoFakePool{}
	store := NewTemplateStore(pool)
	tpl := &types.PlatformLogicTemplate{ID: id, LogicKey: "pricing.resolve", Name: "Pricing", Version: 2, Status: "published"}

	if err := store.UpdatePlatformLogicTemplate(context.Background(), tpl); err != nil {
		t.Fatal(err)
	}
	if len(pool.execs) != 1 {
		t.Fatalf("execs=%q", pool.execs)
	}
	stmt := pool.execs[0]
	if !strings.HasPrefix(strings.TrimSpace(stmt), "UPDATE platform_logic_templates") || !strings.Contains(stmt, "WHERE id = $1") {
		t.Fatalf("an existing template must be updated in place, not re-inserted:\n%s", stmt)
	}
	if strings.Contains(stmt, "variant_key") || strings.Contains(stmt, "logic_key") {
		t.Fatalf("the key of a template never changes:\n%s", stmt)
	}

	pool.execTag = pgconn.NewCommandTag("UPDATE 0")
	if err := store.UpdatePlatformLogicTemplate(context.Background(), tpl); !errors.Is(err, NotFound()) {
		t.Fatalf("expected not found, got %v", err)
	}
	tpl.ID = "not an id"
	if err := store.UpdatePlatformLogicTemplate(context.Background(), tpl); !apperr.IsBadRequest(err) {
		t.Fatalf("expected bad request, got %v", err)
	}
}

// Seeded platform starters are stored under readable ids, so a delete by such
// an id reaches the database; only a blank id is refused.
func TestDeletePlatformWorkflowTemplate_AcceptsSeededIDs(t *testing.T) {
	pool := &workflowRepoFakePool{}
	store := NewTemplateStore(pool)

	if err := store.DeletePlatformWorkflowTemplate(context.Background(), "plt-wf-stock-low-reorder"); err != nil {
		t.Fatalf("delete by a seeded id: %v", err)
	}
	if len(pool.execs) != 1 || !strings.Contains(pool.execs[0], "UPDATE platform_workflow_templates SET deleted_at") {
		t.Fatalf("execs=%q", pool.execs)
	}
	if err := store.DeletePlatformWorkflowTemplate(context.Background(), "  "); !apperr.IsBadRequest(err) {
		t.Fatalf("a blank id is a bad request, got %v", err)
	}
	if _, err := store.GetPlatformWorkflowTemplate(context.Background(), "plt-wf-stock-low-reorder"); !errors.Is(err, NotFound()) {
		t.Fatalf("a seeded id with no row is not found, got %v", err)
	}
	if len(pool.execs) != 1 {
		t.Fatalf("a refused id must not reach the database: execs=%q", pool.execs)
	}
}
