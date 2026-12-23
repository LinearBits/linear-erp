//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/modules/apikeys"
	apikeyshttp "github.com/LinearBits/linear-erp/internal/modules/apikeys/handlers/http"
	apikeysrepo "github.com/LinearBits/linear-erp/internal/modules/apikeys/repository"
	apikeysservice "github.com/LinearBits/linear-erp/internal/modules/apikeys/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const serverKeyBudget = 200

// keysWorld is an approvalsWorld whose API can be called with an API key, as
// the server puts the middleware together.
type keysWorld struct {
	*approvalsWorld
	keys  http.Handler
	byKey http.Handler
}

func newKeysWorld(t *testing.T) *keysWorld {
	w := &keysWorld{approvalsWorld: newApprovalsWorld(t)}
	authz := pluginkit.AuthorizationFromRegistry(w.deps.Registry)
	for _, entity := range []string{"Vendor", "Warehouse"} {
		crud.RegisterConfiguredEntity(crud.EntityConfigFor(entity, "vendors"), w.deps)
	}
	repo := apikeysrepo.NewRepository(w.deps.DB)
	routes := apikeyshttp.NewRoutes(apikeysservice.NewService(repo), authz).WithRequestsPerMinute(serverKeyBudget)
	keys := chi.NewRouter()
	keys.Post("/companies/{companyId}/api-keys", routes.HandleCreateAPIKey)
	keys.Get("/companies/{companyId}/api-keys", routes.HandleListAPIKeys)
	keys.Get("/companies/{companyId}/api-keys/scopes", routes.HandleListScopes)
	keys.Post("/companies/{companyId}/api-keys/{keyId}/roll", routes.HandleRollAPIKey)
	w.keys = keys

	api := chi.NewRouter()
	api.Use(platformhttp.APIKeyMiddleware(apikeys.NewVerifierAdapter(repo).WithAuthorization(authz)))
	api.Use(ratelimit.APIKeyRateLimitMiddleware(nil, serverKeyBudget))
	api.Mount("/functions", w.functions)
	api.Mount("/entities", adaptershttp.NewEntityHandler(w.deps.CRUD, w.deps.TxMgr, nil, testutil.BusOutbox{Bus: w.bus}, authz).
		WithRegistry(crud.DefaultRegistry()).Routes())
	w.byKey = api
	return w
}

