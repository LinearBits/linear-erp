package app

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/openapicontract"
)

// TestOpenAPIContractInProcess drives every documented OpenAPI operation
// (expanded across every entity/function) against a real, in-process router
// backed by a freshly migrated, dedicated throwaway Postgres database — never
// the shared dev database. It never runs against the dev database and is
// gated behind an explicit OPENAPI_CONTRACT_DATABASE_URL so it can never
// accidentally target a database the caller cares about.
//
// See backend/internal/adapters/http/openapi_contract_live_test.go for the
// live counterpart that drives the same engine over HTTP against a running
// server (local/dev).
func TestOpenAPIContractInProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping openapi contract test in short mode")
	}
	dbURL := strings.TrimSpace(os.Getenv("OPENAPI_CONTRACT_DATABASE_URL"))
	if dbURL == "" {
		t.Skip("set OPENAPI_CONTRACT_DATABASE_URL to a dedicated throwaway Postgres " +
			"database to run the openapi contract suite (see `make -C backend test-openapi-contract`); " +
			"this suite writes/deletes data across every module and must never point at a dev database")
	}
	if err := testutil.ValidateIntegrationDatabaseDSN(dbURL); err != nil {
		t.Fatalf("unsafe OPENAPI_CONTRACT_DATABASE_URL: %v", err)
	}
	const isolatedProcess = "ERP_OPENAPI_CONTRACT_ISOLATED_PROCESS"
	if os.Getenv(isolatedProcess) != "1" {
		// The router binds process-wide authorization and reference lookups to its pool.
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestOpenAPIContractInProcess$")
		cmd.Env = append(os.Environ(), isolatedProcess+"=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("isolated OpenAPI contract run: %v\n%s", err, output[max(0, len(output)-96_000):])
		}
		return
	}

	// Pin sweep-friendly env before config.Load inside newHTTPHandlerForTest.
	openapicontract.ConfigureInProcessSweepEnv(t)
	t.Setenv("DATABASE_URL", dbURL)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	poolCfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("parse openapi contract db config: %v", err)
	}
	db.ApplyDefaultRuntimeParams(poolCfg.ConnConfig.RuntimeParams, 0)
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatalf("connect openapi contract db: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping openapi contract db: %v", err)
	}

	if err := testutil.MigrateDatabase(t, ctx, pool); err != nil {
		t.Fatalf("migrate openapi contract db: %v", err)
	}
	repoRoot := backendRepoRoot(t)

	rdb := openContractRedisClient(t)
	if rdb != nil {
		defer rdb.Close()
	}

	handler, cleanup, jwtMgr, err := newHTTPHandlerForTest(pool, rdb)
	if err != nil {
		t.Fatalf("build test handler: %v", err)
	}
	defer cleanup(ctx)

	tenantID, companyID, userID, userEmail, accessToken := seedOpenAPIContractIdentity(t, ctx, pool, jwtMgr)
	refIDs := seedOpenAPIContractReferences(t, ctx, pool, tenantID, companyID)

	host, _, err := BootstrapPluginHostForTest(pool)
	if err != nil {
		t.Fatalf("bootstrap plugin host: %v", err)
	}

	spec, err := openapicontract.LoadSpec(filepath.Join(repoRoot, "docs", "swagger", "swagger.json"))
	if err != nil {
		t.Fatalf("load openapi spec: %v", err)
	}
	meta, err := openapicontract.LoadMetadata(filepath.Join(repoRoot, "docs", "openapi-metadata.json"))
	if err != nil {
		t.Fatalf("load openapi metadata: %v", err)
	}
	ops := openapicontract.Expand(spec, meta)
	if len(ops) == 0 {
		t.Fatal("openapi contract engine expanded zero operations; check spec/metadata paths")
	}

	registry := openapicontract.NewRegistry(map[string]string{
		"tenantID":   tenantID,
		"tenantId":   tenantID,
		"tenant":     tenantID,
		"companyID":  companyID,
		"companyId":  companyID,
		"company":    companyID,
		"customerID": refIDs["customer"],
		"customerId": refIDs["customer"],
		"customer":   refIDs["customer"],
		"vendorID":   refIDs["vendor"],
		"vendorId":   refIDs["vendor"],
		"vendor":     refIDs["vendor"],
		"supplierID": refIDs["vendor"],
		"supplierId": refIDs["vendor"],
		"supplier":   refIDs["vendor"],
		"productID":  refIDs["product"],
		"productId":  refIDs["product"],
		"product":    refIDs["product"],
		"registerID": refIDs["register"],
		"registerId": refIDs["register"],
		"register":   refIDs["register"],
		"employeeID": refIDs["employee"],
		"employeeId": refIDs["employee"],
		"employee":   refIDs["employee"],
	})
	for entity, id := range refIDs {
		registry.RecordReferenceID(entity, id)
	}
	createFixtures := openAPIWorkspaceCreateFixtures(t, ctx, pool, tenantID, companyID, userID)
	maps.Copy(createFixtures, openAPICommerceCreateFixtures(t, ctx, pool, tenantID, companyID, userID, refIDs))
	maps.Copy(createFixtures, openAPIOperationsCreateFixtures(t, ctx, pool, tenantID, companyID, userID, refIDs))
	maps.Copy(createFixtures, openAPIPeopleCreateFixtures(t, ctx, pool, tenantID, companyID, userID, refIDs))

	transport := &openapicontract.HandlerTransport{
		Handler:    handler,
		RemoteAddr: "127.0.0.1:49152",
		Headers: map[string]string{
			"Authorization": "Bearer " + accessToken,
			"X-Company-ID":  companyID,
		},
	}
	runner := &openapicontract.Runner{
		Transport: transport,
		Modules:   openapicontract.NewModuleMap(host),
		Spec:      spec,
		Registry:  registry,
		Skip:      openapicontract.SharedSkip(),
		PrepareEntityCreate: func(op openapicontract.Operation, body map[string]any) error {
			if fixture, ok := createFixtures[op.EntityName]; ok {
				id, hadID := body["id"]
				clear(body)
				if hadID {
					body["id"] = id
				}
				maps.Copy(body, fixture)
			}
			return nil
		},
		RefreshAuth: func() string {
			token, err := jwtMgr.GenerateTokenFromClaims(
				platformauth.AccessClaims(userID, tenantID, userEmail, "tenant_admin"),
			)
			if err != nil {
				return accessToken
			}
			return token
		},
	}

	report := runner.Run(ops)
	t.Log("\n" + report.Summary())

	if reportPath := strings.TrimSpace(os.Getenv("OPENAPI_CONTRACT_REPORT_PATH")); reportPath != "" {
		if err := report.WriteJSON(reportPath); err != nil {
			t.Errorf("write openapi contract report: %v", err)
		}
	} else if err := report.WriteJSON(filepath.Join(repoRoot, "openapi-contract-report.json")); err != nil {
		t.Errorf("write openapi contract report: %v", err)
	}

	requiredModules := openapicontract.RequiredModuleIDs(manifestInfosForContractTest(host.Manifests()))
	if err := report.GateAuthenticatedEntityAccess(); err != nil {
		t.Fatal(err)
	}
	if err := report.GateTenantEntityCreateCoverage(); err != nil {
		t.Fatal(err)
	}
	if err := report.GateEntityPersistenceRoundTrip(); err != nil {
		t.Fatal(err)
	}
	if err := report.GateContract(requiredModules, openAPIContractMaxSoftPct(t), openAPIContractSoftModules(t)); err != nil {
		t.Fatal(err)
	}
}

