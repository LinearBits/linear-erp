package service

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestAttributeSaveUsesActiveFlag(t *testing.T) {
	data := map[string]any{
		"attribute_name": "  Color  ",
		"attribute_code": "Color",
		"values": []any{
			map[string]any{"value": " Red ", "color": "#ff0000"},
			map[string]any{"value": " "},
			map[string]any{"value": "Blue"},
		},
	}
	if err := normalizeAttributeCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["attribute_name"] != "Color" || data["attribute_code"] != "color" || data["name"] != "Color" {
		t.Fatalf("label = %#v", data)
	}
	if data["is_active"] != true || data["attribute_type"] != "select" || data["use_in_variants"] != true {
		t.Fatalf("flags = %#v", data)
	}
	values, _ := data["values"].([]any)
	if len(values) != 2 {
		t.Fatalf("values = %#v", data["values"])
	}
	if err := normalizeAttributeCreate(context.Background(), map[string]any{
		"attribute_name": "Size", "attribute_code": "size", "status": "active",
	}); err == nil {
		t.Fatal("status must be refused")
	}
	if err := normalizeAttributeCreate(context.Background(), map[string]any{
		"attribute_name": "Size", "attribute_code": "size",
		"values": []any{map[string]any{"value": "M"}, map[string]any{"value": "m"}},
	}); err == nil {
		t.Fatal("duplicate values must be refused")
	}
	if err := normalizeAttributeUpdate(context.Background(), "a1", map[string]any{"attribute_type": "date"}); err == nil {
		t.Fatal("unknown type must be refused")
	}
}

func TestAttributeCodePreservesUnicodeLetters(t *testing.T) {
	if got := attributeCode(" نوع العبوة "); got != "نوع_العبوة" {
		t.Fatalf("attributeCode() = %q", got)
	}
}

// optionsInUseTx answers attributeInUseSQL from the option names it holds, as
// if variants or products carried them.
type optionsInUseTx struct {
	pgx.Tx
	used  map[string]bool
	asked []string
}

func (tx *optionsInUseTx) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	name, _ := args[2].(string)
	tx.asked = append(tx.asked, name)
	return inUseRow(tx.used[name])
}

func (tx *optionsInUseTx) Commit(context.Context) error   { return nil }
func (tx *optionsInUseTx) Rollback(context.Context) error { return nil }

type inUseRow bool

func (r inUseRow) Scan(dest ...any) error {
	*dest[0].(*bool) = bool(r)
	return nil
}

type optionsInUseTxManager struct{ tx *optionsInUseTx }

func (m optionsInUseTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	return fn(db.ContextWithTx(ctx, m.tx), m.tx)
}

func (m optionsInUseTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

// Variants key their options by attribute name, so an attribute in use keeps
// its name; its code, values and order stay editable, and an unused one can
// be renamed.
func TestAttributeInUseKeepsItsName(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for _, row := range []map[string]any{
		{"id": "color", "attribute_name": "Color", "attribute_code": "color"},
		{"id": "size", "attribute_name": "Size", "attribute_code": "size"},
	} {
		row["tenant_id"], row["company_id"], row["is_active"] = "t1", "c1", true
		repo.Seed("ProductAttribute", row)
	}
	tx := &optionsInUseTx{used: map[string]bool{"Color": true}}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(repo),
		Registry: pluginkit.NewServiceRegistry(),
		TxMgr:    optionsInUseTxManager{tx: tx},
	})).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	update := func(id string, data map[string]any) error {
		_, err := svc.ProductAttributes().Update(ctx, id, data)
		return err
	}

	err := update("color", map[string]any{"attribute_name": "Colour"})
	if !apperr.IsConflict(err) || !strings.Contains(err.Error(), "variants or products still use the attribute Color") {
		t.Fatalf("renaming an attribute in use: %v", err)
	}
	for name, data := range map[string]map[string]any{
		"the same name sent back": {"attribute_name": " Color ", "attribute_type": "select"},
		"a new code":              {"attribute_code": "colour"},
		"more values and order": {
			"values":        []any{map[string]any{"value": "Red"}, map[string]any{"value": "Teal"}},
			"display_order": 2,
		},
	} {
		if err := update("color", data); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := update("size", map[string]any{"attribute_name": "Fit"}); err != nil {
		t.Fatalf("renaming an unused attribute: %v", err)
	}
	if len(tx.asked) != 2 || tx.asked[0] != "Color" || tx.asked[1] != "Size" {
		t.Fatalf("usage checked for %v, want only the two renames", tx.asked)
	}
}
