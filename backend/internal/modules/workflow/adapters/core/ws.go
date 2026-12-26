package core

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-bits/shared/safe"
)

const wsSubprotocol = "linearbits.workflow.v1"

const (
	wsWriteWait  = 10 * time.Second
	wsPongWait   = 60 * time.Second
	wsPingPeriod = (wsPongWait * 9) / 10
	wsMaxMessage = 64 << 10
	// wsCursorInterval is the shortest gap between two relayed cursor
	// positions of one session; faster updates are dropped.
	wsCursorInterval = 50 * time.Millisecond
	// wsAccessCheckInterval is how often an open session's right to the
	// workflow is checked again (see wsWatchAccess).
	wsAccessCheckInterval = time.Minute
	// wsRefusalFlush is how long a session that lost its access is given to
	// receive the reason before its connection is closed.
	wsRefusalFlush = 250 * time.Millisecond
	// wsMaxNodeIDLength bounds the node id of a lock request. The id is not
	// checked against the stored workflow, because a node the studio has not
	// saved yet can be locked too.
	wsMaxNodeIDLength = 128
)

// wsClientMessage is a message a studio session sends:
//
//	{"type":"presence","presence":{"x":120,"y":80,"ts":1700000000000}}  cursor position
//	{"type":"node_lock","nodeId":"n1"}                                  take a node's editing lock
//	{"type":"node_unlock","nodeId":"n1"}                                release it
//
// A lock is requested and released one node per message; a nodeId is at most
// wsMaxNodeIDLength bytes. The workflow itself is saved and run over REST
// (versioned PUT, execute): the socket carries presence, locks and run
// progress only.
type wsClientMessage struct {
	Type     string    `json:"type"`
	Presence *wsCursor `json:"presence,omitempty"`
	NodeID   string    `json:"nodeId,omitempty"`
}

// wsCursor is a session's pointer position on the canvas.
type wsCursor struct {
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	Ts int64   `json:"ts"`
}

// wsErrorMessage is the "error" server message. A connection that is refused
// receives nothing else and is closed: workflow_not_found, access_denied,
// permission_denied (no view access), too_many_sessions and room_full. The
// other codes answer one message and leave the session open:
// permission_denied (lock without edit access), lock_limit, invalid_message
// and unsupported_message.
type wsErrorMessage struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func wsError(code, message string) wsErrorMessage {
	return wsErrorMessage{Type: "error", Code: code, Message: message}
}

type wsState struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description *string        `json:"description"`
	Trigger     string         `json:"trigger"`
	Runtime     string         `json:"runtime"`
	Enabled     bool           `json:"enabled"`
	Nodes       []wftypes.Node `json:"nodes"`
	Edges       []wftypes.Edge `json:"edges"`
	Timestamp   int64          `json:"timestamp"`
}

