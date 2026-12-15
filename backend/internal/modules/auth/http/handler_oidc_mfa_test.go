package authhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type oidcMFASessions struct {
	nopSessions
	challenge, code string
}

func (s *oidcMFASessions) CompleteOIDCMFA(_ context.Context, challenge, code, _, _ string, _ authtypes.LoginOptions) (*authtypes.LoginResult, error) {
	s.challenge, s.code = challenge, code
	if code != "123456" {
		return nil, apperr.Validation("That code is not valid.")
	}
	return &authtypes.LoginResult{AccessToken: "access", User: &authtypes.User{ID: "u1", Email: "sso@example.com"}}, nil
}

func TestHandleOIDCMFA(t *testing.T) {
	cases := []struct {
		name, body string
		want       int
	}{
		{"finishes the sign-in", `{"mfa_challenge":"t1:tok","code":"123456"}`, http.StatusOK},
		{"accepts a recovery code shape", `{"mfa_challenge":"t1:tok","code":"abcde-fghjk"}`, http.StatusUnprocessableEntity},
		{"requires the challenge", `{"code":"123456"}`, http.StatusBadRequest},
		{"rejects a malformed code", `{"mfa_challenge":"t1:tok","code":"12"}`, http.StatusBadRequest},
		{"rejects unknown fields", `{"mfa_challenge":"t1:tok","code":"123456","user_id":"x"}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sessions := &oidcMFASessions{}
			h := NewAuthHandler(Deps{Sessions: sessions}, nil, nil)
			req := httptest.NewRequest(http.MethodPost, "/auth/oidc/mfa", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.HandleOIDCMFA(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
			if tc.want == http.StatusOK {
				var body struct {
					Data map[string]any `json:"data"`
				}
				_ = json.Unmarshal(rec.Body.Bytes(), &body)
				if body.Data["access_token"] != "access" || sessions.challenge != "t1:tok" {
					t.Fatalf("body = %v, challenge = %q", body, sessions.challenge)
				}
			}
		})
	}
}

func TestHandleOIDCMFAWithoutCompleter(t *testing.T) {
	h := NewAuthHandler(Deps{Sessions: nopSessions{}}, nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/auth/oidc/mfa", strings.NewReader(`{"mfa_challenge":"t1:tok","code":"123456"}`))
	rec := httptest.NewRecorder()
	h.HandleOIDCMFA(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d", rec.Code)
	}
}
