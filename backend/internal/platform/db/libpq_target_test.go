package db

import (
	"strings"
	"testing"
)

func TestLibpqTargetKeepsThePasswordOffTheCommandLine(t *testing.T) {
	for _, raw := range []string{
		"postgres://owner:s3cr3t%21pw@db.internal:5432/railway?sslmode=require",
		"postgresql://owner:s3cr3t%21pw@db.internal/railway",
		"postgres://owner@db.internal:5432/railway?sslmode=require&password=s3cr3t%21pw",
		"host=db.internal port=5432 user=owner password=s3cr3t!pw dbname=railway sslmode=disable",
	} {
		arg, env, err := LibpqTarget(raw)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if strings.Contains(arg, "s3cr3t") {
			t.Errorf("the password is still on the command line: %q", arg)
		}
		found := false
		for _, kv := range env {
			if kv == "PGPASSWORD=s3cr3t!pw" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: PGPASSWORD missing from env %v", raw, env)
		}
		if arg != "" && (!strings.Contains(arg, "owner@db.internal") || !strings.Contains(arg, "/railway")) {
			t.Errorf("the rest of the URL must stay: %q", arg)
		}
	}
	arg, _, _ := LibpqTarget("postgres://owner:pw@db.internal:5432/railway?sslmode=require")
	if !strings.Contains(arg, "sslmode=require") {
		t.Errorf("sslmode was dropped: %q", arg)
	}
	arg, env, err := LibpqTarget("postgres://postgres@127.0.0.1:55433/a1?sslmode=disable")
	if err != nil || len(env) != 0 || arg != "postgres://postgres@127.0.0.1:55433/a1?sslmode=disable" {
		t.Errorf("a URL without a password passes unchanged: %q %v %v", arg, env, err)
	}
	if _, _, err := LibpqTarget("postgres://owner:pw@[bad"); err == nil || strings.Contains(err.Error(), "pw") {
		t.Errorf("an unparsable URL must fail without quoting itself: %v", err)
	}
	if _, _, err := LibpqTarget(""); err == nil {
		t.Error("an empty URL must fail")
	}
}