// openAPIContractCoreSoftModules is the default soft-ceiling scope — measured
// soft rates (2026-07 report) sit under 15% for each of these.
var openAPIContractCoreSoftModules = []string{"auth", "finance", "inventory", "sales", "pos"}

func openAPIContractMaxSoftPct(t *testing.T) float64 {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv("OPENAPI_CONTRACT_MAX_SOFT_PCT"))
	if raw == "" {
		return 15
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		t.Fatalf("parse OPENAPI_CONTRACT_MAX_SOFT_PCT %q: %v", raw, err)
	}
	return v
}

func openAPIContractSoftModules(t *testing.T) []string {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv("OPENAPI_CONTRACT_SOFT_MODULES"))
	if raw == "" {
		return append([]string(nil), openAPIContractCoreSoftModules...)
	}
	if raw == "*" || strings.EqualFold(raw, "all") {
		return nil // nil = all modules
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// manifestInfosForContractTest converts pluginkit manifests into the narrow
// shape openapicontract.RequiredModuleIDs needs via ManifestInfosFrom.
func manifestInfosForContractTest(manifests []pluginkit.Manifest) []openapicontract.ManifestInfo {
	surfaces := make([]openapicontract.ManifestSurface, 0, len(manifests))
	for _, m := range manifests {
		surfaces = append(surfaces, openapicontract.ManifestSurface{
			ID:           m.ID,
			Core:         m.Core,
			Routes:       len(m.Routes),
			PublicRoutes: len(m.PublicRoutes),
			Functions:    len(m.Functions),
			Commands:     len(m.Commands),
			Entities:     len(m.Entities),
			Publishes:    len(m.Events.Publishes),
			Subscribes:   len(m.Events.Subscribes),
			Provides:     len(m.Provides),
		})
	}
	return openapicontract.ManifestInfosFrom(surfaces)
}

// seedOpenAPIContractIdentity creates a minimal tenant/company/employee/user
// with a tenant_admin role directly in the throwaway database and mints a
// real access token for it, so every routed operation is exercised under
// real authn/authz (RBAC, tenant/company scoping) rather than a bypass. The
// login endpoint itself is still exercised like any other operation by the
// expanded operation set — this only avoids re-deriving a token per test
// case via the network-shaped login flow.
func seedOpenAPIContractIdentity(
	t *testing.T, ctx context.Context, pool *pgxpool.Pool, jwtMgr *platformauth.JWTManager,
) (tenantID, companyID, userID, userEmail, accessToken string) {
	t.Helper()

	tenantID = uuid.New().String()
	companyID = uuid.New().String()
	employeeID := uuid.New().String()
	userID = uuid.New().String()
	email := fmt.Sprintf("openapi-contract-%s@test.local", uuid.New().String()[:8])
	userEmail = email

	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`,
		tenantID, "OpenAPI Contract Tenant"); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, $3, 'USD')`,
		companyID, tenantID, "OpenAPI Contract Company"); err != nil {
		t.Fatalf("seed company: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, email, employment_status)
		VALUES ($1, $2, $3, $4, $5, $6, 'active')`,
		employeeID, tenantID, companyID, "OpenAPI", "Contract", email); err != nil {
		t.Fatalf("seed employee: %v", err)
	}

	userRepo := authrepo.NewUserRepository(pool)
	user := &types.User{
		ID:         userID,
		TenantID:   tenantID,
		EmployeeID: employeeID,
		Email:      email,
		FullName:   "OpenAPI Contract",
		Status:     "active",
	}
	writeCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	if err := userRepo.Create(writeCtx, user); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, NULL, 'tenant_admin', true, NOW(), NOW())`,
		uuid.New().String(), userID, tenantID); err != nil {
		t.Fatalf("seed user role: %v", err)
	}

	// Enable every catalogue module for this tenant via tenant_modules so
	// plugin-gated routes are exercised rather than returning 403. newHTTPHandlerForTest
	// already synced plugin manifests into modules; we INSERT enabled rows for
	// all non-empty codes (same table the pluginkit EnablementReader reads).
	if _, err := pool.Exec(ctx, `
		INSERT INTO tenant_modules (
			id, tenant_id, company_id, module_id, module_code,
			enabled, status, subscription_type, raw_payload
		)
		SELECT gen_random_uuid()::text, $1::uuid, NULL, m.id, m.code,
			true, 'active', 'included', '{}'::jsonb
		FROM modules m
		WHERE m.deleted_at IS NULL AND COALESCE(m.code, '') <> ''
		ON CONFLICT (tenant_id, module_id) WHERE deleted_at IS NULL AND company_id IS NULL
		DO UPDATE SET
			enabled = true,
			module_code = COALESCE(NULLIF(tenant_modules.module_code, ''), EXCLUDED.module_code),
			status = 'active',
			updated_at = NOW()`,
		tenantID); err != nil {
		t.Fatalf("seed tenant_modules enablement: %v", err)
	}

	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(userID, tenantID, email, "tenant_admin"))
	if err != nil {
		t.Fatalf("mint access token: %v", err)
	}
	return tenantID, companyID, userID, userEmail, token
}

