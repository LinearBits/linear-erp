package auth

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/captcha"
	"github.com/LinearBits/linear-erp/internal/platform/config"
)

// LoginCaptchaAction is the data-action the login page's Turnstile widget
// sets; public settings announce it as features.turnstile_action.
const LoginCaptchaAction = "login"

// loginCaptchaExpectations binds login CAPTCHA tokens to the login action and
// to the hosts the app is served from (the CORS allowlist, which includes the
// tenant wildcard, and APP_BASE_URL). Local environments run Cloudflare's test
// keys, whose tokens carry neither, so nothing is checked there.
func loginCaptchaExpectations(cfg config.Config) captcha.Expectations {
	if cfg.AppEnv.IsLocal() {
		return captcha.Expectations{}
	}
	hosts := append([]string(nil), cfg.CORSOrigins...)
	if base := strings.TrimSpace(cfg.AppBaseURL); base != "" {
		hosts = append(hosts, base)
	}
	return captcha.Expectations{Action: LoginCaptchaAction, Hostnames: hosts}
}
