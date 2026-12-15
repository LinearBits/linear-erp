package db

import "testing"

func TestApplyDefaultRuntimeParams(t *testing.T) {
	t.Parallel()
	t.Run("fills defaults", func(t *testing.T) {
		params := map[string]string{}
		ApplyDefaultRuntimeParams(params, 0) // 0 → built-in default (30000 ms)
		if params["statement_timeout"] != "30000" {
			t.Fatalf("statement_timeout=%q", params["statement_timeout"])
		}
		if params["default_transaction_isolation"] != "repeatable read" {
			t.Fatalf("default_transaction_isolation=%q", params["default_transaction_isolation"])
		}
		if params["timezone"] != "UTC" {
			t.Fatalf("timezone=%q", params["timezone"])
		}
		if params["idle_in_transaction_session_timeout"] != "300000" {
			t.Fatalf("a leaked transaction must not hold its locks forever: idle_in_transaction_session_timeout=%q", params["idle_in_transaction_session_timeout"])
		}
	})
	t.Run("configurable timeout", func(t *testing.T) {
		params := map[string]string{}
		ApplyDefaultRuntimeParams(params, 60000) // explicit 60 s
		if params["statement_timeout"] != "60000" {
			t.Fatalf("statement_timeout=%q", params["statement_timeout"])
		}
	})
	t.Run("preserves overrides", func(t *testing.T) {
		params := map[string]string{
			"statement_timeout":             "5000",
			"default_transaction_isolation": "serializable",
		}
		ApplyDefaultRuntimeParams(params, 0)
		if params["statement_timeout"] != "5000" {
			t.Fatalf("statement_timeout=%q", params["statement_timeout"])
		}
		if params["default_transaction_isolation"] != "serializable" {
			t.Fatalf("default_transaction_isolation=%q", params["default_transaction_isolation"])
		}
	})
}
