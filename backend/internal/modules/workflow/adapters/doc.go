// Package handlers (import path …/workflow/adapters) is the transport adapter
// layer for the workflow module: HTTP route mounting, WebSocket sessions, and
// request/response handling.
//
// Authz model:
//   - Authenticated HTTP routes enforce RBAC via injected Guard / AuthView /
//     AuthEdit callbacks that call AuthorizationPort.CheckPermission.
//   - Public mounts (HTTP triggers, public share links, bot webhooks) intentionally
//     skip JWT RBAC; they rely on trigger secrets / link tokens / webhook verify.
//   - WebSocket ServeWS authenticates via a one-time ticket or JWT in the
//     subprotocol handshake (browsers cannot send Authorization on upgrade),
//     then CheckViewByCtx before the session joins its workflow room and
//     CheckEditByCtx for node editing locks.
//     That WS handshake path is the documented exception to “CheckPermission in
//     handlers/http/routes.go” symmetry — see docs/architecture/BACKEND-MODULE-SYMMETRY.md.
package handlers