// manage sends to the company's key routes as user, with the roles they hold now.
func (w *keysWorld) manage(user, method, path string, body any) (int, map[string]any, string) {
	w.t.Helper()
	ctx, err := plugincaps.ContextForUser(w.ctx, pluginkit.AuthorizationFromRegistry(w.deps.Registry),
		plugincaps.AuthorizeRequest{UserID: user, TenantID: w.tenantID, CompanyID: w.companyID})
	if err != nil {
		w.t.Fatal(err)
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "/companies/"+w.companyID+"/api-keys"+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.keys.ServeHTTP(rec, req.WithContext(ctx))
	var out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out.Data, rec.Body.String()
}

func (w *keysWorld) newKey(user string, extra map[string]any, scopes ...string) (id, secret string) {
	w.t.Helper()
	body := map[string]any{"name": "Key " + uuid.NewString()[:6], "scopes": scopes}
	for k, v := range extra {
		body[k] = v
	}
	code, data, text := w.manage(user, http.MethodPost, "", body)
	if code != http.StatusCreated {
		w.t.Fatalf("create a key with %v: %d %s", scopes, code, text)
	}
	return data["id"].(string), data["key"].(string)
}

func (w *keysWorld) with(secret, method, path string, body any) (int, string) {
	w.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", secret)
	rec := httptest.NewRecorder()
	w.byKey.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func (w *keysWorld) wants(secret, method, path string, body any, code int) string {
	w.t.Helper()
	got, text := w.with(secret, method, path, body)
	if got != code {
		w.t.Fatalf("%s %s with the key: %d %s, want %d", method, path, got, text, code)
	}
	return text
}

// A key given suppliers reads or writes suppliers and nothing else, an earlier
// kind of key does what it did, and neither sees another workspace.
func TestAPIKeyGivenOneAreaOpensOnlyThat(t *testing.T) {
	w := newKeysWorld(t)
	admin := w.member("company_admin")
	supplier := map[string]any{"name": "Delta Paper", "email": "sales@delta.example.com"}

	_, writer := w.newKey(admin, nil, "read:vendor", "write:vendor")
	created := w.wants(writer, http.MethodPost, "/entities/Vendor", supplier, http.StatusCreated)
	var row struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(created), &row)
	id, _ := row.Data["id"].(string)
	w.wants(writer, http.MethodPut, "/entities/Vendor/"+id, map[string]any{"phone": "0100"}, http.StatusOK)
	if text := w.wants(writer, http.MethodGet, "/entities/Vendor", nil, http.StatusOK); !strings.Contains(text, "Delta Paper") {
		t.Fatalf("the key does not list its supplier: %s", text)
	}
	w.wants(writer, http.MethodDelete, "/entities/Vendor/"+id, nil, http.StatusForbidden)
	w.wants(writer, http.MethodGet, "/entities/Customer", nil, http.StatusForbidden)

	_, reader := w.newKey(admin, nil, "read:vendor")
	w.wants(reader, http.MethodGet, "/entities/Vendor/"+id, nil, http.StatusOK)
	w.wants(reader, http.MethodPost, "/entities/Vendor", supplier, http.StatusForbidden)

	_, earlier := w.newKey(admin, nil, "read:sales", "write:sales")
	w.wants(earlier, http.MethodPost, "/entities/Customer", map[string]any{"full_name": "Mona"}, http.StatusCreated)
	w.wants(earlier, http.MethodGet, "/entities/Customer", nil, http.StatusOK)
	w.wants(earlier, http.MethodGet, "/entities/Vendor", nil, http.StatusForbidden)

	w.tenantID, w.companyID = uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(w.ctx, t, w.db, w.tenantID, w.companyID, "IT Other", "Other")
	_, stranger := w.newKey(w.member("company_admin"), nil, "read:vendor", "write:vendor")
	if text := w.wants(stranger, http.MethodGet, "/entities/Vendor", nil, http.StatusOK); strings.Contains(text, "Delta Paper") {
		t.Fatalf("another workspace's key reads the supplier: %s", text)
	}
	if code, text := w.with(stranger, http.MethodPut, "/entities/Vendor/"+id, map[string]any{"phone": "0200"}); code < 400 {
		t.Fatalf("another workspace's key changed the supplier: %d %s", code, text)
	}
}

// A key can do no more than the person who made it, when it is made and at
// every request after.
func TestAPIKeyAreasStayWithinTheirCreator(t *testing.T) {
	w := newKeysWorld(t)
	custom := func(fields string, perms ...string) string {
		return seedCustomRole(w.ctx, t, w.db, w.tenantID, fields, append(perms, "apikey:view", "apikey:create")...)
	}
	staff := func(roleID string, branches ...string) string {
		id := w.member("employee")
		w.exec(`UPDATE user_roles SET role_id = $2, warehouse_ids = COALESCE($3::text[], '{}') WHERE auth_user_id = $1`, id, roleID, branches)
		return id
	}
	refused := func(user, says string, scopes ...string) {
		t.Helper()
		code, _, text := w.manage(user, http.MethodPost, "", map[string]any{"name": "No", "scopes": scopes})
		if code != http.StatusForbidden || !strings.Contains(text, says) {
			t.Fatalf("a key with %v: %d %s, want it refused with %q", scopes, code, text, says)
		}
	}
	admin := w.member("company_admin")
	if code, _, text := w.manage(admin, http.MethodPost, "", map[string]any{"name": "No", "scopes": []string{"read:payslip"}}); code != http.StatusUnprocessableEntity {
		t.Fatalf("a key for payslips: %d %s", code, text)
	}

	stores := custom(`{}`, "warehouse:view", "vendor:view")
	keeper := staff(stores)
	id, secret := w.newKey(keeper, nil, "read:vendor", "read:warehouse")
	w.wants(secret, http.MethodGet, "/entities/Vendor", nil, http.StatusOK)
	refused(keeper, "you do not hold vendor:create", "write:vendor")
	refused(keeper, "you do not hold journalentry:view", "read:warehouse", "read:journalentry")

	// What the form offers is what would be accepted.
	_, offered, _ := w.manage(keeper, http.MethodGet, "/scopes", nil)
	offers := map[string]string{}
	for _, item := range offered["areas"].([]any) {
		area := item.(map[string]any)
		for _, verb := range []string{"read", "write"} {
			if set, ok := area[verb].(map[string]any); ok {
				why, _ := set["refused"].(string)
				offers[set["scope"].(string)] = why
			}
		}
	}
	if offers["read:vendor"] != "" || offers["write:vendor"] == "" || offers["read:journalentry"] == "" || offered["requests_a_minute"] != float64(serverKeyBudget) {
		t.Fatalf("offered %v", offered)
	}

	// Somebody held to a branch, or whose role hides a field, sees less than a
	// key would, and may not take over the secret of one that shows it all.
	branch := staff(custom(`{}`, "warehouse:view", "vendor:view"), uuid.NewString())
	refused(branch, "covers only some of these records", "read:warehouse")
	partial := staff(custom(`{"vendor":{"email":false}}`, "warehouse:view", "vendor:view"))
	refused(partial, "hides some details", "read:vendor")
	for _, user := range []string{branch, partial} {
		if code, _, text := w.manage(user, http.MethodPost, "/"+id+"/roll", nil); code != http.StatusForbidden {
			t.Fatalf("rolled by somebody who sees less: %d %s", code, text)
		}
	}

	// The key loses what its creator loses, at the next request.
	w.exec(`UPDATE user_roles SET warehouse_ids = ARRAY[$2] WHERE auth_user_id = $1`, keeper, uuid.NewString())
	w.wants(secret, http.MethodGet, "/entities/Vendor", nil, http.StatusUnauthorized)
	w.exec(`UPDATE user_roles SET warehouse_ids = '{}', role_id = $2 WHERE auth_user_id = $1`, keeper, custom(`{}`, "warehouse:view"))
	w.wants(secret, http.MethodGet, "/entities/Warehouse", nil, http.StatusOK)
	w.wants(secret, http.MethodGet, "/entities/Vendor", nil, http.StatusForbidden)
}

func TestAPIKeyHasABudgetOfItsOwn(t *testing.T) {
	w := newKeysWorld(t)
	admin := w.member("company_admin")
	budget := func(n int) map[string]any { return map[string]any{"rate_limit_per_min": n} }
	for _, n := range []int{0, -3, serverKeyBudget + 1} {
		body := budget(n)
		body["name"], body["scopes"] = "No", []string{"read:vendor"}
		if code, _, text := w.manage(admin, http.MethodPost, "", body); code != http.StatusUnprocessableEntity || !strings.Contains(text, "between 1 and 200") {
			t.Fatalf("a limit of %d: %d %s", n, code, text)
		}
	}
	id, slow := w.newKey(admin, budget(2), "read:vendor")
	_, free := w.newKey(admin, nil, "read:vendor")
	for range 2 {
		w.wants(slow, http.MethodGet, "/entities/Vendor", nil, http.StatusOK)
	}
	w.wants(slow, http.MethodGet, "/entities/Vendor", nil, http.StatusTooManyRequests)
	for range 5 {
		w.wants(free, http.MethodGet, "/entities/Vendor", nil, http.StatusOK)
	}
	if _, _, text := w.manage(admin, http.MethodGet, "", nil); strings.Count(text, `"rate_limit_per_min":2`) != 1 || strings.Count(text, "rate_limit_per_min") != 1 {
		t.Fatalf("the list says %s", text)
	}
	if got := w.text(`SELECT metadata->>'requests_a_minute' FROM audit_logs WHERE entity_id = $1 AND action = 'create'`, id); got != "2" {
		t.Fatalf("the audit log says %q", got)
	}
}

// What a key entered is its owner's: they may not approve it themselves.
func TestAPIKeyOwnerCannotApproveWhatTheKeyEntered(t *testing.T) {
	w := newKeysWorld(t)
	w.chain(`[{"name":"Sales","approver":{"type":"role","role":"manager"},"required_approvals":1}]`)
	owner, other := w.member("company_admin"), w.member("manager")
	_, secret := w.newKey(owner, nil, "read:customer", "write:customer")
	created := w.wants(secret, http.MethodPost, "/entities/Customer", map[string]any{"full_name": "Hoda", "credit_limit": 900, "allow_credit": true}, http.StatusCreated)
	var row struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal([]byte(created), &row)
	customer, _ := row.Data["id"].(string)
	request := w.text(`SELECT id FROM approval_workflows WHERE entity_id = $1`, customer)

	decide := map[string]any{"approval_id": request, "decision": approve}
	w.refused(owner, "company_admin", "decideApprovalRequest", decide, "a record you entered")
	if got := w.limit(customer); got != "0" {
		t.Fatalf("the owner's own approval raised the limit to %s", got)
	}
	w.ok(other, "manager", "decideApprovalRequest", decide)
	if got := w.limit(customer); got != "900" {
		t.Fatalf("approved by somebody else, the limit is %s", got)
	}
}
