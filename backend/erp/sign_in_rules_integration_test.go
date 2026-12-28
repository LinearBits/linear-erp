//go:build integration

package erp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

type signInCaller struct {
	t         *testing.T
	rt        *Runtime
	tenantID  string
	companyID string
}

// signedIn is a person and how, and how long ago, they signed in to LinearBits.
type signedIn struct {
	email, profile, method string
	ago                    time.Duration
}

func (c signInCaller) headers(who signedIn) http.Header {
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set("X-Test-Pad-Email", who.email)
	if who.profile != "" {
		h.Set("X-Test-Pad-Profile", who.profile)
	}
	h.Set("X-Test-Pad-Method", who.method)
	h.Set("X-Test-Pad-Signed-In", time.Now().Add(-who.ago).UTC().Format(time.RFC3339))
	h.Set("X-Tenant-ID", c.tenantID)
	h.Set("X-Company-ID", c.companyID)
	h.Set("Origin", testOrigin)
	return h
}

func (c signInCaller) call(who signedIn, function, body string) (int, map[string]any) {
	c.t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/"+function, strings.NewReader(body))
	req.Header = c.headers(who)
	rec := httptest.NewRecorder()
	c.rt.Handler().ServeHTTP(rec, req)
	out := map[string]any{}
	require.NoError(c.t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	return rec.Code, out
}

func (c signInCaller) opens(who signedIn) (int, map[string]any) {
	c.t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context?surface=tenant", nil)
	req.Header = c.headers(who)
	rec := httptest.NewRecorder()
	c.rt.Handler().ServeHTTP(rec, req)
	out := map[string]any{}
	require.NoError(c.t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	return rec.Code, out
}

func (c signInCaller) save(who signedIn, body string) {
	c.t.Helper()
	code, out := c.call(who, "updateWorkspaceSignInRules", body)
	require.Equal(c.t, http.StatusOK, code, "%v", out)
}

func TestWorkspaceSignInRules(t *testing.T) {
	ctx := context.Background()
	rt, pool := openIntegrationRuntime(ctx, t)
	ownerEmail, managerEmail := uniqueEmail("rules-owner"), uniqueEmail("rules-manager")
	ws, err := provision(ctx, rt, ownerEmail, "Rules Store")
	require.NoError(t, err)
	other, err := provision(ctx, rt, uniqueEmail("rules-other"), "Other Store")
	require.NoError(t, err)
	invite := seedInvitation(ctx, t, pool, managerEmail, ws.TenantID, ws.CompanyID, "manager", time.Now().Add(time.Hour))
	managerProfile := uuid.NewString()
	manager, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{ProfileID: managerProfile, Email: managerEmail, InvitationID: invite})
	require.NoError(t, err)

	c := signInCaller{t: t, rt: rt, tenantID: ws.TenantID, companyID: ws.CompanyID}
	owner := signedIn{email: ownerEmail, method: "google", ago: time.Minute}
	byPassword := signedIn{email: managerEmail, profile: managerProfile, method: "password", ago: 3 * time.Hour}
	byGoogle := signedIn{email: managerEmail, profile: managerProfile, method: "google", ago: 3 * time.Hour}
	unsaid := signedIn{email: managerEmail, profile: managerProfile, ago: 3 * time.Hour}
	open := func(who signedIn, want int) map[string]any {
		t.Helper()
		code, out := c.opens(who)
		require.Equal(t, want, code, "%s with %q: %v", who.email, who.method, out)
		return out
	}

	// Nothing is asked until an owner asks for it.
	for _, who := range []signedIn{owner, byPassword, unsaid} {
		open(who, http.StatusOK)
	}
	code, out := c.call(owner, "getWorkspaceSignInRules", `{}`)
	require.Equal(t, http.StatusOK, code, "%v", out)
	rules := out["data"].(map[string]any)
	require.Equal(t, true, rules["applies"])
	require.Empty(t, rules["allowed_methods"])
	require.EqualValues(t, 0, rules["max_session_hours"])
	require.Equal(t, "google", rules["your_method"])
	require.Equal(t, []any{"password", "google", "github", "phone", "wallet"}, rules["offered_methods"])

	t.Run("who may choose, and what", func(t *testing.T) {
		for _, tc := range []struct {
			name, body string
			who        signedIn
			want       int
		}{
			{"a manager", `{"max_session_hours":8}`, byGoogle, http.StatusForbidden},
			{"an unknown method", `{"allowed_methods":["google","carrier-pigeon"]}`, owner, http.StatusUnprocessableEntity},
			{"a list without the owner's own way in", `{"allowed_methods":["password"]}`, owner, http.StatusUnprocessableEntity},
			{"an owner whose own way in is not known", `{"allowed_methods":["google"]}`, signedIn{email: ownerEmail}, http.StatusUnprocessableEntity},
			{"longer than LinearBits keeps a sign-in", `{"max_session_hours":721}`, owner, http.StatusUnprocessableEntity},
			{"a field that is not there", `{"require_two_step":true}`, owner, http.StatusBadRequest},
		} {
			code, out := c.call(tc.who, "updateWorkspaceSignInRules", tc.body)
			require.Equal(t, tc.want, code, "%s: %v", tc.name, out)
		}
	})

	t.Run("only accepted methods open the workspace", func(t *testing.T) {
		c.save(owner, `{"allowed_methods":["google"]}`)
		refused := open(byPassword, http.StatusForbidden)["error"].(map[string]any)
		require.Contains(t, refused["message"], "opens only for people who signed in with Google")
		require.Equal(t, map[string]any{"sign_in_again": "method", "accepted_methods": []any{"google"}}, refused["details"])
		open(unsaid, http.StatusForbidden)
		open(byGoogle, http.StatusOK)
		// The other workspace asks nothing.
		openWorkspace(ctx, t, rt, ownerEmailOf(ctx, t, rt, other), other.TenantID)
	})

	t.Run("the rules follow the member into search", func(t *testing.T) {
		sku := "RULE-" + uuid.NewString()[:8]
		_, err := pool.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, sku) VALUES ($1, $2, $3, 'Rules product', $4)`,
			uuid.NewString(), ws.TenantID, ws.CompanyID, sku)
		require.NoError(t, err)
		find := func(method string) int {
			ctx := erpcontract.WithSignIn(ctx, erpcontract.SignIn{Method: method, At: time.Now()})
			hits, err := rt.SearchWorkspaceEntities(ctx, managerProfile, managerEmail, ws.TenantID, sku, 10)
			require.NoError(t, err)
			return len(hits)
		}
		require.Equal(t, 1, find("google"))
		require.Zero(t, find("password"))
		require.Zero(t, find(""))
		var refused *ClientError
		require.ErrorAs(t, rt.CheckSignIn(erpcontract.WithSignIn(ctx, erpcontract.SignIn{Method: "password", At: time.Now()}), ws.TenantID, manager.ERPUserID), &refused)
		require.Equal(t, http.StatusForbidden, refused.Status)
	})

	t.Run("and into what an assistant reads and writes", func(t *testing.T) {
		as := func(method string) context.Context {
			return erpcontract.WithSignIn(ctx, erpcontract.SignIn{Method: method, At: time.Now()})
		}
		profileID := managerProfile
		all := func(ctx context.Context) map[string]error {
			errs := map[string]error{}
			_, errs["entities"] = rt.ListWorkspaceEntities(ctx, profileID, managerEmail, ws.TenantID, ws.CompanyID)
			_, errs["describe"] = rt.DescribeWorkspaceEntity(ctx, profileID, managerEmail, ws.TenantID, ws.CompanyID, "Product")
			_, err := rt.ListWorkspaceRecords(ctx, profileID, managerEmail, erpcontract.ERPEntityListParams{TenantID: ws.TenantID, CompanyID: ws.CompanyID, Entity: "Product"})
			errs["list"] = err
			created, err := rt.CreateWorkspaceRecord(ctx, profileID, managerEmail, erpcontract.ERPEntityWriteParams{
				TenantID: ws.TenantID, CompanyID: ws.CompanyID, Entity: "Product", Data: map[string]any{"name": "Lamp " + uuid.NewString()[:8], "sku": "LAMP-" + uuid.NewString()[:8]},
			})
			errs["create"] = err
			id := uuid.NewString()
			if err == nil {
				id = created.Record["id"].(string)
			}
			_, errs["get"] = rt.GetWorkspaceRecord(ctx, profileID, managerEmail, ws.TenantID, ws.CompanyID, "Product", id)
			_, errs["update"] = rt.UpdateWorkspaceRecord(ctx, profileID, managerEmail, erpcontract.ERPEntityWriteParams{
				TenantID: ws.TenantID, CompanyID: ws.CompanyID, Entity: "Product", ID: id, Data: map[string]any{"name": "Desk lamp " + uuid.NewString()[:8]},
			})
			return errs
		}
		refusedAll := func(ctx context.Context, says string) {
			t.Helper()
			for name, err := range all(ctx) {
				var refused *ClientError
				require.ErrorAs(t, err, &refused, name)
				require.Equal(t, http.StatusForbidden, refused.Status, name)
				require.Contains(t, refused.Message, says, name)
			}
		}
		for name, err := range all(as("google")) {
			require.NoError(t, err, name)
		}
		refusedAll(as("password"), "opens only for people who signed in with Google")
		// An assistant's own token says nothing about how the person signed in.
		refusedAll(ctx, "opens only for people who signed in with Google")

		security := rt.app.ModuleServices().Deps.TenantSecurity
		allow := func(web, api bool) {
			require.NoError(t, security.Upsert(ctx, erpsecurity.Settings{
				TenantID: ws.TenantID, AllowedCIDRs: []string{"203.0.113.0/24"}, EnforceOnWeb: web, EnforceOnAPI: api,
			}))
		}
		for _, on := range [][2]bool{{true, false}, {false, true}} {
			allow(on[0], on[1])
			refusedAll(as("google"), "only from the networks")
			hits, err := rt.SearchWorkspaceEntities(as("google"), managerProfile, managerEmail, ws.TenantID, "Lamp", 10)
			require.NoError(t, err)
			require.Empty(t, hits)
		}
		allow(false, false)
		for name, err := range all(as("google")) {
			require.NoError(t, err, name)
		}
	})

	t.Run("a host route opens only from the workspace's networks", func(t *testing.T) {
		from := func(method, ip string) context.Context {
			ctx := erpcontract.WithSignIn(ctx, erpcontract.SignIn{Method: method, At: time.Now()})
			if ip == "" {
				return ctx
			}
			return erpcontract.WithClientIP(ctx, ip)
		}
		security := rt.app.ModuleServices().Deps.TenantSecurity
		allow := func(web, api bool) {
			require.NoError(t, security.Upsert(ctx, erpsecurity.Settings{
				TenantID: ws.TenantID, AllowedCIDRs: []string{"203.0.113.0/24"}, EnforceOnWeb: web, EnforceOnAPI: api,
			}))
		}
		refused := func(ctx context.Context, says string) {
			t.Helper()
			var refused *ClientError
			require.ErrorAs(t, rt.CheckSignIn(ctx, ws.TenantID, manager.ERPUserID), &refused)
			require.Equal(t, http.StatusForbidden, refused.Status)
			require.Contains(t, refused.Message, says)
		}

		allow(true, false)
		require.NoError(t, rt.CheckSignIn(from("google", "203.0.113.9"), ws.TenantID, manager.ERPUserID))
		for _, outside := range []string{"198.51.100.4", "2001:db8::1", "not-an-address", ""} {
			refused(from("google", outside), "only from the networks")
		}
		// Being on the network does not excuse the sign-in rules.
		refused(from("password", "203.0.113.9"), "opens only for people who signed in with Google")
		// A workspace without a list asks nothing.
		require.NoError(t, rt.CheckSignIn(from("google", ""), other.TenantID, other.ERPUserID))

		// A host route is a person in a browser: a list kept for API keys only
		// does not apply to it.
		allow(false, true)
		require.NoError(t, rt.CheckSignIn(from("google", "198.51.100.4"), ws.TenantID, manager.ERPUserID))
		require.NoError(t, rt.CheckSignIn(from("google", ""), ws.TenantID, manager.ERPUserID))
		allow(false, false)
	})

	t.Run("the only owner left is never shut out", func(t *testing.T) {
		withPassword := signedIn{email: ownerEmail, method: "password", ago: time.Minute}
		open(withPassword, http.StatusOK)
		c.save(withPassword, `{"max_session_hours":0}`)

		second := uuid.NewString()
		_, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, created_at, updated_at)
			VALUES ($1, $2, $3, 'x', 'Second Owner', 'active', now(), now())`, second, ws.TenantID, uniqueEmail("rules-second"))
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO user_roles (id, member_id, tenant_id, role_type, is_active, status, assigned_date, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2::uuid, 'tenant_admin', true, 'active', now(), now(), now())`, second, ws.TenantID)
		require.NoError(t, err)
		require.Eventually(t, func() bool { code, _ := c.opens(withPassword); return code == http.StatusForbidden }, 20*time.Second, 500*time.Millisecond,
			"with another owner, the rule holds for this one too")
		_, err = pool.Exec(ctx, `UPDATE workspace_members SET status = 'inactive' WHERE id = $1`, second)
		require.NoError(t, err)
		require.Eventually(t, func() bool { code, _ := c.opens(withPassword); return code == http.StatusOK }, 20*time.Second, 500*time.Millisecond,
			"alone again, the owner is let in")
	})

	t.Run("a sign-in counts for as long as the workspace says", func(t *testing.T) {
		c.save(owner, `{"allowed_methods":[],"max_session_hours":2}`)
		refused := open(byPassword, http.StatusForbidden)["error"].(map[string]any)
		require.Contains(t, refused["message"], "sign in again every 2 hours")
		require.Equal(t, map[string]any{"sign_in_again": "age", "max_session_hours": 2.0}, refused["details"])
		fresh := byPassword
		fresh.ago = time.Minute
		open(fresh, http.StatusOK)
		// No exception for an owner: signing in again is all it takes.
		open(signedIn{email: ownerEmail, method: "google", ago: 3 * time.Hour}, http.StatusForbidden)
	})

	t.Run("a live connection meets the same rules and ends with the sign-in", func(t *testing.T) {
		server := httptest.NewServer(rt.Handler())
		defer server.Close()
		dial := func(who signedIn) (*websocket.Conn, int) {
			h := c.headers(who)
			h.Del("Content-Type")
			conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+
				"/api/v1/ws?tenant_id="+ws.TenantID+"&company_id="+ws.CompanyID, h)
			require.NotNil(t, resp, "%v", err)
			defer resp.Body.Close()
			return conn, resp.StatusCode
		}
		conn, code := dial(byPassword)
		require.Nil(t, conn)
		require.Equal(t, http.StatusForbidden, code)
		conn, code = dial(signedIn{email: managerEmail, profile: managerProfile, method: "password", ago: 2*time.Hour - 4*time.Second})
		require.NotNil(t, conn, "answered %d", code)
		defer conn.Close()
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(20*time.Second)))
		var readErr error
		for readErr == nil {
			_, _, readErr = conn.ReadMessage()
		}
		require.NotContains(t, readErr.Error(), "timeout", "the connection outlived the sign-in")
	})

	t.Run("a token cannot carry a member past the rules", func(t *testing.T) {
		claimReq := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context", nil)
		claimReq.Header.Set("X-Test-Pad-Email", managerEmail)
		claimReq.Header.Set("X-Test-Pad-Profile", managerProfile)
		claimReq.Header.Set("X-Tenant-ID", ws.TenantID)
		cl, err := rt.resolveRequestSessionClaims(claimReq)
		require.NoError(t, err)
		require.NotNil(t, cl)
		token, err := rt.app.ModuleServices().Deps.JWT.GenerateTokenFromClaims(cl)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Origin", testOrigin)
		rec := httptest.NewRecorder()
		rt.Handler().ServeHTTP(rec, req)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "sign_in_again")
	})

	t.Run("what LinearBits cannot do is refused, not promised", func(t *testing.T) {
		code, out := c.call(owner, "updateTenantWorkspacePolicies", `{"mfa_enforcement":"all"}`)
		require.Equal(t, http.StatusConflict, code, "%v", out)
		code, out = c.call(owner, "updateTenantSsoConfig", `{"enabled":true}`)
		require.Equal(t, http.StatusConflict, code, "%v", out)
	})

	t.Run("every change is in the log, and a save that changes nothing is not", func(t *testing.T) {
		var entries int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE tenant_id = $1 AND entity_type = 'SignInRules'`, ws.TenantID).Scan(&entries))
		require.Equal(t, 2, entries)
	})
}

func ownerEmailOf(ctx context.Context, t *testing.T, rt *Runtime, ws *ProvisionWorkspaceResult) string {
	t.Helper()
	services := rt.app.ModuleServices()
	var email string
	require.NoError(t, services.Deps.DB.QueryRow(ctx, `SELECT email FROM workspace_members WHERE id = $1`, ws.ERPUserID).Scan(&email))
	return email
}
