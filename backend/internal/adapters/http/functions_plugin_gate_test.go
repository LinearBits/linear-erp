package http

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// A function of an app that is turned off answers plugin_not_enabled (1110)
// naming the app, as the route and entity gates do, whether the enablement is
// looked up or already known to the request. The app reads that code to show
// the app's off state; a bare 403 read as a permission denial.
func TestFunctionGating_DisabledAppAnswersPluginNotEnabled(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{{
		ID: "feature_plugin", Title: "Feature Plugin", Version: "1.0.0",
		Functions: []string{"gatedFunc"},
	}})
	if err != nil {
		t.Fatalf("new host: %v", err)
	}
	registry := functions.NewRegistry()
	registry.RegisterFunc("gatedFunc", func(context.Context, json.RawMessage) (any, error) {
		return map[string]any{"success": true}, nil
	}, functions.WithAllowAll())
	fh, err := NewFunctionHandlerWithDeps(FunctionHandlerDeps{
		Repo:       newMockRepo(),
		Registry:   registry,
		PluginHost: host,
		Authz:      testAuthz,
		Enabled: &mockEnablementReader{enabledPluginsFunc: func(context.Context, string) (map[string]bool, error) {
			return map[string]bool{"feature_plugin": false}, nil
		}},
	})
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}

	lookedUp := functionHandlerWithScope(fh.Routes(), "admin")
	knownOff := functionHandlerWithScope(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := platformhttp.WithPluginEnablementResult(r.Context(), "feature_plugin", false)
		fh.Routes().ServeHTTP(w, r.WithContext(ctx))
	}), "admin")

	for name, handler := range map[string]http.Handler{"looked up": lookedUp, "known to the request": knownOff} {
		resp := doPost(t, handler, "/gatedFunc", map[string]any{})
		if resp.Code != http.StatusForbidden {
			t.Fatalf("%s: status = %d, want 403: %s", name, resp.Code, resp.Body.String())
		}
		var body struct {
			Error struct {
				ErrorCode int            `json:"error_code"`
				Details   map[string]any `json:"details"`
			} `json:"error"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: decode %s: %v", name, resp.Body.String(), err)
		}
		if body.Error.ErrorCode != apperr.ErrCodePluginNotEnabled || body.Error.Details["plugin_id"] != "feature_plugin" {
			t.Fatalf("%s: error = %+v, want error_code %d naming feature_plugin", name, body.Error, apperr.ErrCodePluginNotEnabled)
		}
	}
}
