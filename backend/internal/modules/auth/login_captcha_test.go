package auth

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/config"
)

func TestLoginCaptchaExpectations(t *testing.T) {
	prod := loginCaptchaExpectations(config.Config{AppEnv: config.EnvProduction, CORSOrigins: []string{"https://*.example.com"}})
	if prod.Action != LoginCaptchaAction || len(prod.Hostnames) != 1 {
		t.Fatalf("production expectations = %+v", prod)
	}
	withBase := loginCaptchaExpectations(config.Config{AppEnv: config.EnvProduction, CORSOrigins: []string{"https://*.example.com"}, AppBaseURL: "https://app.example.org"})
	if len(withBase.Hostnames) != 2 || withBase.Hostnames[1] != "https://app.example.org" {
		t.Fatalf("APP_BASE_URL not allowed: %+v", withBase)
	}
	if local := loginCaptchaExpectations(config.Config{AppEnv: config.EnvDevelopment, CORSOrigins: []string{"http://localhost:5174"}}); local.Action != "" || len(local.Hostnames) != 0 {
		t.Fatalf("local expectations = %+v", local)
	}
}
