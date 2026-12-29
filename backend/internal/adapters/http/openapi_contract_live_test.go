package http_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/seed"
	"github.com/LinearBits/linear-erp/internal/testutil/openapicontract"
)

// TestOpenAPIContractLive drives every documented OpenAPI operation (expanded
// across every entity/function) over real HTTP against a running server —
// local or development, via OPENAPI_LIVE_BASE_URL — reusing the same engine
// as the in-process suite (backend/internal/platform/app/openapi_contract_test.go).
//
// It is read-safe by default: only GET requests and the POST-shaped reads
// (.../list, .../schema) run. Set LIVE_WRITE=1 to also exercise
// create/update/delete operations (still against whatever tenant/company the
// dev admin account is scoped to — use a disposable dev tenant, never a
// production-adjacent one). Platform superuser mutations under /api/platform
// are always skipped; high-blast-radius functions are probed with an empty
// JSON body via SharedSkip/Runner rather than skipped outright.
func TestOpenAPIContractLive(t *testing.T) {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("OPENAPI_LIVE_BASE_URL")), "/")
	if baseURL == "" {
		t.Skip("OPENAPI_LIVE_BASE_URL not set; start backend with a seeded DB and re-run make test-openapi-contract-live")
	}

	// The contract describes the first response, including the unsubscribe
	// redirect. Following it would test a different site and forward the token.
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	login := liveLogin(t, client, baseURL)

	host, _, err := app.BootstrapPluginHostForTest(nil)
	if err != nil {
		t.Fatalf("bootstrap plugin host: %v", err)
	}

	repoRoot := backendRepoRootForLiveContract(t)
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

	tenantID := login.User.TenantID
	companyID := login.User.DefaultCompanyID
	registry := openapicontract.NewRegistry(map[string]string{
		"tenantID":   tenantID,
		"tenantId":   tenantID,
		"tenant":     tenantID,
		"companyID":  companyID,
		"companyId":  companyID,
		"company":    companyID,
		"customerId": seed.DevSampleCustomerID,
		"customerID": seed.DevSampleCustomerID,
	})

	writeEnabled := strings.TrimSpace(os.Getenv("LIVE_WRITE")) == "1"
	runner := &openapicontract.Runner{
		Transport: &openapicontract.HTTPTransport{
			Client:  client,
			BaseURL: baseURL,
			Headers: map[string]string{
				"Authorization": "Bearer " + login.AccessToken,
				"X-Company-ID":  companyID,
			},
		},
		Modules:  openapicontract.NewModuleMap(host),
		Spec:     spec,
		Registry: registry,
		Skip:     openapicontract.ComposeSkip(openapicontract.SharedSkip(), liveReadSafeSkip(writeEnabled)),
	}

	report := runner.Run(ops)
	t.Log("\n" + report.Summary())

	if reportPath := strings.TrimSpace(os.Getenv("OPENAPI_CONTRACT_REPORT_PATH")); reportPath != "" {
		if err := report.WriteJSON(reportPath); err != nil {
			t.Errorf("write openapi contract report: %v", err)
		}
	} else if err := report.WriteJSON(filepath.Join(repoRoot, "openapi-contract-live-report.json")); err != nil {
		t.Errorf("write openapi contract report: %v", err)
	}

	requiredModules := openapicontract.RequiredModuleIDs(manifestInfosForLiveContract(host.Manifests()))
	if err := report.GateWithRequiredModules(requiredModules); err != nil {
		t.Fatal(err)
	}
}

// liveReadSafeSkip implements the live-only read-safe default + LIVE_WRITE
// gate: GET and the POST-shaped reads (.../list, .../schema) always run;
// every other write runs only when writeEnabled. Platform superuser mutations
// under /api/platform are skipped via openapicontract.SharedSkip and composed
// with this at the call site so they also apply to the in-process suite.
func liveReadSafeSkip(writeEnabled bool) openapicontract.SkipFunc {
	return func(op openapicontract.Operation, module string) (bool, string) {
		if op.Method == http.MethodGet {
			return false, ""
		}
		if op.Method == http.MethodPost &&
			(strings.HasSuffix(op.PathTemplate, "/list") || strings.HasSuffix(op.PathTemplate, "/schema")) {
			return false, ""
		}
		if writeEnabled {
			return false, ""
		}
		return true, fmt.Sprintf("read-safe mode: set LIVE_WRITE=1 to exercise write operations (module=%s)", module)
	}
}

// manifestInfosForLiveContract maps pluginkit manifests through the shared
// openapicontract.ManifestInfosFrom helper (same logic as the in-process suite).
func manifestInfosForLiveContract(manifests []pluginkit.Manifest) []openapicontract.ManifestInfo {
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

// backendRepoRootForLiveContract walks up from this source file's directory
// to the ERP tree root (identified by sqlc.yaml).
func backendRepoRootForLiveContract(t *testing.T) string {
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
