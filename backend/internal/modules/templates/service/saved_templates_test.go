package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
)

func TestNormalizeSavedTemplate(t *testing.T) {
	t.Run("defaults to private and trims", func(t *testing.T) {
		got, err := normalizeSavedTemplate(types.SaveSavedTemplateRequest{
			SurfaceKey: " sales/invoices ",
			Title:      " Net 30 ",
			Payload:    map[string]any{"payment_terms": "net_30"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Visibility != types.SavedTemplatePrivate || got.SurfaceKey != "sales/invoices" || got.Title != "Net 30" {
			t.Fatalf("unexpected normalized template: %+v", got)
		}
	})

	t.Run("rejects sensitive fields in company-shared templates", func(t *testing.T) {
		_, err := normalizeSavedTemplate(types.SaveSavedTemplateRequest{
			SurfaceKey: "people/employees",
			Title:      "Shared Hire",
			Visibility: types.SavedTemplateCompany,
			Payload:    map[string]any{"bank_iban": "EG0012345"},
		})
		if err == nil || !strings.Contains(err.Error(), "sensitive field") {
			t.Fatalf("expected sensitive field validation error, got %v", err)
		}
	})

	t.Run("rejects nested sensitive fields in maps and slices", func(t *testing.T) {
		for _, payload := range []map[string]any{
			{"section": map[string]any{"nested": map[string]any{"api_key": "sk-123"}}},
			{"items": []any{map[string]any{"label": "ok"}, map[string]any{"client_secret": "shh"}}},
		} {
			_, err := normalizeSavedTemplate(types.SaveSavedTemplateRequest{
				SurfaceKey: "integrations/webhook",
				Title:      "Nested Secret",
				Visibility: types.SavedTemplateCompany,
				Payload:    payload,
			})
			if err == nil || !strings.Contains(err.Error(), "sensitive field") {
				t.Fatalf("expected nested sensitive field error for %+v, got %v", payload, err)
			}
		}
	})

	t.Run("rejects overly deeply nested payload", func(t *testing.T) {
		deep := map[string]any{"ok": true}
		for range maxSavedTemplateDepth + 2 {
			deep = map[string]any{"next": deep}
		}
		_, err := normalizeSavedTemplate(types.SaveSavedTemplateRequest{
			SurfaceKey: "sales/invoices",
			Title:      "Too Deep",
			Visibility: types.SavedTemplateCompany,
			Payload:    deep,
		})
		if err == nil || !strings.Contains(err.Error(), "maximum depth") {
			t.Fatalf("expected max depth error, got %v", err)
		}
	})

	t.Run("rejects unknown visibility", func(t *testing.T) {
		_, err := normalizeSavedTemplate(types.SaveSavedTemplateRequest{
			SurfaceKey: "sales/invoices",
			Title:      "X",
			Visibility: "public",
		})
		if err == nil {
			t.Fatal("expected error for unknown visibility")
		}
	})

	t.Run("rejects oversized payload", func(t *testing.T) {
		_, err := normalizeSavedTemplate(types.SaveSavedTemplateRequest{
			SurfaceKey: "sales/invoices",
			Title:      "Big",
			Payload:    map[string]any{"notes": strings.Repeat("a", maxSavedTemplatePayload+10)},
		})
		if err == nil {
			t.Fatal("expected error for oversized payload")
		}
	})
}