// seedOpenAPIContractReferences inserts minimal FK targets for synthesized entity
// creates (customer, vendor, product, register) and returns their IDs keyed by
// normalized entity name for the contract registry.
func seedOpenAPIContractReferences(
	t *testing.T, ctx context.Context, pool *pgxpool.Pool, tenantID, companyID string,
) map[string]string {
	t.Helper()

	customerID := uuid.New().String()
	vendorID := uuid.New().String()
	productID := uuid.New().String()
	registerID := uuid.New().String()
	employeeID := uuid.New().String()

	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name, email, status)
		VALUES ($1, $2, $3, 'OpenAPI Contract Customer', 'openapi-customer@test.local', 'active')`,
		customerID, tenantID, companyID); err != nil {
		t.Fatalf("seed customer: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO vendors (id, tenant_id, company_id, name, status)
		VALUES ($1, $2, $3, 'OpenAPI Contract Vendor', 'active')`,
		vendorID, tenantID, companyID); err != nil {
		t.Fatalf("seed vendor: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, sku)
		VALUES ($1, $2, $3, 'OpenAPI Contract Product', 'OAPI-PROD-1')`,
		productID, tenantID, companyID); err != nil {
		t.Fatalf("seed product: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO registers (id, tenant_id, company_id, name, status)
		VALUES ($1, $2, $3, 'OpenAPI Contract Register', 'active')`,
		registerID, tenantID, companyID); err != nil {
		t.Fatalf("seed register: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, full_name, email, employment_status)
		VALUES ($1, $2, $3, 'Contract', 'Reference', 'Contract Reference', 'openapi-employee-ref@test.local', 'active')`,
		employeeID, tenantID, companyID); err != nil {
		t.Fatalf("seed reference employee: %v", err)
	}

	return map[string]string{
		"customer": customerID,
		"vendor":   vendorID,
		"supplier": vendorID,
		"product":  productID,
		"register": registerID,
		"employee": employeeID,
	}
}

// openContractRedisClient optionally connects to Redis for a more
// production-like run (JWT revocation, caches) when OPENAPI_CONTRACT_REDIS_URL
// is set (e.g. the CI job's Redis service). Redis is not required: the
// handler degrades gracefully to in-memory revocation when rdb is nil, same
// as production without Redis configured.
func openContractRedisClient(t *testing.T) *redis.Client {
	t.Helper()
	url := strings.TrimSpace(os.Getenv("OPENAPI_CONTRACT_REDIS_URL"))
	if url == "" {
		return nil
	}
	opts, err := redis.ParseURL(url)
	if err != nil {
		t.Fatalf("parse OPENAPI_CONTRACT_REDIS_URL: %v", err)
	}
	rdb := redis.NewClient(opts)
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("ping OPENAPI_CONTRACT_REDIS_URL: %v", err)
	}
	return rdb
}

// backendRepoRoot walks up from this source file's directory to the ERP tree
// root (identified by sqlc.yaml), so path lookups don't depend on the
// test binary's working directory.
func backendRepoRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve caller for backend repo root")
	}
	dir := filepath.Dir(thisFile)
	for {
		if _, err := os.Stat(filepath.Join(dir, "sqlc.yaml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate ERP sqlc.yaml above " + thisFile)
		}
		dir = parent
	}
}
