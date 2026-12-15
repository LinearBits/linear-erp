package crud

import (
	"context"
	"testing"
)

func TestEntityConfigFor(t *testing.T) {
	cfg := EntityConfigFor("Thing", "things")
	if cfg.EntityName != "Thing" || cfg.Module != "things" {
		t.Fatalf("unexpected config identity: %+v", cfg)
	}
	if cfg.BeforeCreate != nil || cfg.BeforeUpdate != nil {
		t.Fatalf("expected plain config without hooks, got %+v", cfg)
	}
}

func TestRevisionedEntityConfigFor(t *testing.T) {
	cfg := RevisionedEntityConfigFor("Thing", "things")
	if cfg.EntityName != "Thing" || cfg.Module != "things" {
		t.Fatalf("unexpected config identity: %+v", cfg)
	}
	if !cfg.EnableRevision {
		t.Fatalf("expected revisions to be enabled, got %+v", cfg)
	}
}

func TestUpdateHookFromHook(t *testing.T) {
	called := false
	hook := UpdateHookFromHook(func(_ context.Context, data map[string]any) error {
		called = true
		data["status"] = "ok"
		return nil
	})

	data := map[string]any{}
	if err := hook(context.Background(), "id-1", data); err != nil {
		t.Fatalf("UpdateHookFromHook() error = %v", err)
	}
	if !called {
		t.Fatal("expected wrapped hook to be called")
	}
	if got := Stringify(data["status"]); got != "ok" {
		t.Fatalf("wrapped hook did not mutate data, got %q", got)
	}
}

func TestEntityConfigWithHooks(t *testing.T) {
	cfg := EntityConfigWithHooks("Thing", "things", nil, func(_ context.Context, data map[string]any) error {
		data["name"] = "updated"
		return nil
	})

	if cfg.EntityName != "Thing" || cfg.Module != "things" {
		t.Fatalf("unexpected config identity: %+v", cfg)
	}
	if cfg.BeforeUpdate == nil {
		t.Fatal("expected BeforeUpdate to be set")
	}

	data := map[string]any{}
	if err := cfg.BeforeUpdate(context.Background(), "id-1", data); err != nil {
		t.Fatalf("BeforeUpdate() error = %v", err)
	}
	if got := Stringify(data["name"]); got != "updated" {
		t.Fatalf("BeforeUpdate did not mutate data, got %q", got)
	}
}

func TestEntityConfigWithNormalizers(t *testing.T) {
	cfg := EntityConfigWithNormalizers("Thing", "things", nil, func(_ context.Context, data map[string]any) error {
		data["name"] = "normalized"
		return nil
	})

	if cfg.NormalizeUpdate == nil {
		t.Fatal("expected NormalizeUpdate to be set")
	}
	if cfg.BeforeUpdate != nil {
		t.Fatal("expected BeforeUpdate to remain unset for normalizer wiring")
	}

	data := map[string]any{}
	if err := cfg.NormalizeUpdate(context.Background(), "id-1", data); err != nil {
		t.Fatalf("NormalizeUpdate() error = %v", err)
	}
	if got := Stringify(data["name"]); got != "normalized" {
		t.Fatalf("NormalizeUpdate did not mutate data, got %q", got)
	}
}
