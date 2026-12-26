package interviewcanvas

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (h *Handler) wsStatusInterval() time.Duration {
	if h.statusCheckInterval > 0 {
		return h.statusCheckInterval
	}
	return wsPingPeriod
}

func interviewWSAccountActive(ctx context.Context, userID, tenantID string) error {
	checker := platformauth.GetUserStatusChecker()
	if checker == nil || userID == "" || strings.HasPrefix(userID, "apikey:") {
		return nil
	}
	active, err := checker.IsUserActive(ctx, userID, tenantID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "recruitment.interviewcanvas.ws_user_status_check_failed",
			logging.ErrorAttr(err), slog.String("user_id", userID))
		return apperr.ServiceUnavailable("authentication service temporarily unavailable")
	}
	if !active {
		logging.LogSecurityEvent(ctx, slog.LevelWarn, "recruitment.interviewcanvas.ws_inactive_account", "inactive_or_deleted",
			slog.String("user_id", userID))
		return apperr.UnauthorizedWithCode(apperr.ErrCodeTokenExpired, "account is not active")
	}
	return nil
}

func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "recruitment", "interview_canvas_ws")

	session, err := h.repo.GetByGuestToken(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	// Repair 168: the lookup above bypassed RLS to discover the tenant; the
	// enablement check below is RLS-scoped too, so it must continue in that
	// session's tenant rather than the unscoped ctx this public WS upgrade
	// arrived with. The interviewer branch below re-scopes further (with the
	// caller's own identity) via authorizeInterviewer.
	r = r.WithContext(tenant.WithScope(r.Context(), tenant.Scope{TenantID: session.TenantID, CompanyID: session.CompanyID}))
	if !h.recruitmentEnabledFor(r.Context(), session.TenantID) {
		platformhttp.RespondError(w, r, apperr.NotFoundMsg("interview session not found"))
		return
	}

	role := "guest"
	displayName := ""
	userID := ""
	var tokenExpiresAt time.Time
	offeredProtocol := r.Header.Get("Sec-WebSocket-Protocol")
	raw := platformhttp.CredentialFromProtocols(offeredProtocol)
	if jwt, ok := platformhttp.ConsumeWSTicket(raw); ok {
		raw = jwt
	}
	platformhttp.RedactWSProtocol(r)
	if raw != "" {
		if h.jwt == nil {
			platformhttp.RespondError(w, r, apperr.Internal("websocket auth not available", nil))
			return
		}
		claims, verr := h.jwt.ValidateToken(r.Context(), raw)
		if verr != nil {
			platformhttp.RespondError(w, r, apperr.Unauthorized("invalid or expired token"))
			return
		}
		if claims.ExpiresAt != nil && !claims.ExpiresAt.Time.After(time.Now()) {
			platformhttp.RespondError(w, r, apperr.Unauthorized("invalid or expired token"))
			return
		}
		if statusErr := interviewWSAccountActive(r.Context(), claims.UserID, session.TenantID); statusErr != nil {
			platformhttp.RespondError(w, r, statusErr)
			return
		}
		var admitEndsAt time.Time
		if h.tenantSecurity != nil {
			var admitErr error
			admitEndsAt, admitErr = platformhttp.AdmitSocket(r.Context(), h.tenantSecurity, r, claims, session.TenantID)
			if admitErr != nil {
				platformhttp.RespondError(w, r, admitErr)
				return
			}
		}
		ctx, authErr := h.authorizeInterviewer(r.Context(), claims, session.TenantID, session.CompanyID)
		if authErr != nil {
			platformhttp.RespondError(w, r, authErr)
			return
		}
		r = r.WithContext(ctx)
		role = "interviewer"
		displayName = claims.Email
		userID = claims.UserID
		if claims.ExpiresAt != nil {
			tokenExpiresAt = claims.ExpiresAt.Time
		}
		if !admitEndsAt.IsZero() && (tokenExpiresAt.IsZero() || admitEndsAt.Before(tokenExpiresAt)) {
			tokenExpiresAt = admitEndsAt
		}
	}
	if role == "guest" {
		if !GuestLinkOpen(session, time.Now()) {
			platformhttp.RespondError(w, r, apperr.NotFoundMsg("interview session not found"))
			return
		}
		if session.Status != StatusActive {
			platformhttp.RespondError(w, r, apperr.Forbidden("interview has ended"))
			return
		}
	}

	if !h.hub.available() {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("live interviews are unavailable"))
		return
	}

	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     h.wsCheckOrigin,
	}
	respHdr := http.Header{}
	if negotiateSubprotocol(offeredProtocol) {
		respHdr.Set("Sec-WebSocket-Protocol", WSSubprotocol)
	}
	conn, err := upgrader.Upgrade(platformhttp.UpgradeWriter(w), r, respHdr)
	if err != nil {
		return
	}
	peerConn := newWSPeerConn(conn)

	key := roomKey(session.TenantID, session.ID)
	ctx := r.Context()
	// joined is read by the keepalive goroutine to refresh shared presence.
	var joined atomic.Pointer[PeerDTO]

	defer func() {
		if joined.Load() != nil {
			leaveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), wsWriteWait)
			if left := h.hub.leave(leaveCtx, key, peerConn); left != nil {
				h.hub.broadcast(leaveCtx, key, left.ID, map[string]any{"type": "peer_left", "peerId": left.ID})
			}
			cancel()
		}
		_ = peerConn.close()
	}()

	conn.SetReadLimit(wsMaxMessage)
	if err := conn.SetReadDeadline(time.Now().Add(wsPongWait)); err != nil {
		return
	}
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		defer logging.Recover(ctx, "interviewcanvas.ws_keepalive")
		t := time.NewTicker(wsPingPeriod)
		defer t.Stop()
		var statusCh <-chan time.Time
		if role == "interviewer" && userID != "" {
			statusTicker := time.NewTicker(h.wsStatusInterval())
			defer statusTicker.Stop()
			statusCh = statusTicker.C
		}
		var expiredCh <-chan time.Time
		if role == "interviewer" && !tokenExpiresAt.IsZero() {
			wait := time.Until(tokenExpiresAt)
			if wait <= 0 {
				_ = peerConn.close()
				return
			}
			expTimer := time.NewTimer(wait)
			defer expTimer.Stop()
			expiredCh = expTimer.C
		}
		for {
			select {
			case <-stop:
				return
			case <-expiredCh:
				_ = peerConn.close()
				return
			case <-statusCh:
				if err := interviewWSAccountActive(ctx, userID, session.TenantID); err != nil {
					_ = peerConn.writeJSON(map[string]any{"type": "error", "message": "account is not active"})
					_ = peerConn.close()
					return
				}
				if h.companyAccess != nil && session.CompanyID != "" {
					allowed, cerr := h.companyAccess(ctx, userID, session.CompanyID, session.TenantID)
					if cerr != nil || !allowed {
						_ = peerConn.writeJSON(map[string]any{"type": "error", "message": "access denied"})
						_ = peerConn.close()
						return
					}
				}
			case <-t.C:
				if err := peerConn.writePing(); err != nil {
					_ = peerConn.close()
					return
				}
				if peer := joined.Load(); peer != nil {
					if err := h.hub.touch(ctx, key, *peer); err != nil {
						h.hub.logFailure(ctx, "touch", err)
					}
				}
			}
		}
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var msg wsInbound
		if err := json.Unmarshal(data, &msg); err != nil {
			logging.InfraEvent(r.Context(), slog.LevelWarn, "recruitment.interviewcanvas.ws_malformed_message",
				logging.ErrorAttr(err),
				slog.String("tenant_id", session.TenantID),
				slog.String("session_id", session.ID),
				slog.String(logging.FieldFailureLocation, "interviewcanvas.Handler.ServeWS"),
				slog.String(logging.FieldFailureReason, "malformed_ws_message"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			)
			continue
		}
		switch msg.Type {
		case "join":
			name := SanitizeGuestName(msg.Name)
			if role == "interviewer" && strings.TrimSpace(msg.Name) == "" && displayName != "" {
				name = SanitizeGuestName(displayName)
			}
			if joined.Load() != nil {
				continue
			}
			// Per-connection id: an interviewer with two tabs must not collide
			// (peer maps, cursors and LWW tiebreaks key off this id).
			peerID := uuid.New().String()[:8]
			if userID != "" {
				peerID = userID + "-" + peerID[:4]
			}
			self, locked, err := h.hub.join(ctx, key, peerConn,
				PeerDTO{ID: peerID, Name: name, Role: role},
				session.CanvasLocked, session.Status != StatusActive)
			if err != nil {
				h.hub.logFailure(ctx, "join", err)
				_ = peerConn.writeJSON(map[string]any{"type": "error", "message": "could not join the interview"})
				return
			}
			joined.Store(&self)
			peers, err := h.hub.peersSnapshot(ctx, key, self.ID)
			if err != nil {
				h.hub.logFailure(ctx, "peers", err)
				return
			}
			if err := peerConn.writeJSON(map[string]any{
				"type":   "room_state",
				"you":    self,
				"peers":  peers,
				"locked": locked,
			}); err != nil {
				return
			}
			h.hub.broadcast(ctx, key, self.ID, map[string]any{"type": "peer_joined", "peer": self})
		case "op":
			self := joined.Load()
			if self == nil || len(msg.Op) == 0 {
				continue
			}
			// Room state (lock, ended) changes only through the REST endpoints,
			// which write the session row first; SanitizeRelayedOp enforces both
			// kind allowlists and payload-field gating for locked/ended rooms.
			safeOp, ok := SanitizeRelayedOp(msg.Op, role, h.hub.isLocked(key), h.hub.isEnded(key))
			if !ok {
				continue
			}
			h.hub.broadcast(ctx, key, self.ID, map[string]any{"type": "op", "from": self.ID, "op": safeOp})
		case "ping":
			if err := peerConn.writeJSON(map[string]any{"type": "pong"}); err != nil {
				return
			}
		}
	}
}

func negotiateSubprotocol(header string) bool {
	for _, p := range strings.Split(header, ",") {
		if strings.TrimSpace(p) == WSSubprotocol {
			return true
		}
	}
	return false
}

func (h *Handler) wsCheckOrigin(r *http.Request) bool {
	return platformhttp.IsAllowedCORSOrigin(r.Header.Get("Origin"), h.corsOrigins)
}
