//go:build integration

package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const (
	serverProcess    = "ERP_TEST_SERVER_PROCESS"
	serverBackground = "ERP_TEST_SERVER_BACKGROUND"
	serverReady      = "server is listening on "
)

// startBackground runs what a deployed server does beside its requests that
// automations depend on: the modules' own workers and the delivery of events.
func (s *testServer) startBackground(ctx context.Context) {
	s.core.moduleRegistry.startBackgroundModules(ctx)
	go s.core.eventOutbox.RunPoller(ctx, s.bus, 50*time.Millisecond, 100)
}

// TestServerProcess is one server of the tests that run two, in a process of
// its own: caches, tickets and limits live in package variables, so two servers
// in one process would share them by accident.
func TestServerProcess(t *testing.T) {
	if os.Getenv(serverProcess) != "1" {
		return
	}
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	booted, err := newTestServer(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer booted.cleanup(ctx)
	if os.Getenv(serverBackground) == "1" {
		background, stop := context.WithCancel(ctx)
		defer stop()
		booted.startBackground(background)
	}
	jwtMgr, eventBus := booted.core.jwtMgr, booted.bus
	mux := http.NewServeMux()
	mux.Handle("/", booted.handler)
	mux.HandleFunc("GET /test/audit-drained", func(w http.ResponseWriter, _ *http.Request) {
		stats := booted.core.auditPool.Stats()
		switch {
		case stats.Failed != 0 || stats.Dropped != 0:
			w.WriteHeader(http.StatusInternalServerError)
		case stats.Written != stats.Submitted || stats.QueueDepth != 0:
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("/test/token", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		role := q.Get("role")
		if role == "" {
			role = "tenant_admin"
		}
		token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(q.Get("user"), q.Get("tenant"), "", role))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, token)
	})
	mux.HandleFunc("/test/sale", func(_ http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		eventBus.Publish(r.Context(), events.Event{
			Type: events.SaleCreated, TenantID: q.Get("tenant"), CompanyID: q.Get("company"), EntityID: "sale-1",
			Payload: map[string]any{"entity_type": "Sale"},
		})
	})
	mux.HandleFunc("/test/signout", func(_ http.ResponseWriter, r *http.Request) {
		platformauth.SignOutUserEverywhere(r.URL.Query().Get("user"))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	fmt.Println(serverReady + server.URL)
	_, _ = io.Copy(io.Discard, os.Stdin) // until the test closes it
}

func startServerProcess(t *testing.T, environment ...string) (url string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestServerProcess$", "-test.v")
	cmd.Env = append(os.Environ(), serverProcess+"=1", "APP_ENV=development", "RATE_LIMIT_PER_MIN=100000",
		"DATABASE_URL="+testutil.RequireIntegrationDB(t),
		"JWT_SECRET=two-servers-on-one-database-test-secret-0123456789", "APP_ENCRYPTION_KEY="+strings.Repeat("0123456789abcdef", 4))
	cmd.Env = append(cmd.Env, environment...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close(); _ = cmd.Wait() })
	lines := bufio.NewScanner(stdout)
	lines.Buffer(nil, 1<<20)
	var log []string
	for lines.Scan() {
		if at, found := strings.CutPrefix(lines.Text(), serverReady); found {
			go func() { _, _ = io.Copy(io.Discard, stdout) }()
			return at
		}
		log = append(log, lines.Text())
	}
	t.Fatalf("the server process did not start:\n%s", strings.Join(log, "\n"))
	return ""
}

type liveSocket struct {
	conn     *websocket.Conn
	messages chan adaptershttp.WSMessage
}

func openLive(t *testing.T, server, tenantID, companyID string, protocols ...string) (*liveSocket, int) {
	t.Helper()
	dialer := websocket.Dialer{Subprotocols: append([]string{adaptershttp.WsAppSubprotocol}, protocols...)}
	conn, resp, err := dialer.Dial(
		"ws"+strings.TrimPrefix(server, "http")+"/api/v1/ws?tenant_id="+tenantID+"&company_id="+companyID,
		http.Header{"Origin": {server}},
	)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		if resp == nil {
			t.Fatal(err)
		}
		return nil, resp.StatusCode
	}
	s := &liveSocket{conn: conn, messages: make(chan adaptershttp.WSMessage, 1000)}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		defer close(s.messages)
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			for line := range strings.SplitSeq(string(raw), "\n") {
				var m adaptershttp.WSMessage
				if json.Unmarshal([]byte(line), &m) == nil {
					s.messages <- m
				}
			}
		}
	}()
	return s, resp.StatusCode
}

