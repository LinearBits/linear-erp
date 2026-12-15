package core

import (
	"context"
	"net/http"
	"strings"
	"testing"

	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func TestHTTPDeps_Validate_RequiredFields(t *testing.T) {
	err := HTTPDeps{}.Validate()
	if err == nil || !strings.Contains(err.Error(), "Svc") {
		t.Fatalf("expected Svc error, got %v", err)
	}

	deps := HTTPDeps{
		CheckPluginEnabled: func(context.Context) error { return nil },
		Svc:                stubWorkflowCoreSvc{},
	}
	err = deps.Validate()
	if err == nil || !strings.Contains(err.Error(), "JWT") {
		t.Fatalf("expected JWT error, got %v", err)
	}
}

func TestHTTPDeps_Validate_MinimalDeps(t *testing.T) {
	deps := HTTPDeps{
		CheckPluginEnabled: func(context.Context) error { return nil },
		Svc:                stubWorkflowCoreSvc{},
		JWT:                stubJWTValidator{},
		VerifyTenant:       func(*http.Request) error { return nil },
		ScopeTriggerRequest: func(r *http.Request) (*http.Request, error) {
			return r, nil
		},
		RespondErr: platformhttp.RespondError,
		Guard: func(*http.Request, string) error {
			return nil
		},
		AuthView:   func(*http.Request) error { return nil },
		AuthEdit:   func(*http.Request) error { return nil },
		DecodeJSON: platformhttp.DecodeJSON,
	}
	if err := deps.Validate(); err == nil || !strings.Contains(err.Error(), "CheckViewByCtx") {
		t.Fatalf("expected the WebSocket permission checks to be required, got %v", err)
	}
	deps.CheckViewByCtx = func(context.Context) error { return nil }
	deps.CheckEditByCtx = func(context.Context) error { return nil }
	deps.MapError = func(err error) error { return err }
	if err := deps.Validate(); err != nil {
		t.Fatalf("expected valid minimal deps, got %v", err)
	}
}

type stubJWTValidator struct{}

func (stubJWTValidator) ValidateToken(context.Context, string) (*authclaims.Claims, error) {
	return &authclaims.Claims{}, nil
}
