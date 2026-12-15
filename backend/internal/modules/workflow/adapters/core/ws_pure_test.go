package core

// Tests for pure/helper functions in ws.go and ws_presence.go.
// These don't require a real WebSocket connection.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// --- looksLikeJWT ---

func TestLooksLikeJWT_Valid(t *testing.T) {
	jwt := "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ1c2VyMSJ9.c2lnbmF0dXJlc2lnbmF0dXJl"
	if !platformhttp.LooksLikeJWT(jwt) {
		t.Fatalf("expected true for valid JWT-shaped string")
	}
}

func TestLooksLikeJWT_InvalidTwoParts(t *testing.T) {
	if platformhttp.LooksLikeJWT("header.payload") {
		t.Fatal("expected false for 2-part string")
	}
}

func TestLooksLikeJWT_ShortPart(t *testing.T) {
	if platformhttp.LooksLikeJWT("abc.def.ghi") {
		t.Fatal("expected false when a part is <8 chars")
	}
}

func TestLooksLikeJWT_Empty(t *testing.T) {
	if platformhttp.LooksLikeJWT("") {
		t.Fatal("expected false for empty string")
	}
}

// --- wsToken ---

func TestWSToken_ExtractsJWT(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	jwt := "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ1c2VyMSJ9.c2lnbmF0dXJlc2lnbmF0dXJl"
	req.Header.Set("Sec-WebSocket-Protocol", "chat, "+jwt)
	got := platformhttp.JWTFromProtocols(req.Header.Get("Sec-WebSocket-Protocol"))
	if got != jwt {
		t.Fatalf("expected %q, got %q", jwt, got)
	}
}

func TestWSToken_NoJWT(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	req.Header.Set("Sec-WebSocket-Protocol", "chat, v1")
	got := platformhttp.JWTFromProtocols(req.Header.Get("Sec-WebSocket-Protocol"))
	if got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

// --- presenceColorForUser ---

func TestPresenceColorForUser_ReturnsColor(t *testing.T) {
	color := presenceColorForUser("user-123")
	if len(color) == 0 || color[0] != '#' {
		t.Fatalf("expected hex color, got %q", color)
	}
}

func TestPresenceColorForUser_Deterministic(t *testing.T) {
	c1 := presenceColorForUser("user-abc")
	c2 := presenceColorForUser("user-abc")
	if c1 != c2 {
		t.Fatalf("expected same color, got %q vs %q", c1, c2)
	}
}

// --- negotiateWSSub ---

func TestNegotiateWSSub_Match(t *testing.T) {
	if !negotiateWSSub("chat, " + wsSubprotocol) {
		t.Fatal("expected true for matching subprotocol")
	}
}

func TestNegotiateWSSub_NoMatch(t *testing.T) {
	if negotiateWSSub("chat, other-proto") {
		t.Fatal("expected false for non-matching subprotocol")
	}
}

// --- toWSState ---

func TestToWSState_MapsFields(t *testing.T) {
	wf := &wftypes.Workflow{
		ID:        "wf-1",
		Name:      "My Workflow",
		Enabled:   true,
		UpdatedAt: time.Unix(1700000000, 0),
	}
	s := toWSState(wf)
	if s.ID != "wf-1" || s.Name != "My Workflow" || !s.Enabled {
		t.Fatalf("unexpected wsState: %+v", s)
	}
	if s.Timestamp == 0 {
		t.Fatal("expected non-zero Timestamp")
	}
}

// --- wsCheckOrigin ---

// The upgrade is admitted only from an origin on the configured allow-list.
// It used to accept every origin containing "://localhost", in every
// environment, so https://localhost.attacker.example passed.
func TestWSCheckOrigin(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	h.deps.CORSOrigins = []string{"https://app.example.com", "https://*.tenants.example.com", "http://localhost:5174"}

	cases := []struct {
		origin string
		want   bool
	}{
		{"https://app.example.com", true},
		{"https://acme.tenants.example.com", true},
		{"http://localhost:5174", true},
		{"http://127.0.0.1:5174", true},
		{"", false},
		{"https://evil.example.com", false},
		{"https://localhost.attacker.example", false},
		{"http://localhost.attacker.example:5174", false},
		{"https://attacker.example/?x=://localhost", false},
		{"http://localhost:3000", true},
		{"http://127.0.0.1.attacker.example:5174", false},
		{"https://app.example.com.attacker.example", false},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/ws", nil)
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if got := h.wsCheckOrigin(req); got != tc.want {
			t.Errorf("wsCheckOrigin(%q) = %v, want %v", tc.origin, got, tc.want)
		}
	}
}

func TestWSCheckOrigin_LoopbackNeedsAConfiguredLoopbackOrigin(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	h.deps.CORSOrigins = []string{"https://app.example.com"}
	for _, origin := range []string{"http://localhost:5174", "http://127.0.0.1:5174", "https://localhost"} {
		req := httptest.NewRequest(http.MethodGet, "/ws", nil)
		req.Header.Set("Origin", origin)
		if h.wsCheckOrigin(req) {
			t.Errorf("wsCheckOrigin(%q) = true although no loopback origin is configured", origin)
		}
	}
}

// --- NewHTTP ---

type stubJWT struct{}

func (stubJWT) ValidateToken(_ context.Context, _ string) (*authclaims.Claims, error) {
	return &authclaims.Claims{}, nil
}

func TestNewHTTP_ValidDeps(t *testing.T) {
	deps := HTTPDeps{
		CheckPluginEnabled:  func(context.Context) error { return nil },
		Svc:                 stubWorkflowCoreSvc{},
		JWT:                 stubJWT{},
		VerifyTenant:        func(*http.Request) error { return nil },
		ScopeTriggerRequest: func(r *http.Request) (*http.Request, error) { return r, nil },
		RespondErr:          platformhttp.RespondError,
		Guard:               func(*http.Request, string) error { return nil },
		AuthView:            func(*http.Request) error { return nil },
		AuthEdit:            func(*http.Request) error { return nil },
		DecodeJSON:          platformhttp.DecodeJSON,
		CheckViewByCtx:      func(context.Context) error { return nil },
		CheckEditByCtx:      func(context.Context) error { return nil },
		MapError:            func(err error) error { return err },
	}
	h := NewHTTP(deps)
	if h == nil {
		t.Fatal("NewHTTP must return non-nil")
	}
}

func TestNewHTTP_PanicsOnMissingDeps(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for missing deps")
		}
	}()
	NewHTTP(HTTPDeps{}) // missing Svc, JWT, etc.
}

