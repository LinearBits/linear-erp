package authhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/captcha"
)

type fakeCaptcha struct{ calls int }

func (*fakeCaptcha) Enabled() bool   { return true }
func (*fakeCaptcha) SiteKey() string { return "site" }
func (f *fakeCaptcha) Verify(_ context.Context, token, _ string) error {
	f.calls++
	if token != "good" {
		return captcha.ErrRequired()
	}
	return nil
}

type failingLoginsService struct {
	nopSessions
	failures int
}

func (s failingLoginsService) LoginFailureCount(context.Context, string) int { return s.failures }

func TestLoginCaptcha(t *testing.T) {
	cases := []struct {
		name      string
		failures  int
		token     string
		adminHost bool
		wantCheck bool
		wantBlock bool
	}{
		{name: "first attempts skip the check", failures: 2},
		{name: "repeated failures require a token", failures: 3, wantCheck: true, wantBlock: true},
		{name: "repeated failures with a good token pass", failures: 3, token: "good", wantCheck: true},
		{name: "platform-admin surface always checks", adminHost: true, wantCheck: true, wantBlock: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeCaptcha{}
			h := NewAuthHandler(Deps{Sessions: failingLoginsService{failures: tc.failures}}, nil, nil).WithCaptcha(fake)
			req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
			if tc.adminHost {
				req.Host = "admin.example.com"
			}
			err := h.verifyLoginCaptcha(req, &authtypes.LoginRequest{Email: "a@example.com", Password: "pw", TurnstileToken: tc.token})
			if (fake.calls > 0) != tc.wantCheck {
				t.Fatalf("captcha checked = %v, want %v", fake.calls > 0, tc.wantCheck)
			}
			if (err != nil) != tc.wantBlock {
				t.Fatalf("blocked = %v (%v), want %v", err != nil, err, tc.wantBlock)
			}
			if err != nil && !strings.Contains(err.Error(), "captcha") {
				t.Fatalf("the login page looks for \"captcha\" in the message: %v", err)
			}
		})
	}
}