// ServeWS authenticates, upgrades, and runs the workflow editor session protocol.
//
// Authz exception (documented): browsers cannot send an Authorization header on
// WebSocket upgrade, so this path validates a one-time ticket or JWT from the
// subprotocol handshake instead of the HTTP middleware. After the upgrade the
// caller must be allowed to view the workflow before any state is sent; the
// session then joins the workflow's room (unless the room or the user is at
// its session limit), so presence, node locks and execution_update messages
// reach it without it ever sending a message.
func (h *HTTP) ServeWS(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "ws_session")

	offeredProtocol := r.Header.Get("Sec-WebSocket-Protocol")
	raw := platformhttp.CredentialFromProtocols(offeredProtocol)
	if jwt, ok := platformhttp.ConsumeWSTicket(raw); ok {
		raw = jwt
	}
	platformhttp.RedactWSProtocol(r)
	if raw == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("missing authorization token"))
		return
	}
	claims, err := h.deps.JWT.ValidateToken(r.Context(), raw)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Unauthorized("invalid or expired token"))
		return
	}

	tenantID, terr := resolveWorkflowWSTenant(claims.TenantID, chi.URLParam(r, "tenantId"), claims.Role)
	if terr != nil {
		platformhttp.RespondError(w, r, terr)
		return
	}
	if statusErr := workflowWSAccountActive(r.Context(), claims.UserID, tenantID); statusErr != nil {
		platformhttp.RespondError(w, r, statusErr)
		return
	}
	var admitEndsAt time.Time
	if h.deps.TenantSecurity != nil {
		var admitErr error
		admitEndsAt, admitErr = platformhttp.AdmitSocket(r.Context(), h.deps.TenantSecurity, r, claims, tenantID)
		if admitErr != nil {
			platformhttp.RespondError(w, r, admitErr)
			return
		}
	}
	if h.deps.CompanyAccess != nil && strings.TrimSpace(claims.CompanyID) != "" && !tenant.IsTenantAdminRole(claims.Role) {
		allowed, cerr := h.deps.CompanyAccess(r.Context(), claims.UserID, claims.CompanyID, tenantID)
		if cerr != nil {
			platformhttp.RespondError(w, r, apperr.ServiceUnavailable("authorization service temporarily unavailable"))
			return
		}
		if !allowed {
			platformhttp.RespondError(w, r, apperr.Forbidden("access denied"))
			return
		}
	}
	scope := tenant.Scope{
		TenantID: tenantID, CompanyID: claims.CompanyID,
		UserID: claims.UserID, Role: claims.Role,
		BaseRoleType: claims.BaseRoleType, RoleID: claims.RoleID,
	}
	if err := h.deps.CheckPluginEnabled(tenant.WithScope(r.Context(), scope)); err != nil {
		platformhttp.RespondError(w, r, apperr.Forbidden("workflow plugin is not enabled for this tenant"))
		return
	}

	// The request context ends when the upgrade completes, so the session runs
	// on a detached context that is cancelled when the connection closes.
	ctx, cancel := context.WithCancel(tenant.DetachedScopeContext(r.Context(), "workflow", "websocket_session", scope))
	defer cancel()
	ctx = context.WithValue(ctx, platformauth.ClaimsContextKey, claims)

	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     h.wsCheckOrigin,
	}
	respHdr := http.Header{}
	if negotiateWSSub(offeredProtocol) {
		respHdr.Set("Sec-WebSocket-Protocol", wsSubprotocol)
	}
	conn, err := upgrader.Upgrade(platformhttp.UpgradeWriter(w), r, respHdr)
	if err != nil {
		return
	}
	session := newWSSession(conn, claims.UserID, uuid.NewString(), claims.Email)
	defer session.close()

	workflowID := chi.URLParam(r, "workflowId")
	roomKey := wsRoomKey(tenantID, workflowID)
	wf, refusal := h.wsAuthorize(ctx, workflowID, claims.CompanyID, claims.Role)
	if refusal == nil {
		refusal = workflowRooms.join(roomKey, session)
	}
	if refusal != nil {
		wsWriteDirect(ctx, conn, workflowID, *refusal)
		return
	}
	defer workflowRooms.leave(roomKey, session)

	// The session is in the room before its write pump starts: what the room
	// sends it meanwhile waits in its queue, so init is always its first frame.
	if !wsWriteDirect(ctx, conn, workflowID, map[string]any{"type": "init", "state": toWSState(wf)}) {
		return
	}
	safe.Go(ctx, "erp.workflow.ws.write_pump", func(ctx context.Context) {
		session.writePump(ctx, workflowID)
	})
	var expiresAt time.Time
	if claims.ExpiresAt != nil {
		expiresAt = claims.ExpiresAt.Time
	}
	if !admitEndsAt.IsZero() && (expiresAt.IsZero() || admitEndsAt.Before(expiresAt)) {
		expiresAt = admitEndsAt
	}
	safe.Go(ctx, "erp.workflow.ws.watch_access", func(ctx context.Context) {
		h.wsWatchAccess(ctx, session, workflowID, claims.CompanyID, claims.Role, expiresAt, wsAccessCheckInterval)
	})

	h.wsReadLoop(ctx, roomKey, workflowID, session)
}

// workflowWSAccountActive refuses a handshake or periodic re-check for a
// deactivated/deleted user or suspended/deleted workspace.
func workflowWSAccountActive(ctx context.Context, userID, tenantID string) error {
	checker := platformauth.GetUserStatusChecker()
	if checker == nil || userID == "" || strings.HasPrefix(userID, "apikey:") {
		return nil
	}
	active, err := checker.IsUserActive(ctx, userID, tenantID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "workflow.ws.user_status_check_failed",
			logging.ErrorAttr(err), slog.String("user_id", userID))
		return apperr.ServiceUnavailable("authentication service temporarily unavailable")
	}
	if !active {
		logging.LogSecurityEvent(ctx, slog.LevelWarn, "workflow.ws.inactive_account", "inactive_or_deleted",
			slog.String("user_id", userID))
		return apperr.UnauthorizedWithCode(apperr.ErrCodeTokenExpired, "account is not active")
	}
	return nil
}