// waitFor reads until ok, and reports a closed connection as false.
func (s *liveSocket) waitFor(t *testing.T, what string, ok func(adaptershttp.WSMessage) bool) bool {
	t.Helper()
	timeout := time.After(15 * time.Second)
	for {
		select {
		case m, open := <-s.messages:
			if !open {
				return false
			}
			if ok(m) {
				return true
			}
		case <-timeout:
			t.Fatalf("waited in vain for: %s", what)
		}
	}
}

func onlineUsers(m adaptershttp.WSMessage) map[string]bool {
	if m.Type != "presence_sync" {
		return nil
	}
	online := map[string]bool{}
	data, _ := m.Data.(map[string]any)
	users, _ := data["users"].([]any)
	for _, u := range users {
		user, _ := u.(map[string]any)
		id, _ := user["user_id"].(string)
		online[id] = true
	}
	return online
}

func call(t *testing.T, method, url, token, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+req.Host)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return send(t, req)
}

func send(t *testing.T, req *http.Request) (int, string) {
	t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func TestTwoServersActAsOne(t *testing.T) {
	ctx := t.Context()
	pool := testutil.OpenIntegrationPool(t, ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	tenantID, companyID, otherTenant, otherCompany := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	amina, bilal, carol := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for tenant, company := range map[string]string{tenantID: companyID, otherTenant: otherCompany} {
		exec(`INSERT INTO tenants (id, name) VALUES ($1, 'Two servers')`, tenant)
		exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Shop', 'USD')`, company, tenant)
	}
	for user, tenant := range map[string]string{amina: tenantID, bilal: tenantID, carol: otherTenant} {
		exec(`INSERT INTO workspace_members (id, tenant_id, email, full_name, status) VALUES ($1, $2, $3, 'Someone', 'active')`, user, tenant, user+"@test.local")
		exec(`INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_active, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, NULL, 'tenant_admin', true, NOW(), NOW())`, user, tenant)
	}
	t.Cleanup(func() {
		for _, tenant := range []string{tenantID, otherTenant} {
			_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM tenants WHERE id = $1`, tenant)
		}
	})

	first, second := startServerProcess(t), startServerProcess(t)
	token := func(user, tenant string) string {
		status, body := call(t, http.MethodGet, first+"/test/token?user="+user+"&tenant="+tenant, "", "")
		if status != http.StatusOK {
			t.Fatalf("token: %d %s", status, body)
		}
		return body
	}
	aminaToken, bilalToken := token(amina, tenantID), token(bilal, tenantID)

	// A ticket from the first server opens a connection on the second, once.
	status, body := call(t, http.MethodPost, first+"/api/v1/ws/ticket", aminaToken, "")
	var issued struct {
		Data   struct{ Ticket string }
		Ticket string
	}
	if err := json.Unmarshal([]byte(body), &issued); status != http.StatusOK || err != nil {
		t.Fatalf("ticket: %d %s %v", status, body, err)
	}
	ticket := issued.Ticket + issued.Data.Ticket
	onSecond, status := openLive(t, second, tenantID, companyID, ticket)
	if onSecond == nil {
		t.Fatalf("the second server refused the first one's ticket: %d", status)
	}
	for _, server := range []string{first, second} {
		if again, status := openLive(t, server, tenantID, companyID, ticket); again != nil || status != http.StatusUnauthorized {
			t.Fatalf("a used ticket on %s answered %d", server, status)
		}
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ws_tickets`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d tickets are left (%v)", left, err)
	}
	onFirst, _ := openLive(t, first, tenantID, companyID, bilalToken)
	stranger, _ := openLive(t, second, otherTenant, otherCompany, token(carol, otherTenant))
	if onFirst == nil || stranger == nil {
		t.Fatal("a signed-in person could not connect")
	}

	// Who is online on one server is seen on the other.
	track := func(s *liveSocket, name string) {
		if err := s.conn.WriteJSON(map[string]any{"type": "presence_track", "data": map[string]any{"name": name}}); err != nil {
			t.Fatal(err)
		}
	}
	track(onFirst, "Bilal")
	onSecond.waitFor(t, "the second server shows who is on the first", func(m adaptershttp.WSMessage) bool { return onlineUsers(m)[bilal] })
	track(onSecond, "Amina")
	onFirst.waitFor(t, "the first server shows both", func(m adaptershttp.WSMessage) bool {
		online := onlineUsers(m)
		return online[amina] && online[bilal]
	})

	// A sale made through the first server reaches the people on the second, and
	// nobody in another workspace.
	if status, body := call(t, http.MethodPost, first+"/test/sale?tenant="+tenantID+"&company="+companyID, "", ""); status != http.StatusOK {
		t.Fatalf("sale: %d %s", status, body)
	}
	onSecond.waitFor(t, "a change made on the first server", func(m adaptershttp.WSMessage) bool {
		data, _ := m.Data.(map[string]any)
		return m.Type == "entity_change" && data["entity_id"] == "sale-1"
	})

	// Rules on who may reach the workspace, saved through one server, are not
	// left over on the other, which had just read them.
	allowlist := "/api/v1/tenants/" + tenantID + "/security/ip-allowlist"
	if status, body := call(t, http.MethodGet, second+allowlist, aminaToken, ""); status != http.StatusOK || strings.Contains(body, "127.0.0.0/8") {
		t.Fatalf("allowlist before: %d %s", status, body)
	}
	if status, body := call(t, http.MethodPut, first+allowlist, aminaToken, `{"allowed_cidrs":["127.0.0.0/8"],"enforce_on_web":true}`); status != http.StatusOK {
		t.Fatalf("save the allowlist: %d %s", status, body)
	}
	until := time.Now().Add(10 * time.Second)
	for {
		status, body := call(t, http.MethodGet, second+allowlist, aminaToken, "")
		if status == http.StatusOK && strings.Contains(body, "127.0.0.0/8") {
			break
		}
		if time.Now().After(until) {
			t.Fatalf("the second server still has the old allowlist: %d %s", status, body)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Five tries a minute are five on both servers together.
	limited := func(server string) bool {
		status, _ := call(t, http.MethodPost, server+"/api/v1/functions/requestPasswordReset", "", `{"email":"nobody@test.local"}`)
		return status == http.StatusTooManyRequests
	}
	for i, server := range []string{first, first, first, second, second} {
		if limited(server) {
			t.Fatalf("try %d was refused", i+1)
		}
	}
	time.Sleep(time.Second) // what was counted goes out twice a second
	if !limited(first) || !limited(second) {
		t.Fatal("a sixth try passed on one of the servers")
	}

	// Signed out on the first server: the connection to the second closes and
	// she is gone from the first one's list.
	if status, _ := call(t, http.MethodPost, first+"/test/signout?user="+amina, "", ""); status != http.StatusOK {
		t.Fatalf("sign out: %d", status)
	}
	if onSecond.waitFor(t, "the connection closes", func(adaptershttp.WSMessage) bool { return false }) {
		t.Fatal("the signed-out person is still connected")
	}
	onFirst.waitFor(t, "she is gone from the list", func(m adaptershttp.WSMessage) bool {
		online := onlineUsers(m)
		return online[bilal] && !online[amina]
	})
	for {
		select {
		case m := <-stranger.messages:
			if m.Type == "entity_change" || onlineUsers(m)[amina] || onlineUsers(m)[bilal] {
				t.Fatalf("another workspace received %+v", m)
			}
			continue
		default:
		}
		break
	}
}
