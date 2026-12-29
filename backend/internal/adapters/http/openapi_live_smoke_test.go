package http_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	customertypes "github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/seed"
)

const liveSmokeTimeout = 30 * time.Second

func TestOpenAPILiveSmoke(t *testing.T) {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("OPENAPI_LIVE_BASE_URL")), "/")
	if baseURL == "" {
		t.Skip("OPENAPI_LIVE_BASE_URL not set; start backend with seeded DB and re-run make test-openapi-live")
	}

	client := &http.Client{Timeout: liveSmokeTimeout}

	login := liveLogin(t, client, baseURL)
	authHeaders := map[string]string{
		"Authorization": "Bearer " + login.AccessToken,
		"Content-Type":  "application/json",
		"X-Company-ID":  login.User.DefaultCompanyID,
	}

	liveGET(t, client, baseURL+"/api/v1/bootstrap/context", authHeaders, http.StatusOK)

	livePOST(t, client, baseURL+"/api/v1/entities/Product/list", authHeaders, map[string]any{
		"page": 1,
		"size": 1,
	}, http.StatusOK)

	liveGET(t, client, fmt.Sprintf("%s/api/v1/entities/Customer/%s", baseURL, seed.DevSampleCustomerID), authHeaders, http.StatusOK)

	interactionID := liveCreateCustomerInteraction(t, client, baseURL, authHeaders, seed.DevSampleCustomerID)
	liveDELETE(
		t,
		client,
		fmt.Sprintf("%s/api/v1/entities/CustomerInteraction/%s", baseURL, interactionID),
		authHeaders,
		http.StatusForbidden,
	)
	interactionsJSON := livePOST(t, client, baseURL+"/api/v1/functions/listInteractions", authHeaders,
		customertypes.ListInteractionsRequest{EntityType: "customer", EntityID: seed.DevSampleCustomerID, Page: 1, Size: 20},
		http.StatusOK)
	var interactionList struct {
		Data customertypes.ListInteractionsResponse `json:"data"`
	}
	if err := json.Unmarshal(interactionsJSON, &interactionList); err != nil {
		t.Fatalf("decode interaction list: %v", err)
	}
	if !slices.ContainsFunc(interactionList.Data.Interactions, func(interaction customertypes.CustomerInteraction) bool {
		return interaction.ID == interactionID
	}) {
		t.Fatalf("interaction %s is missing from the customer activity log", interactionID)
	}

	liveGET(
		t,
		client,
		fmt.Sprintf("%s/api/v1/workflow/tenants/%s/workflows", baseURL, login.User.TenantID),
		authHeaders,
		http.StatusOK,
	)
	liveGET(
		t,
		client,
		fmt.Sprintf("%s/api/v1/workflow/tenants/%s/canvas/templates", baseURL, login.User.TenantID),
		authHeaders,
		http.StatusOK,
	)

	livePOST(t, client, baseURL+"/api/v1/entities/Customer/list", authHeaders, map[string]any{
		"page": 1,
		"size": 1,
	}, http.StatusOK)
}

type liveSession struct {
	AccessToken string `json:"access_token"`
	User        struct {
		TenantID         string `json:"tenant_id"`
		DefaultCompanyID string `json:"default_company_id"`
	} `json:"user"`
}

func liveLogin(t *testing.T, client *http.Client, baseURL string) liveSession {
	t.Helper()
	password := strings.TrimSpace(os.Getenv("SEED_DEV_USER_PASSWORD"))
	if password == "" {
		t.Fatal("SEED_DEV_USER_PASSWORD is required for live OpenAPI smoke login")
	}
	body, err := json.Marshal(map[string]string{
		"email":            seed.DevCompanyAdminEmail,
		"password":         password,
		"tenant_workspace": seed.DevNoorWorkspace,
	})
	if err != nil {
		t.Fatalf("marshal login body: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/public/auth/login", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("login request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", strings.TrimRight(strings.TrimSpace(os.Getenv("OPENAPI_LIVE_ORIGIN")), "/"))
	if req.Header.Get("Origin") == "" {
		req.Header.Set("Origin", "http://localhost:5173")
	}

	resp, err := client.Do(req)
	if err != nil {
		if liveBackendUnreachable(err) {
			t.Skipf("backend not reachable at %s: %v", baseURL, err)
		}
		t.Fatalf("login request failed: %v", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status=%d", resp.StatusCode)
	}

	var envelope struct {
		Data liveSession `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if envelope.Data.AccessToken == "" || envelope.Data.User.TenantID == "" || envelope.Data.User.DefaultCompanyID == "" {
		t.Fatal("login response missing access token, tenant or default company")
	}
	return envelope.Data
}

func liveGET(t *testing.T, client *http.Client, url string, headers map[string]string, wantStatus int) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	for k, v := range headers {
		if k != "Content-Type" {
			req.Header.Set(k, v)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET %s status=%d want=%d body=%s", url, resp.StatusCode, wantStatus, string(raw))
	}
}

func livePOST(t *testing.T, client *http.Client, url string, headers map[string]string, payload any, wantStatus int) []byte {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal POST %s: %v", url, err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST %s status=%d want=%d body=%s", url, resp.StatusCode, wantStatus, string(raw))
	}
	return raw
}

func liveDELETE(t *testing.T, client *http.Client, url string, headers map[string]string, wantStatus int) {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, url, nil)
	if err != nil {
		t.Fatalf("DELETE %s: %v", url, err)
	}
	for k, v := range headers {
		if k != "Content-Type" {
			req.Header.Set(k, v)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("DELETE %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		t.Fatalf("DELETE %s status=%d want=%d body=%s", url, resp.StatusCode, wantStatus, string(raw))
	}
}

func liveCreateCustomerInteraction(t *testing.T, client *http.Client, baseURL string, headers map[string]string, customerID string) string {
	t.Helper()
	raw := livePOST(t, client, baseURL+"/api/v1/functions/logInteraction", headers,
		customertypes.LogInteractionRequest{
			EntityType: "customer",
			EntityID:   customerID,
			Channel:    "note",
			Direction:  "internal",
			Body:       "openapi live smoke interaction",
		}, http.StatusOK)

	var envelope struct {
		Data customertypes.InteractionResponse `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decode interaction response: %v body=%s", err, string(raw))
	}
	if envelope.Data.Interaction == nil || envelope.Data.Interaction.ID == "" {
		t.Fatalf("interaction response missing id body=%s", string(raw))
	}
	return envelope.Data.Interaction.ID
}

func liveBackendUnreachable(err error) bool {
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		var sysErr syscall.Errno
		if errors.As(opErr.Err, &sysErr) && sysErr == syscall.ECONNREFUSED {
			return true
		}
	}
	return strings.Contains(err.Error(), "connection refused")
}
