package logic

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// entityLinksRecorder is the stub service that remembers the entity types each
// link update was asked to store.
type entityLinksRecorder struct {
	stubLogicService
	updates [][]string
}

func (s *entityLinksRecorder) UpdateLogicEntityLinks(_ context.Context, _ string, entityTypes []string) (any, error) {
	s.updates = append(s.updates, entityTypes)
	return map[string]any{}, nil
}

// An empty entityTypes list unlinks a rule from every record type and keeps
// the catalog defaults off. A body that leaves the field out must not be read
// as that list: it is refused, and nothing is stored.
func TestPatchLogicEntityLinksRequiresTheEntityTypes(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		wantStatus int
		wantStored [][]string
	}{
		{"no field", `{}`, http.StatusUnprocessableEntity, nil},
		{"null field", `{"entityTypes":null}`, http.StatusUnprocessableEntity, nil},
		{"empty list unlinks", `{"entityTypes":[]}`, http.StatusOK, [][]string{{}}},
		{"types are linked", `{"entityTypes":["Customer","Invoice"]}`, http.StatusOK, [][]string{{"Customer", "Invoice"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &entityLinksRecorder{}
			h := NewLogicHTTP(LogicHTTPDeps{
				Svc:            svc,
				VerifyTenant:   func(*http.Request) error { return nil },
				CheckLogicEdit: func(context.Context) error { return nil },
				RespondErr:     platformhttp.RespondError,
				DecodeJSON:     platformhttp.DecodeJSON,
			})
			router := chi.NewRouter()
			router.Patch("/tenants/{tenantId}/logic/{logicKey}/entity-links", h.PatchLogicEntityLinks)
			req := httptest.NewRequest(http.MethodPatch, "/tenants/tenant-1/logic/approval.route/entity-links", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if !slices.EqualFunc(svc.updates, tc.wantStored, slices.Equal[[]string]) {
				t.Fatalf("stored link updates = %v, want %v", svc.updates, tc.wantStored)
			}
			// "Unlink all" must reach the service as a list, not as a missing value.
			for _, stored := range svc.updates {
				if stored == nil {
					t.Fatalf("the service was handed a nil entity type list for %s", tc.body)
				}
			}
		})
	}
}
