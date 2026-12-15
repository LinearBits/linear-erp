package config

import (
	"errors"
	"fmt"
	"os"
)

// Env is the deployment environment named by APP_ENV. It has exactly four
// values and no aliases; [Load] refuses anything else, including an unset value.
type Env string

// The deployment environments.
const (
	EnvDevelopment Env = "development"
	EnvTest        Env = "test"
	EnvStaging     Env = "staging"
	EnvProduction  Env = "production"
)

// ParseEnv returns the environment named by s, which must be one of the four
// names exactly.
func ParseEnv(s string) (Env, error) {
	switch e := Env(s); e {
	case EnvDevelopment, EnvTest, EnvStaging, EnvProduction:
		return e, nil
	case "":
		return "", errors.New("APP_ENV is required: development, test, staging or production")
	default:
		return "", fmt.Errorf("APP_ENV must be development, test, staging or production; got %q", s)
	}
}

// ProcessEnv returns the environment of the running process for code that has
// no loaded [Config]. A missing or unknown APP_ENV counts as production, so a
// misconfigured process never gets the local relaxations.
func ProcessEnv() Env {
	e, err := ParseEnv(os.Getenv("APP_ENV"))
	if err != nil {
		return EnvProduction
	}
	return e
}

// IsDevelopment reports a developer's machine: the only environment with
// convenience defaults such as relaxed rate limits and insecure cookies.
func (e Env) IsDevelopment() bool { return e == EnvDevelopment }

// IsLocal reports development or test: the environments that may run without
// production secrets, TLS to the database, or MFA.
func (e Env) IsLocal() bool { return e == EnvDevelopment || e == EnvTest }

// IsProductionLike reports staging or production, which enforce every
// security and deployment check.
func (e Env) IsProductionLike() bool { return e == EnvStaging || e == EnvProduction }

// IsProduction reports the live environment, for live-only behaviour such as
// scheduled database backups.
func (e Env) IsProduction() bool { return e == EnvProduction }
