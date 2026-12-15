// Package openapicontract drives a full OpenAPI operation sweep against an
// in-process or live HTTP surface, classifies each response (PASS/SOFT/HARD),
// and aggregates a per-module report with CI gates.
//
// The runner expands swagger paths across every entity and function, synthesizes
// request bodies from component schemas, orders operations for lifecycle
// safety (list before create before get/update/delete), and applies targeted
// probes for paths that cannot use generic placeholders:
//
//   - Infra and WebSocket routes may return non-JSON bodies.
//   - MutationProbeFunctions receive an empty JSON object so handlers reject
//     missing required fields before irreversible work runs.
//   - Billing Stripe webhooks receive a minimal event plus an invalid signature.
//   - Tenant-wide JWT rotate runs last with a refreshed bearer token.
//
// Both backend/internal/platform/app/openapi_contract_test.go (in-process) and
// backend/internal/adapters/http/openapi_contract_live_test.go (live HTTP) use
// this engine.
package openapicontract
