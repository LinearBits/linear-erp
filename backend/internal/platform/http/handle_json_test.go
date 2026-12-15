package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestHandleJSON_success(t *testing.T) {
	type reqBody struct {
		Name string `json:"name"`
	}
	h := HandleJSON(HandleJSONOptions{
		Resource: "demo",
		Action:   plugincaps.ActionCreate,
		Auth:     allowAuth{},
	}, func(_ context.Context, req reqBody) (map[string]any, error) {
		return map[string]any{"echo": req.Name}, nil
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestHandleJSON_nilAuth(t *testing.T) {
	h := HandleJSON(HandleJSONOptions{
		Resource: "demo",
		Action:   plugincaps.ActionView,
	}, func(context.Context, map[string]any) (any, error) { return nil, nil })
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rr, req)
	if rr.Code < 500 {
		t.Fatalf("expected 5xx for nil auth, got %d body=%s", rr.Code, rr.Body.String())
	}
}

func TestHandleJSON_rbacDenied(t *testing.T) {
	deny := denyAuth{}
	h := HandleJSON(HandleJSONOptions{
		Resource: "demo",
		Action:   plugincaps.ActionView,
		Auth:     deny,
	}, func(context.Context, map[string]any) (any, error) { return nil, nil })
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestHandleJSONNoBody(t *testing.T) {
	h := HandleJSONNoBody(HandleJSONOptions{
		Resource: "demo",
		Action:   plugincaps.ActionView,
		Auth:     allowAuth{},
	}, func(context.Context, *http.Request) (any, error) {
		return map[string]string{"status": "ok"}, nil
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
}

// allowAuth allows all CheckPermission calls; other methods are not used.
type allowAuth struct {
	plugincaps.AuthorizationPort
}

func (allowAuth) CheckPermission(context.Context, string, string) error { return nil }

// denyAuth refuses every CheckPermission call; other methods are not used.
type denyAuth struct {
	plugincaps.AuthorizationPort
}

func (denyAuth) CheckPermission(context.Context, string, string) error {
	return apperr.Forbidden("no")
}

// A capability whose provider is not available to the tenant answers 403.
func TestHandleJSON_unavailableCapabilityIsForbidden(t *testing.T) {
	h := HandleJSON(HandleJSONOptions{
		Resource: "giftcard",
		Action:   plugincaps.ActionCreate,
		Auth:     allowAuth{},
	}, func(ctx context.Context, _ map[string]any) (any, error) {
		_, err := pluginkit.ResolveCapability(ctx, pluginkit.NewServiceRegistry(), pluginkit.GiftCardCapability)
		return nil, err
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}
