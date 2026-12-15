// Package orchestration owns run-lifecycle helpers for the workflow module.
//
// Contents:
//   - polling/ — exponential backoff poller used by long-running nodes (e.g. Airflow)
//   - ProcessRunWorker — bounded async logic-process queue (behind ProcessRunHost)
//   - execution/ — workflow executor + cron scheduler
//
// The root package owns the HTTP bridge files (handler_delegate_*,
// canvas_service_*) that wire adapters/* without import cycles.
package orchestration
