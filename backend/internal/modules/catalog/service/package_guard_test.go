package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPackageSaveSetsNameUnitsAndActive(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	packages := NewPackageService(deps)
	ctx := context.Background()

	if _, err := packages.Create(ctx, map[string]any{"name": "Case", "units_per_package": 12, "status": "active"}); err == nil {
		t.Fatal("a status must be refused")
	}
	if _, err := packages.Create(ctx, map[string]any{"units_per_package": 12}); err == nil {
		t.Fatal("a package without a name must be refused")
	}
	if _, err := packages.Create(ctx, map[string]any{"name": "Case", "units_per_package": 1.5}); err == nil {
		t.Fatal("fractional units must be refused")
	}
	created, err := packages.Create(ctx, map[string]any{
		"name": "  Case  ", "units_per_package": 12, "description": "Twelve units",
	})
	if err != nil {
		t.Fatalf("create package: %v", err)
	}
	if created["name"] != "Case" || created["units_per_package"] != 12 || created["is_active"] != true {
		t.Fatalf("package = %#v", created)
	}
	updated, err := packages.Update(ctx, conv.AsString(created["id"]), map[string]any{
		"is_active": false, "barcode": "012345",
	})
	if err != nil {
		t.Fatalf("deactivate package: %v", err)
	}
	if updated["is_active"] != false || updated["barcode"] != "012345" {
		t.Fatalf("updated = %#v", updated)
	}
	if _, err := packages.Update(ctx, conv.AsString(created["id"]), map[string]any{"status": "archived"}); err == nil {
		t.Fatal("a save must not invent a status")
	}
	// A client that reads a package and saves it back sends the stored
	// record, whose status column is empty.
	record := map[string]any{
		"id": created["id"], "name": "Carton", "units_per_package": 12, "description": "Twelve units",
		"barcode": "012345", "is_active": false, "status": nil,
	}
	renamed, err := packages.Update(ctx, conv.AsString(created["id"]), record)
	if err != nil {
		t.Fatalf("saving the stored record with a new name: %v", err)
	}
	if renamed["name"] != "Carton" {
		t.Fatalf("renamed = %#v", renamed)
	}
}

func TestPackageRefusesADuplicateName(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	packages := NewPackageService(deps)
	ctx := context.Background()

	first, err := packages.Create(ctx, map[string]any{"name": "Case", "units_per_package": 12})
	if err != nil {
		t.Fatalf("create package: %v", err)
	}
	if _, err := packages.Create(ctx, map[string]any{"name": " case ", "units_per_package": 6}); !apperr.IsConflict(err) {
		t.Fatalf("a second package named case must be refused, got %v", err)
	}
	second, err := packages.Create(ctx, map[string]any{"name": "Tray", "units_per_package": 6})
	if err != nil {
		t.Fatalf("create tray: %v", err)
	}
	if _, err := packages.Update(ctx, conv.AsString(second["id"]), map[string]any{"name": "CASE"}); !apperr.IsConflict(err) {
		t.Fatalf("renaming onto an existing name must be refused, got %v", err)
	}
	if _, err := packages.Update(ctx, conv.AsString(first["id"]), map[string]any{"name": "Case"}); err != nil {
		t.Fatalf("saving a package under its own name: %v", err)
	}
}
