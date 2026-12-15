package db

import (
	"fmt"

	"github.com/LinearBits/linear-erp/internal/suites"
)

// DefaultStatementTimeoutMs is the fallback server-side statement_timeout used when
// DB_STATEMENT_TIMEOUT_MS is not set. 30 s is appropriate for OLTP workloads; long-running
// batch jobs or report queries should use a dedicated connection or set a per-query timeout
// via context.WithTimeout instead.
const DefaultStatementTimeoutMs = 30_000

// DefaultIdleInTransactionTimeoutMs ends a session that sits idle inside an
// open transaction for this long, releasing its locks.
const DefaultIdleInTransactionTimeoutMs = 300_000

// ApplyDefaultRuntimeParams sets safe Postgres session defaults when not already
// configured on the connection (statement timeout, transaction isolation, and
// a UTC session time zone: a calendar day sent as "2006-01-02" is stored as that
// day's UTC midnight whatever the database server's own zone is).
// statementTimeoutMs overrides the built-in default when > 0; pass 0 to use DefaultStatementTimeoutMs.
func ApplyDefaultRuntimeParams(params map[string]string, statementTimeoutMs int) {
	if params == nil {
		return
	}
	if params["statement_timeout"] == "" {
		ms := statementTimeoutMs
		if ms <= 0 {
			ms = DefaultStatementTimeoutMs
		}
		params["statement_timeout"] = fmt.Sprintf("%d", ms)
	}
	if params["idle_in_transaction_session_timeout"] == "" {
		// A transaction left open by a crashed handler or a leaked tx would
		// otherwise hold its row locks and its connection until the process
		// restarts. Five minutes outlives every request budget (120 s max).
		params["idle_in_transaction_session_timeout"] = fmt.Sprintf("%d", DefaultIdleInTransactionTimeoutMs)
	}
	if params["default_transaction_isolation"] == "" {
		params["default_transaction_isolation"] = "repeatable read"
	}
	if params["timezone"] == "" {
		params["timezone"] = "UTC"
	}
	if params["search_path"] == "" {
		// Unqualified table names resolve whether a suite's tables are still
		// in public or already in the suite's schema (internal/platform/suiteschema).
		params["search_path"] = suites.SearchPath()
	}
}
