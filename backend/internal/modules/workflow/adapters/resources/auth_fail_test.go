package resources

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestResourceHandlersAuthFailure(t *testing.T) {
	denied := errors.New("denied")
	h := NewHTTP(HTTPDeps{
		AuthView:   func(*http.Request) error { return denied },
		AuthEdit:   func(*http.Request) error { return denied },
		DecodeJSON: func(*http.Request, any) error { return denied },
		RespondErr: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, err.Error(), http.StatusForbidden)
		},
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, fn := range []http.HandlerFunc{h.listSecrets, h.createSecret, h.getSecret, h.updateSecret, h.deleteSecret} {
		rec := httptest.NewRecorder()
		fn(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status=%d", rec.Code)
		}
	}
	h.MountRoutes(chi.NewRouter())
}
