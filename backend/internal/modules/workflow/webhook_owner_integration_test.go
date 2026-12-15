//go:build integration

package workflow

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	corehandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/core"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A signed webhook call runs the workflow as its owner and the ERP step in it
// creates a real record: the whole public path, end to end, against
// PostgreSQL. Public runs used to be pinned to a role that existed nowhere,
// so every ERP step in them was refused ("not allowed to create task").
func TestWebhookRunActsAsTheOwnerAndCreatesATask_Integration(t *testing.T) {
	const (
		tenantID  = "3fe04af4-c111-55e1-950d-90b8d9fd3534"
		companyID = "d555dc6c-1fc7-5e80-ac79-b12a803b12dd"
		ownerID   = "b8a0a4ec-25b9-5351-b0db-f01f3f8fd899" // test.companyadmin, a company_admin of Noor Shop
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	// The workspace and company the run belongs to: present on a
	// development-seeded database, created here on a migrated one.
	if _, err := db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`,
		tenantID, "Webhook Integration Tenant"); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, $3, 'EGP') ON CONFLICT (id) DO NOTHING`,
		companyID, tenantID, "Webhook Integration Company"); err != nil {
		t.Fatalf("insert company: %v", err)
	}

	// The authorization port of the process: the owner is a company
	// administrator who may create tasks; nobody else holds anything.
	// The tests after this one get back the port the package's TestMain set.
	before := authorizationPort()
	SetAuthorizationPort(policyAuthz{
		grants: map[string]bool{"company_admin:task:create": true, "company_admin:task:view": true},
		roles:  map[string]string{ownerID: "company_admin"},
	})
	t.Cleanup(func() { SetAuthorizationPort(before) })

	// The system module is not loaded in this test binary: declare its Task
	// entity the way its manifest does, so the ERP step can reach the table.
	if _, known := entityregistry.Get("Task"); !known {
		entityregistry.Register(entityregistry.EntityDefinition{Name: "Task", TableName: "tasks"})
		entitypolicy.Register("Task", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
		entitypolicy.RegisterEntitySupport("Task", entitypolicy.SupportImplemented)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	svc := NewService(ServiceDeps{
		Repo: NewRepository(db), CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo),
		TxMgr: testutil.NoOpTxManager{}, Outbox: testutil.BusOutbox{}, EventBus: events.NewBus(),
		Crypto: NewSecretCrypto([]byte("0123456789abcdef0123456789abcdef")),
	})
	t.Cleanup(func() { svc.Shutdown(context.Background()) })

	owner := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: ownerID, Role: "company_admin"})
	title := "Webhook task " + strconv.FormatInt(time.Now().UnixNano(), 36)
	enabled := true
	wf, err := svc.CreateWorkflow(owner, wftypes.CreateWorkflowRequest{
		Name: "Webhook → task (integration)", Trigger: wftypes.TriggerHTTPHook, Enabled: &enabled,
		Nodes: []wftypes.Node{
			{ID: "hook", Type: "http-webhook"},
			{ID: "task", Type: "erp-create-task", Inputs: []wftypes.Parameter{{Name: "title", Value: title}}},
		},
		Edges: []wftypes.Edge{{ID: "hook-task", Source: "hook", Target: "task"}},
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM tasks WHERE title = $1`, title)
		_, _ = db.Exec(context.Background(), `DELETE FROM workflow_executions WHERE workflow_id = $1`, wf.ID)
		_, _ = db.Exec(context.Background(), `DELETE FROM workflow_trigger_secrets WHERE name LIKE '%' || $1 || '%'`, wf.ID)
		_, _ = db.Exec(context.Background(), `DELETE FROM workflows WHERE id = $1`, wf.ID)
	})
	secret, err := svc.RotateWebhookSecret(owner, wf.ID)
	if err != nil {
		t.Fatalf("issue webhook secret: %v", err)
	}

	// The public route: tenant from the path, company from the workflow's row,
	// the caller's identity dropped. The handler verifies the HMAC itself.
	allow := func(*http.Request) error { return nil }
	allowCtx := func(context.Context) error { return nil }
	h := corehandlers.NewHTTP(corehandlers.HTTPDeps{
		Svc: &coreServiceBridge{svc: svc}, JWT: noJWT{}, VerifyTenant: verifyTenant, ScopeTriggerRequest: scopeTriggerRequest,
		RespondErr: respondAPIError, Guard: func(*http.Request, string) error { return nil }, AuthView: allow, AuthEdit: allow,
		DecodeJSON:         decodeJSON,
		CheckPluginEnabled: allowCtx, CheckViewByCtx: allowCtx, CheckEditByCtx: allowCtx,
		MapError: workflowrepo.MapRepoError, ErrNotFound: errNotFound,
	})
	router := chi.NewRouter()
	router.Post("/trigger/{tenantId}/workflows/{id}", h.TriggerHTTP)

	body := `{"order":"WEB-1001"}`
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + body))
	req := httptest.NewRequest(http.MethodPost, "/trigger/"+tenantID+"/workflows/"+wf.ID, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Webhook-Timestamp", ts)
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook status=%d body=%s", rec.Code, rec.Body.String())
	}
	// The reply is {executionId, status}, in the platform's {data} envelope.
	var reply struct {
		ExecutionID string `json:"executionId"`
		Data        struct {
			ExecutionID string `json:"executionId"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("reply %s: %v", rec.Body.String(), err)
	}
	executionID := reply.ExecutionID
	if executionID == "" {
		executionID = reply.Data.ExecutionID
	}
	if executionID == "" {
		t.Fatalf("reply names no run: %s", rec.Body.String())
	}

	run, err := svc.GetExecution(owner, executionID)
	if err != nil {
		t.Fatalf("read run %s: %v", executionID, err)
	}
	if run.Status != wftypes.StatusCompleted || run.Mode != wftypes.ExecutionModeWebhook || run.ActingAs != "owner:"+ownerID {
		t.Fatalf("run = status %q mode %q actingAs %q error %q (nodes %+v), want a completed webhook run acting as the owner",
			run.Status, run.Mode, run.ActingAs, run.Error, run.NodeExecutions)
	}
	var count int
	var taskTenant, taskCompany string
	if err := db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(MAX(tenant_id::text), ''), COALESCE(MAX(company_id), '') FROM tasks WHERE title = $1 AND deleted_at IS NULL`, title).
		Scan(&count, &taskTenant, &taskCompany); err != nil {
		t.Fatalf("count tasks: %v", err)
	}
	if count != 1 || taskTenant != tenantID || taskCompany != companyID {
		t.Fatalf("tasks titled %q = %d in tenant %q company %q, want exactly one in the workflow's company", title, count, taskTenant, taskCompany)
	}
}

// noJWT is the token validator of a router that serves only the public
// (unauthenticated) trigger route.
type noJWT struct{}

func (noJWT) ValidateToken(context.Context, string) (*authclaims.Claims, error) {
	return nil, http.ErrNoCookie
}
