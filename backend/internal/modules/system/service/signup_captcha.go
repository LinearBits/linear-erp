package service

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/captcha"
	"github.com/LinearBits/linear-erp/internal/platform/config"
)

// SignupCaptchaAction is the data-action the signup page's Turnstile widget sets.
const SignupCaptchaAction = "signup"

// signupCaptchaExpectations binds signup CAPTCHA tokens to the signup action
// and to the hosts the app is served from (the CORS allowlist and
// APP_BASE_URL), as login does. Local environments run Cloudflare's test keys,
// whose tokens carry neither, so nothing is checked there.
func signupCaptchaExpectations(cfg config.Config) captcha.Expectations {
	if cfg.AppEnv.IsLocal() {
		return captcha.Expectations{}
	}
	hosts := append([]string(nil), cfg.CORSOrigins...)
	if base := strings.TrimSpace(cfg.AppBaseURL); base != "" {
		hosts = append(hosts, base)
	}
	return captcha.Expectations{Action: SignupCaptchaAction, Hostnames: hosts}
}
