package authhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type refreshFailureSessions struct {
	nopSessions
	err error
}

func (s refreshFailureSessions) RefreshWithToken(context.Context, string, string) (*authtypes.LoginResult, error) {
	return nil, s.err
}

func TestRefreshFailurePreservesRetryableCookiesAndClearsTerminalCookies(t *testing.T) {
	for _, surface := range []string{"tenant", "platform"} {
		for _, tc := range []struct {
			name   string
			err    error
			status int
			clear  bool
		}{
			{"rotation in progress", apperr.Conflict("refresh already in progress; retry"), http.StatusConflict, false},
			{"storage unavailable", apperr.Internal("read refresh token", errors.New("redis offline")), http.StatusInternalServerError, false},
			{"service unavailable", apperr.ServiceUnavailable("refresh storage unavailable"), http.StatusServiceUnavailable, false},
			{"request canceled", apperr.Internal("store refresh token", context.Canceled), 499, false},
			{"wrapped retry", apperr.Internal("refresh validation failed", apperr.Conflict("retry")), http.StatusInternalServerError, false},
			{"invalid", platformauth.ErrInvalidToken, http.StatusUnauthorized, true},
			{"expired", apperr.UnauthorizedWithCode(apperr.ErrCodeTokenExpired, "expired"), http.StatusUnauthorized, true},
			{"revoked reuse", authtypes.ErrRefreshReuse, http.StatusUnauthorized, true},
			{"suspended", authtypes.ErrUserSuspended, http.StatusForbidden, true},
			{"deactivated", authtypes.ErrUserDeactivated, http.StatusForbidden, true},
			{"bad credentials", apperr.BadRequest("refresh credential is malformed"), http.StatusBadRequest, true},
		} {
			t.Run(surface+"/"+tc.name, func(t *testing.T) {
				h := NewAuthHandler(Deps{Sessions: refreshFailureSessions{err: tc.err}}, nil, nil).WithAppInfo("test-app", "development")
				req := httptest.NewRequest(http.MethodPost, "/api/v1/public/auth/refresh", nil)
				req.Header.Set("X-Auth-Surface", surface)
				tokenName, presentName := refreshCookieNames(req)
				req.AddCookie(&http.Cookie{Name: tokenName, Value: "valid-refresh-credential"})
				response := httptest.NewRecorder()
				h.HandleRefreshToken(response, req)
				if response.Code != tc.status {
					t.Fatalf("status=%d want=%d", response.Code, tc.status)
				}
				cookies := response.Result().Cookies()
				if !tc.clear {
					if len(cookies) != 0 {
						t.Fatal("retryable refresh failure overwrote valid session cookies")
					}
					return
				}
				if len(cookies) != 2 {
					t.Fatalf("terminal failure must clear both surface cookies, got %d", len(cookies))
				}
				for _, cookie := range cookies {
					if (cookie.Name != tokenName && cookie.Name != presentName) || cookie.MaxAge >= 0 || cookie.Value != "" {
						t.Fatalf("terminal failure did not clear the correct cookie: %+v", cookie)
					}
				}
			})
		}
	}
}
