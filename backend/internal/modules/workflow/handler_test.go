package workflow

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"

	"github.com/go-chi/chi/v5"
)

func TestWorkflowMount(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	r := chi.NewRouter()
	h.Mount(r)

	mounted := map[string]bool{}
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		mounted[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		"GET /tenants/{tenantId}/workflows",
		"POST /tenants/{tenantId}/canvas/templates/{id}/instantiate",
	} {
		if !mounted[route] {
			t.Fatalf("route %q is not mounted", route)
		}
	}
}

func TestWorkflowMountPublic(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	r := chi.NewRouter()
	h.MountPublic(r)

	mounted := map[string]bool{}
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		mounted[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		"POST /trigger/{tenantId}/workflows/{id}",
		"GET /share/{token}",
	} {
		if !mounted[route] {
			t.Fatalf("public route %q is not mounted (mounted: %v)", route, mounted)
		}
	}
}

// errorEnvelope is the part of the standard error envelope these tests read.
type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func respondedError(t *testing.T, err error) (int, errorEnvelope) {
	t.Helper()
	rec := httptest.NewRecorder()
	respondAPIError(rec, httptest.NewRequest(http.MethodGet, "/workflows/missing", nil), err)
	var body errorEnvelope
	if decodeErr := json.Unmarshal(rec.Body.Bytes(), &body); decodeErr != nil {
		t.Fatalf("decode body: %v", decodeErr)
	}
	return rec.Code, body
}

// The module's responder used to rewrite every not-found to "workflow not
// found", so a missing execution, template, node or schedule was reported as a
// missing workflow. A typed not-found now keeps the message its service gave
// it; only the repository's bare sentinel gets the generic text.
func TestRespondAPIError_KeepsTypedNotFoundMessages(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
		want string
	}{
		{"repository sentinel", workflowrepo.NotFound(), "workflow record not found"},
		{"named by the repository adapter", namedNotFound(errNotFound, resource), "workflow not found"},
		{"execution", namedNotFound(errNotFound, "execution"), "execution not found"},
		{"process run", apperr.NotFound("process run", "run-1"), apperr.NotFound("process run", "run-1").Message},
		{"revision", apperr.NotFoundMsg("code revision not found"), "code revision not found"},
		{"schedule", apperr.NotFoundMsg("scheduled trigger not found for this tenant/company"), "scheduled trigger not found for this tenant/company"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			status, body := respondedError(t, tc.err)
			if status != http.StatusNotFound || body.Error.Code != string(apperr.CodeNotFound) {
				t.Fatalf("status=%d code=%q, want a 404 not_found", status, body.Error.Code)
			}
			if body.Error.Message != tc.want {
				t.Fatalf("message = %q, want %q", body.Error.Message, tc.want)
			}
		})
	}
}

// namedNotFound names only the bare sentinel: an error that already says what
// is missing, or any other failure, is passed on untouched.
func TestNamedNotFound_LeavesOtherErrorsAlone(t *testing.T) {
	t.Parallel()

	typed := apperr.NotFoundMsg("code revision not found")
	if got := namedNotFound(typed, "workflow"); got != error(typed) {
		t.Fatalf("typed not-found was rewritten to %v", got)
	}
	conflict := apperr.Conflict("workflow was updated by another session")
	if got := namedNotFound(conflict, "workflow"); got != error(conflict) {
		t.Fatalf("conflict was rewritten to %v", got)
	}
	if namedNotFound(nil, "workflow") != nil {
		t.Fatal("nil must stay nil")
	}
}

// An expired share link is gone for good (410), not merely missing.
func TestRespondAPIError_ExpiredShareLinkIsGone(t *testing.T) {
	t.Parallel()

	status, body := respondedError(t, workflowrepo.ErrShareLinkExpired)
	if status != http.StatusGone || body.Error.Message != "share link has expired" {
		t.Fatalf("status=%d message=%q, want 410 share link has expired", status, body.Error.Message)
	}
}
