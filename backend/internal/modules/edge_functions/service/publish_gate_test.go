package service

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestPublishGate(t *testing.T) {
	stored := storedFunction{scriptBody: "return 1;", active: true}
	gate := func(old storedFunction, canPublish bool) publishGate {
		return publishGate{
			load:       func(context.Context, string) (storedFunction, bool, error) { return old, true, nil },
			canPublish: func(context.Context) bool { return canPublish },
		}
	}
	ctx := context.Background()

	t.Run("script change by a non-approver unpublishes even when active is requested", func(t *testing.T) {
		data := map[string]any{"script_body": "return 2;", "active": true}
		if err := gate(stored, false).normalizeUpdate(ctx, "f1", data); err != nil {
			t.Fatal(err)
		}
		if data["active"] != false {
			t.Fatalf("active=%v, want false", data["active"])
		}
	})

	t.Run("approver may edit and keep a function live in one save", func(t *testing.T) {
		data := map[string]any{"script_body": "return 2;", "active": true}
		if err := gate(stored, true).normalizeUpdate(ctx, "f1", data); err != nil {
			t.Fatal(err)
		}
		if data["active"] != true {
			t.Fatalf("active=%v, want true", data["active"])
		}
		data = map[string]any{"script_body": "return 3;"}
		if err := gate(stored, true).normalizeUpdate(ctx, "f1", data); err != nil {
			t.Fatal(err)
		}
		if data["active"] != false {
			t.Fatalf("a script change without active=true must unpublish, got %v", data["active"])
		}
	})

	t.Run("unchanged script keeps an active function live without approve", func(t *testing.T) {
		data := map[string]any{"script_body": "return 1;", "active": true, "name": "x"}
		if err := gate(stored, false).normalizeUpdate(ctx, "f1", data); err != nil {
			t.Fatal(err)
		}
		if data["active"] != true {
			t.Fatalf("active=%v", data["active"])
		}
	})

	t.Run("publishing requires approve", func(t *testing.T) {
		inactive := storedFunction{scriptBody: "return 1;"}
		err := gate(inactive, false).normalizeUpdate(ctx, "f1", map[string]any{"active": true})
		if !apperr.IsForbidden(err) {
			t.Fatalf("want forbidden, got %v", err)
		}
		if err := gate(inactive, true).normalizeUpdate(ctx, "f1", map[string]any{"active": true}); err != nil {
			t.Fatalf("approver publish: %v", err)
		}
	})

	t.Run("unrelated patch skips the lookup", func(t *testing.T) {
		g := publishGate{load: func(context.Context, string) (storedFunction, bool, error) {
			t.Fatal("unexpected load")
			return storedFunction{}, false, nil
		}}
		if err := g.normalizeUpdate(ctx, "f1", map[string]any{"name": "n"}); err != nil {
			t.Fatal(err)
		}
	})
}