// wsWatchAccess ends a session that may no longer follow the workflow. The
// handshake authorizes a session once, but a studio tab stays open for hours
// and keeps receiving every run's step inputs and outputs: without a second
// look, a user whose sign-in ended, who was removed from a private workflow
// or whose workflow was deleted would go on reading them. So the session is
// closed when its token expires (the studio reconnects with a fresh ticket if
// the user is still signed in), and every interval the workflow is read again
// as the caller: a refusal is sent as the error it would have been at the
// handshake, and the connection closed.
func (h *HTTP) wsWatchAccess(ctx context.Context, s *wsSession, workflowID, companyID, role string, expiresAt time.Time, every time.Duration) {
	defer logging.Recover(ctx, "workflow.ws_access_watch")
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	var expired <-chan time.Time
	if !expiresAt.IsZero() {
		timer := time.NewTimer(time.Until(expiresAt))
		defer timer.Stop()
		expired = timer.C
	}
	for {
		select {
		case <-s.done:
			return
		case <-expired:
			// Not an error the studio stops on: it asks for a new ticket.
			s.close()
			return
		case <-ticker.C:
			checkCtx := ctx
			if scope := tenant.FromContext(checkCtx); scope.UserID == "" && s != nil && s.userID != "" {
				scope.UserID = s.userID
				checkCtx = tenant.WithScope(checkCtx, scope)
			}
			if _, refusal := h.wsAuthorize(checkCtx, workflowID, companyID, role); refusal != nil {
				s.enqueueJSON(*refusal)
				_ = safe.SleepOrDone(ctx, s.done, wsRefusalFlush)
				s.close()
				return
			}
		}
	}
}

// wsAuthorize loads the workflow for the caller. A workflow that is missing,
// hidden from the caller or owned by another company is refused, as is a
// deactivated user or caller without view permission.
func (h *HTTP) wsAuthorize(ctx context.Context, workflowID, companyID, role string) (*wftypes.Workflow, *wsErrorMessage) {
	if scope := tenant.FromContext(ctx); scope.UserID != "" {
		if err := workflowWSAccountActive(ctx, scope.UserID, scope.TenantID); err != nil {
			refusal := wsError("access_denied", "account is not active")
			return nil, &refusal
		}
	}
	wf, err := h.deps.Svc.GetWorkflow(ctx, workflowID)
	if workflowWSDocumentMissing(wf, err) {
		refusal := wsError("workflow_not_found", "workflow not found")
		return nil, &refusal
	}
	// GetWorkflow scopes by tenant; several companies can share one, so the
	// workflow's company is checked against the caller's as the REST
	// middleware would.
	if !workflowWSCompanyAllowed(companyID, wf.CompanyID, role) {
		refusal := wsError("access_denied", "access denied")
		return nil, &refusal
	}
	if scope := tenant.FromContext(ctx); h.deps.CompanyAccess != nil && scope.UserID != "" && strings.TrimSpace(wf.CompanyID) != "" && !tenant.IsTenantAdminRole(role) {
		allowed, cerr := h.deps.CompanyAccess(ctx, scope.UserID, wf.CompanyID, scope.TenantID)
		if cerr != nil || !allowed {
			refusal := wsError("access_denied", "access denied")
			return nil, &refusal
		}
	}
	if err := h.deps.CheckViewByCtx(ctx); err != nil {
		refusal := wsError("permission_denied", "permission denied: view access required")
		return nil, &refusal
	}
	return wf, nil
}

// wsWriteDirect writes one frame before the session's write pump exists.
func wsWriteDirect(ctx context.Context, conn *websocket.Conn, workflowID string, v any) bool {
	err := conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
	if err == nil {
		err = conn.WriteJSON(v)
	}
	if err != nil {
		logWS(ctx, "workflow.ws.write_failed", workflowID, logging.ErrorKindInfra, err)
		return false
	}
	return true
}

// writePump is the session's only writer: it sends queued frames and the
// keepalive pings until the session closes.
func (s *wsSession) writePump(ctx context.Context, workflowID string) {
	defer logging.Recover(ctx, "workflow.ws_write_pump")
	defer s.close()
	ping := time.NewTicker(wsPingPeriod)
	defer ping.Stop()
	for {
		var (
			messageType = websocket.TextMessage
			frame       []byte
		)
		select {
		case <-s.done:
			return
		case frame = <-s.send:
		case <-ping.C:
			messageType = websocket.PingMessage
		}
		err := s.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
		if err == nil {
			err = s.conn.WriteMessage(messageType, frame)
		}
		if err != nil {
			// A write to a browser that already went away is how most
			// sessions end; only a failure on a live session is worth a line.
			if !s.closed.Load() {
				logWS(ctx, "workflow.ws.write_failed", workflowID, logging.ErrorKindInfra, err)
			}
			return
		}
	}
}

