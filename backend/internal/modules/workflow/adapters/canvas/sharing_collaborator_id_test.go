package canvas

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// collaboratorIDRecorder records the collaborator id the handlers hand to the
// service.
type collaboratorIDRecorder struct {
	stubCanvasService
	updated string
	removed string
}

func (s *collaboratorIDRecorder) UpdateShareCollaborator(_ context.Context, _, userID, _ string) (ShareSettings, error) {
	s.updated = userID
	return ShareSettings{}, nil
}

func (s *collaboratorIDRecorder) RemoveShareCollaborator(_ context.Context, _, userID string) (ShareSettings, error) {
	s.removed = userID
	return ShareSettings{}, nil
}

// A collaborator is addressed by the member id the sharing settings list
// returns, which the client treats as opaque. A browser client percent-encodes
// reserved characters in it (the ':' and '@' of the samples), chi then routes
// on the raw path and hands the segment back still encoded; the service would
// look for a collaborator that does not exist.
func TestSharingCollaboratorHandlers_DecodeTheCollaboratorID(t *testing.T) {
	cases := []struct {
		name string
		path string
		want string
	}{
		{
			name: "percent-encoded id",
			path: "/tenants/t1/workflows/wf-1/sharing/collaborators/email%3Aalice%40example.com",
			want: "email:alice@example.com",
		},
		{
			name: "encoded plus sign and dot",
			path: "/tenants/t1/workflows/wf-1/sharing/collaborators/email%3Aalice.b%2Bops%40example.com",
			want: "email:alice.b+ops@example.com",
		},
		{
			name: "id sent as is",
			path: "/tenants/t1/workflows/wf-1/sharing/collaborators/email:alice@example.com",
			want: "email:alice@example.com",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &collaboratorIDRecorder{}
			h := testCanvasHTTP()
			h.deps.Svc = svc
			r := chi.NewRouter()
			r.Put("/tenants/{tenantId}/workflows/{id}/sharing/collaborators/{userId}", h.UpdateWorkflowSharingCollaborator)
			r.Delete("/tenants/{tenantId}/workflows/{id}/sharing/collaborators/{userId}", h.RemoveWorkflowSharingCollaborator)

			put := httptest.NewRequest(http.MethodPut, tc.path, strings.NewReader(`{"role":"editor"}`))
			put.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, put)
			if rec.Code != http.StatusOK {
				t.Fatalf("PUT status = %d, body = %s", rec.Code, rec.Body.String())
			}
			if svc.updated != tc.want {
				t.Errorf("role change got collaborator id %q, want %q", svc.updated, tc.want)
			}

			rec = httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("DELETE status = %d, body = %s", rec.Code, rec.Body.String())
			}
			if svc.removed != tc.want {
				t.Errorf("removal got collaborator id %q, want %q", svc.removed, tc.want)
			}
		})
	}
}