func TestResolveWorkflowWSTenant(t *testing.T) {
	got, err := resolveWorkflowWSTenant("t1", "t1", "cashier")
	if err != nil || got != "t1" {
		t.Fatalf("same tenant: %q %v", got, err)
	}
	if _, err := resolveWorkflowWSTenant("t1", "t2", "cashier"); err == nil {
		t.Fatal("mismatch must fail")
	}
	if _, err := resolveWorkflowWSTenant("", "t2", "setup_admin"); err == nil {
		t.Fatal("setup_admin must not inject URL tenant")
	}
	got, err = resolveWorkflowWSTenant("", "t2", "platform_admin")
	if err != nil || got != "t2" {
		t.Fatalf("platform admin inject: %q %v", got, err)
	}
	if _, err := resolveWorkflowWSTenant("", "", "platform_admin"); err == nil {
		t.Fatal("empty tenant must fail")
	}
}

func TestWorkflowWSDocumentMissing(t *testing.T) {
	if !workflowWSDocumentMissing(nil, errors.New("missing")) {
		t.Fatal("error should be missing")
	}
	if !workflowWSDocumentMissing(nil, nil) {
		t.Fatal("nil workflow should be missing")
	}
	if !workflowWSDocumentMissing(&wftypes.Workflow{Representation: "table_only"}, nil) {
		t.Fatal("decision-table projections are not live workflows")
	}
	if workflowWSDocumentMissing(&wftypes.Workflow{ID: "wf-1"}, nil) {
		t.Fatal("persisted workflow should be present")
	}
}

func TestWorkflowWSCompanyAllowed(t *testing.T) {
	if !workflowWSCompanyAllowed("c1", "c1", "cashier") {
		t.Fatal("same company")
	}
	if workflowWSCompanyAllowed("", "c2", "cashier") {
		t.Fatal("empty claim company must deny other company")
	}
	if workflowWSCompanyAllowed("c1", "c2", "cashier") {
		t.Fatal("cross-company cashier")
	}
	if !workflowWSCompanyAllowed("", "c2", "tenant_admin") {
		t.Fatal("tenant admin may enter any company")
	}
	if !workflowWSCompanyAllowed("c1", "", "cashier") {
		t.Fatal("unscoped workflow")
	}
}
