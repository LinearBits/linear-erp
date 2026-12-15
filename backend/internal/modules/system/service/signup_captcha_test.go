package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/config"
)

func TestSignupCaptchaExpectations(t *testing.T) {
	prod := signupCaptchaExpectations(config.Config{
		AppEnv:      config.EnvProduction,
		CORSOrigins: []string{"https://*.example.com"},
		AppBaseURL:  "https://app.example.org",
	})
	if prod.Action != SignupCaptchaAction || len(prod.Hostnames) != 2 || prod.Hostnames[1] != "https://app.example.org" {
		t.Fatalf("production expectations = %+v", prod)
	}
	local := signupCaptchaExpectations(config.Config{AppEnv: config.EnvDevelopment, CORSOrigins: []string{"http://localhost:5174"}})
	if local.Action != "" || len(local.Hostnames) != 0 {
		t.Fatalf("local expectations = %+v", local)
	}
}