func (h *HTTP) wsReadLoop(ctx context.Context, roomKey, workflowID string, s *wsSession) {
	s.conn.SetReadLimit(wsMaxMessage)
	if err := s.conn.SetReadDeadline(time.Now().Add(wsPongWait)); err != nil {
		return
	}
	s.conn.SetPongHandler(func(string) error {
		return s.conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})

	var lastCursor time.Time
	for {
		_, data, err := s.conn.ReadMessage()
		if err != nil {
			return
		}
		var msg wsClientMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			logWS(ctx, "workflow.ws.malformed_client_message", workflowID, logging.ErrorKindClient, err)
			s.enqueueJSON(wsError("invalid_message", "message is not valid JSON"))
			continue
		}
		switch msg.Type {
		case "presence":
			if now := time.Now(); msg.Presence != nil && now.Sub(lastCursor) >= wsCursorInterval {
				lastCursor = now
				wsRelayCursor(roomKey, s, *msg.Presence)
			}
		case "node_lock":
			h.wsLockNode(ctx, roomKey, s, msg.NodeID)
		case "node_unlock":
			workflowRooms.unlock(roomKey, s, msg.NodeID)
		default:
			s.enqueueJSON(wsError("unsupported_message", "unsupported message type"))
		}
	}
}

// wsRelayCursor sends a session's cursor position to the other sessions. The
// identity comes from the session, never from the message.
func wsRelayCursor(roomKey string, s *wsSession, cursor wsCursor) {
	peer := s.peer()
	peer.wsCursor = &cursor
	frame, err := json.Marshal(wsPresenceMessage{Type: "presence", Peers: []wsPresencePeer{peer}})
	if err != nil {
		return
	}
	workflowRooms.broadcast(roomKey, s, frame, true)
}

// wsLockNode gives the caller the node's editing lock. Locking is an edit
// action; when another session already holds the lock the caller is told who.
func (h *HTTP) wsLockNode(ctx context.Context, roomKey string, s *wsSession, nodeID string) {
	if nodeID == "" {
		return
	}
	if len(nodeID) > wsMaxNodeIDLength {
		s.enqueueJSON(wsError("invalid_message", "nodeId is too long"))
		return
	}
	if err := h.deps.CheckEditByCtx(ctx); err != nil {
		s.enqueueJSON(wsError("permission_denied", "permission denied: edit access required"))
		return
	}
	workflowRooms.lock(roomKey, s, nodeID)
}

// logWS records a failure of a workflow WebSocket session.
func logWS(ctx context.Context, event, workflowID string, kind logging.ErrorKind, err error) {
	logging.InfraEvent(
		ctx, slog.LevelWarn, event,
		logging.ErrorAttr(err),
		slog.String("workflow_id", workflowID),
		slog.String(logging.FieldFailureLocation, "workflow.HTTP.ServeWS"),
		slog.String(logging.FieldErrorKind, string(kind)),
	)
}

func resolveWorkflowWSTenant(claimTenantID, pathTenantID, role string) (string, error) {
	claimTenantID = strings.TrimSpace(claimTenantID)
	pathTenantID = strings.TrimSpace(pathTenantID)
	if claimTenantID != "" {
		if pathTenantID != "" && pathTenantID != claimTenantID {
			return "", apperr.Forbidden("tenant does not match authenticated tenant")
		}
		return claimTenantID, nil
	}
	if pathTenantID == "" {
		return "", apperr.BadRequest("tenant context required")
	}
	if !tenant.IsPlatformAdminRole(role) {
		return "", apperr.Forbidden("tenant context required")
	}
	return pathTenantID, nil
}

func workflowWSDocumentMissing(wf *wftypes.Workflow, err error) bool {
	return err != nil || wf == nil || wf.IsTableOnly()
}

func workflowWSCompanyAllowed(claimCompanyID, workflowCompanyID, role string) bool {
	wfCompany := strings.TrimSpace(workflowCompanyID)
	if wfCompany == "" {
		return true
	}
	if tenant.IsTenantAdminRole(role) {
		return true
	}
	return strings.TrimSpace(claimCompanyID) == wfCompany
}
