package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSplitXFFParts_trimsAndDropsEmpty(t *testing.T) {
	t.Parallel()
	got := splitXFFParts(" 10.0.0.1 , , 10.0.0.2 ")
	want := []string{"10.0.0.1", "10.0.0.2"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("idx %d got %q want %q", i, got[i], want[i])
		}
	}
}

func TestClientIPFromRequest_usesForwardedHop(t *testing.T) {
	t.Parallel()
	r := httptestNewReq(t, "192.168.1.1:1234", "2.2.2.2, 3.3.3.3")
	ip, depth := clientIPFromRequest(r, 1)
	if depth != 2 {
		t.Fatalf("depth got %d want 2", depth)
	}
	if ip != "2.2.2.2" {
		t.Fatalf("ip got %q want 2.2.2.2", ip)
	}
}

func TestClientIPFromRequest_paddedChainStillFindsTheClient(t *testing.T) {
	t.Parallel()
	// The caller sent "9.9.9.9" itself; the edge appended the caller's real
	// address and nginx appended the edge's.
	r := httptestNewReq(t, "192.168.1.1:1234", "9.9.9.9, 8.8.8.8, 3.3.3.3")
	ip, depth := clientIPFromRequest(r, 1)
	if ip != "8.8.8.8" || depth != 3 {
		t.Fatalf("the client is counted from the right; got %q depth %d", ip, depth)
	}
}

// What the backend receives behind the production proxy (Railway edge ->
// nginx with $proxy_add_x_forwarded_for), HTTP_TRUSTED_PROXY_COUNT=1.
func TestClientIPFromRequest_ProductionEdgeShapes(t *testing.T) {
	t.Parallel()
	const nginx = "[fd12:3456:789a::7]:41000"
	cases := []struct {
		name, remote, xff, want string
	}{
		{"edge overwrote the header, nginx appended the edge", nginx, "203.0.113.7, 100.64.0.3", "203.0.113.7"},
		{"nginx real_ip trusted the edge and appended the client again", nginx, "203.0.113.7, 203.0.113.7", "203.0.113.7"},
		{"caller forged a header, edge appended", nginx, "10.0.0.1, 203.0.113.7, 100.64.0.3", "203.0.113.7"},
		{"caller forged a long header", nginx, "1.1.1.1, 2.2.2.2, 3.3.3.3, 203.0.113.7, 100.64.0.3", "203.0.113.7"},
		{"office proxy added the workstation", nginx, "192.168.10.24, 198.51.100.20, 100.64.0.3", "198.51.100.20"},
		{"IPv6 client", nginx, "2001:db8::17, 100.64.0.3", "2001:db8::17"},
		{"edge sent no header: only nginx's entry, nothing names the client", nginx, "100.64.0.3", "fd12:3456:789a::7"},
		{"entry is not an address", nginx, "unknown, 100.64.0.3", "fd12:3456:789a::7"},
		{"direct caller (not our proxy) is never believed", "198.51.100.99:5000", "203.0.113.7, 100.64.0.3", "198.51.100.99"},
	}
	for _, c := range cases {
		r := httptestNewReq(t, c.remote, c.xff)
		if got, _ := clientIPFromRequest(r, 1); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	// Two appending proxies behind the edge.
	r := httptestNewReq(t, nginx, "9.9.9.9, 203.0.113.7, 100.64.0.3, 10.0.0.5")
	if got, _ := clientIPFromRequest(r, 2); got != "203.0.113.7" {
		t.Errorf("count 2: got %q", got)
	}
}

func TestClientIPFromRequest_untrustedRemoteIgnoresXFF(t *testing.T) {
	t.Parallel()
	r := httptestNewReq(t, "203.0.113.9:443", "1.1.1.1, 203.0.113.9")
	ip, depth := clientIPFromRequest(r, 1)
	if depth != 0 || ip != "203.0.113.9" {
		t.Fatalf("got ip=%q depth=%d", ip, depth)
	}
}

func TestClientIPFromRequest_noTrustedProxiesUsesRemote(t *testing.T) {
	t.Parallel()
	r := httptestNewReq(t, "10.0.0.9:4444", "should-be-ignored")
	ip, depth := clientIPFromRequest(r, 0)
	if depth != 0 || ip != "10.0.0.9" {
		t.Fatalf("got ip=%q depth=%d", ip, depth)
	}
}

func TestClientIPFromRequest_prefersHostResolvedContextIP(t *testing.T) {
	t.Parallel()
	r := httptestNewReq(t, "10.0.0.9:4444", "9.9.9.9, 100.64.0.3")
	r = r.WithContext(WithResolvedClientIP(r.Context(), "203.0.113.55"))
	if got := ClientIPWithTrustedProxies(r, 1); got != "203.0.113.55" {
		t.Fatalf("ClientIPWithTrustedProxies got %q want 203.0.113.55", got)
	}
	if got := ClientIP(r); got != "203.0.113.55" {
		t.Fatalf("ClientIP got %q want 203.0.113.55", got)
	}
}

func TestIsWebSocketUpgrade_requiresGETAndKnownPath(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		method string
		path   string
		want   bool
	}{
		{"valid /api/v1/ws", http.MethodGet, "/api/v1/ws", true},
		{"valid interview canvas ws", http.MethodGet, "/api/v1/public/interview-canvas/tok123/ws", true},
		{"valid workflow ws", http.MethodGet, "/api/v1/public/workflow/tenants/t1/ws/wf1", true},
		{"spoofed POST on entity", http.MethodPost, "/api/v1/entities/Product", false},
		{"spoofed GET on entity", http.MethodGet, "/api/v1/entities/Product", false},
		{"POST on /api/v1/ws", http.MethodPost, "/api/v1/ws", false},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Upgrade", "websocket")
		req.Header.Set("Connection", "Upgrade")
		if got := isWebSocketUpgrade(req); got != tc.want {
			t.Errorf("%s: isWebSocketUpgrade = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestTruncateHeaderForLog(t *testing.T) {
	t.Parallel()
	long := make([]byte, 200)
	for i := range long {
		long[i] = 'a'
	}
	out := truncateHeaderForLog(string(long))
	if len(out) <= maxLoggedHeaderLen {
		t.Fatalf("expected truncation, len=%d", len(out))
	}
	if out[len(out)-len("...[truncated]"):] != "...[truncated]" {
		t.Fatalf("suffix: %q", out[len(out)-15:])
	}
}

func TestUserAgentAttrs_empty(t *testing.T) {
	t.Parallel()
	if ua := userAgentAttrs(""); ua != nil {
		t.Fatalf("expected nil, got %#v", ua)
	}
}

func httptestNewReq(t *testing.T, remoteAddr, xff string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = remoteAddr
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	return req
}
