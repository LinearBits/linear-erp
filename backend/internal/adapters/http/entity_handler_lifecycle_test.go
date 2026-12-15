package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestEntityHandler_LifecyclePolicy(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	for _, test := range []struct {
		entity                          string
		canDelete, archivable, voidable bool
	}{
		{"TaxRule", false, true, false},
		// A vendor is master data: archived, never voided.
		{"Vendor", false, true, false},
		// Sale is read-only: its domain service owns voiding.
		{"Sale", false, false, false},
		// A product can be deleted (soft) or archived.
		{"Product", true, true, false},
		{"ProductVariant", true, false, false},
	} {
		t.Run(test.entity, func(t *testing.T) {
			entitypolicy.RegisterEntitySupport(test.entity, entitypolicy.SupportImplemented)
			handler := entityHandlerWithAdminScope(newMockRepo())
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/"+test.entity+"/lifecycle", nil))
			if response.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
			}
			var body struct {
				Data map[string]bool `json:"data"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Data["can_delete"] != test.canDelete || body.Data["archivable"] != test.archivable || body.Data["voidable"] != test.voidable {
				t.Fatalf("unexpected lifecycle policy: %v", body.Data)
			}
		})
	}
}

func TestEntityHandler_ArchiveRestoreVoid(t *testing.T) {
	const archivable = "TaxRule"
	const voidable = "VoidableDoc"
	entitypolicy.Register(voidable, entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Voidable: true})
	entitypolicy.RegisterEntitySupport(archivable, entitypolicy.SupportImplemented)
	entitypolicy.RegisterEntitySupport(voidable, entitypolicy.SupportImplemented)
	t.Cleanup(func() {
		entitypolicy.UnregisterEntitySupport(voidable)
		entitypolicy.Unregister(voidable)
	})

	repo := newMockRepo()
	repo.data[archivable] = map[string]map[string]any{
		"a-1": {"id": "a-1", "archived": false},
	}
	repo.data[voidable] = map[string]map[string]any{
		"v-1": {"id": "v-1", "status": "draft"},
	}

	handler := entityHandlerWithAdminScope(repo)

	archiveResp := doEntityPost(t, handler, "/"+archivable+"/a-1/archive", nil)
	if archiveResp.Code != http.StatusOK {
		t.Fatalf("archive: expected 200, got %d body=%s", archiveResp.Code, archiveResp.Body.String())
	}

	restoreResp := doEntityPost(t, handler, "/"+archivable+"/a-1/restore", nil)
	if restoreResp.Code != http.StatusOK {
		t.Fatalf("restore: expected 200, got %d body=%s", restoreResp.Code, restoreResp.Body.String())
	}

	voidResp := doEntityPost(t, handler, "/"+voidable+"/v-1/void", nil)
	if voidResp.Code != http.StatusOK {
		t.Fatalf("void: expected 200, got %d body=%s", voidResp.Code, voidResp.Body.String())
	}

	// Idempotent guards
	reArchive := doEntityPost(t, handler, "/"+archivable+"/a-1/archive", nil)
	if reArchive.Code != http.StatusOK {
		t.Fatalf("re-archive: expected 200, got %d", reArchive.Code)
	}
	secondArchive := doEntityPost(t, handler, "/"+archivable+"/a-1/archive", nil)
	if secondArchive.Code != http.StatusConflict {
		t.Fatalf("double archive: expected 409, got %d", secondArchive.Code)
	}

	secondVoid := doEntityPost(t, handler, "/"+voidable+"/v-1/void", nil)
	if secondVoid.Code != http.StatusConflict {
		t.Fatalf("double void: expected 409, got %d", secondVoid.Code)
	}

	entitypolicy.RegisterEntitySupport("Sale", entitypolicy.SupportImplemented)
	repo.data["Sale"] = map[string]map[string]any{"s-1": {"id": "s-1", "status": "completed"}}
	if resp := doEntityPost(t, handler, "/Sale/s-1/void", nil); resp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("generic void of a read-only entity: expected 405, got %d", resp.Code)
	}
}

func TestEntityHandler_ArchiveUnsupportedEntity(t *testing.T) {
	const unsupported = "ProductVariant"
	entitypolicy.RegisterEntitySupport(unsupported, entitypolicy.SupportImplemented)
	repo := newMockRepo()
	repo.data[unsupported] = map[string]map[string]any{
		"p-1": {"id": "p-1"},
	}
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/"+unsupported+"/p-1/archive", nil)
	if resp.Code != http.StatusConflict {
		t.Fatalf("archive unsupported: expected 409, got %d", resp.Code)
	}
}
