package interviewcanvas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// WSSubprotocol matches INTERVIEW_WS_SUBPROTOCOL in canvas/types.ts. The
// second offered protocol slot optionally carries the interviewer JWT.
const WSSubprotocol = "linearbits.interview.v1"

// Handler serves the interview canvas REST + WebSocket API.
type Handler struct {
	repo        *Repository
	jwt         pluginkit.JWTManager
	corsOrigins []string
	hub         *roomHub
	authz       plugincaps.AuthorizationPort
	// pluginEnabled reports per-tenant plugin enablement.
	pluginEnabled       func(ctx context.Context, tenantID, pluginID string) bool
	tenantSecurity      platformhttp.TenantSecuritySource
	companyAccess       func(ctx context.Context, userID, companyID, tenantID string) (bool, error)
	statusCheckInterval time.Duration
}

// WithSecurityDeps attaches workspace IP/sign-in rules and company-membership checks
// for interviewer WebSocket connections.
func (h *Handler) WithSecurityDeps(security platformhttp.TenantSecuritySource, companyAccess func(ctx context.Context, userID, companyID, tenantID string) (bool, error)) *Handler {
	h.tenantSecurity = security
	h.companyAccess = companyAccess
	return h
}

// NewHandler wires the interview canvas handler. rdb holds the shared room
// state and carries room events between replicas; live rooms refuse to open
// without it.
func NewHandler(
	repo *Repository,
	jwt pluginkit.JWTManager,
	rdb *redis.Client,
	corsOrigins []string,
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool,
	authz plugincaps.AuthorizationPort,
) *Handler {
	return &Handler{
		repo:          repo,
		jwt:           jwt,
		corsOrigins:   corsOrigins,
		hub:           newRoomHub(rdb),
		pluginEnabled: pluginEnabled,
		authz:         authz,
	}
}

// StartRealtime subscribes this replica to interview room events until ctx
// ends. Called once from the module's background start.
func (h *Handler) StartRealtime(ctx context.Context) { h.hub.start(ctx) }

// recruitmentEnabledFor gates host-resolved public routes: the coarse
// PluginGatingMiddleware cannot own token-addressed paths, so enablement is
// enforced here once the session's tenant is known.
func (h *Handler) recruitmentEnabledFor(ctx context.Context, tenantID string) bool {
	return h.pluginEnabled(ctx, tenantID, "recruitment")
}

// MountAuthed registers tenant-authenticated routes; the recruitment module
// mounts them under /api/v1/plugins/recruitment.
func (h *Handler) MountAuthed(r chi.Router) {
	r.Route("/interview-canvas", func(r chi.Router) {
		r.With(h.requirePermission(plugincaps.ActionCreate)).Post("/sessions", h.CreateSession)
		r.With(h.requirePermission(plugincaps.ActionView)).Get("/sessions", h.ListSessions)
		r.With(h.requirePermission(plugincaps.ActionView)).Get("/sessions/{id}", h.GetSession)
		r.With(h.requirePermission(plugincaps.ActionEdit)).Patch("/sessions/{id}", h.UpdateSession)
		r.With(h.requirePermission(plugincaps.ActionEdit)).Post("/sessions/{id}/end", h.EndSession)
		r.With(h.requirePermission(plugincaps.ActionEdit)).Post("/sessions/{id}/reopen", h.ReopenSession)
		r.With(h.requirePermission(plugincaps.ActionEdit)).Post("/sessions/{id}/rotate-token", h.RotateToken)
		r.With(h.requirePermission(plugincaps.ActionView)).Post("/ws-ticket", h.IssueWSTicket)
	})
}

// IssueWSTicket handles POST /interview-canvas/ws-ticket for cookie- and bearer-authenticated
// interviewers so browser sessions can authenticate the WebSocket handshake via a short-lived ticket.
func (h *Handler) IssueWSTicket(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "recruitment", "interview_canvas_ws_ticket")
	var raw string
	const bearer = "Bearer "
	if header := r.Header.Get("Authorization"); len(header) > len(bearer) && strings.EqualFold(header[:len(bearer)], bearer) {
		raw = strings.TrimSpace(header[len(bearer):])
	}
	if raw == "" {
		claims := platformhttp.UserFromContext(r.Context())
		if claims == nil {
			platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
			return
		}
		if h.jwt == nil {
			platformhttp.RespondError(w, r, apperr.ServiceUnavailable("websocket auth not available"))
			return
		}
		wsClaims := *claims
		wsClaims.ID = ""
		var err error
		raw, err = h.jwt.GenerateTokenFromClaimsWithTTL(&wsClaims, time.Minute)
		if err != nil {
			platformhttp.RespondError(w, r, apperr.Internal("failed to issue websocket token", err))
			return
		}
	}
	ticket, exp := platformhttp.IssueWSTicket(raw)
	if ticket == "" {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("could not issue a websocket ticket"))
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"ticket":     ticket,
		"expires_at": exp.UTC().Format(time.RFC3339),
	})
}

// MountPublic registers anonymous guest routes; mounted under /api/v1/public.
func (h *Handler) MountPublic(r chi.Router) {
	r.Get("/interview-canvas/{token}", h.GetPublicSession)
	r.Get("/interview-canvas/{token}/ws", h.ServeWS)
}

func respondErr(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		platformhttp.RespondError(w, r, apperr.NotFoundMsg("interview session not found"))
		return
	}
	platformhttp.RespondError(w, r, err)
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

// CreateSession handles POST /interview-canvas/sessions.
func (h *Handler) CreateSession(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "recruitment", "interview_canvas_create")
	var body struct {
		Title            string `json:"title"`
		JobApplicationID string `json:"job_application_id"`
	}
	if err := decodeBody(w, r, &body, 16<<10); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	scope := tenant.FromContext(r.Context())
	if scope.TenantID == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("tenant context required"))
		return
	}
	if strings.TrimSpace(scope.CompanyID) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("company context required"))
		return
	}
	jobApplicationID := strings.TrimSpace(body.JobApplicationID)
	if jobApplicationID != "" {
		ok, err := h.repo.ApplicationInScope(r.Context(), jobApplicationID)
		if err != nil {
			respondErr(w, r, err)
			return
		}
		if !ok {
			platformhttp.RespondError(w, r, apperr.Validation("job application not found"))
			return
		}
	}
	token, err := NewGuestToken()
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Internal("failed to generate guest token", err))
		return
	}
	row, err := h.repo.Create(r.Context(), &SessionRow{
		ID:               NewSessionID(),
		TenantID:         scope.TenantID,
		CompanyID:        scope.CompanyID,
		Title:            SanitizeTitle(body.Title),
		JobApplicationID: jobApplicationID,
		GuestToken:       token,
		CreatedByID:      scope.UserID,
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	canShare := h.authz.CheckPermission(r.Context(), interviewPermissionResource, plugincaps.ActionEdit) == nil
	platformhttp.RespondJSON(w, http.StatusCreated, h.toReadDTO(row, canShare))
}

// ListSessions handles GET /interview-canvas/sessions.
func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "recruitment", "interview_canvas_list")
	const pageSize = 50
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 1_000_000 {
			platformhttp.RespondError(w, r, apperr.BadRequest("invalid interview sessions page"))
			return
		}
		page = parsed
	}
	rows, err := h.repo.ListPage(r.Context(), pageSize, (page-1)*pageSize)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	hasMore := len(rows) > pageSize
	if hasMore {
		rows = rows[:pageSize]
	}
	items := make([]*SessionDTO, 0, len(rows))
	canShare := h.authz.CheckPermission(r.Context(), interviewPermissionResource, plugincaps.ActionEdit) == nil
	for _, row := range rows {
		items = append(items, h.toReadDTO(row, canShare))
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"items": items, "page": page, "has_more": hasMore})
}

// GetSession handles GET /interview-canvas/sessions/{id}.
func (h *Handler) GetSession(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "recruitment", "interview_canvas_get")
	row, err := h.repo.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	canShare := h.authz.CheckPermission(r.Context(), interviewPermissionResource, plugincaps.ActionEdit) == nil
	platformhttp.RespondJSON(w, http.StatusOK, h.toReadDTO(row, canShare))
}

// UpdateSession handles PATCH /interview-canvas/sessions/{id}.
func (h *Handler) UpdateSession(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "recruitment", "interview_canvas_update")
	var body struct {
		Title            *string         `json:"title"`
		Canvas           json.RawMessage `json:"canvas"`
		Questions        json.RawMessage `json:"questions"`
		Notes            *string         `json:"notes"`
		Rubric           json.RawMessage `json:"rubric"`
		Recommendation   *string         `json:"recommendation"`
		CanvasLocked     *bool           `json:"canvas_locked"`
		GuestLinkEnabled *bool           `json:"guest_link_enabled"`
	}
	if err := decodeBody(w, r, &body, maxCanvasBytes+maxSideJSONBytes); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	if len(body.Canvas) > maxCanvasBytes {
		platformhttp.RespondError(w, r, apperr.BadRequest("canvas snapshot too large"))
		return
	}
	if len(body.Questions) > maxSideJSONBytes || len(body.Rubric) > maxSideJSONBytes {
		platformhttp.RespondError(w, r, apperr.BadRequest("payload too large"))
		return
	}
	if body.Notes != nil && len(*body.Notes) > maxNotesLen {
		platformhttp.RespondError(w, r, apperr.BadRequest("notes too long"))
		return
	}
	if err := validateJSONShape(body.Canvas, false, "canvas must be a JSON object"); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := validateJSONShape(body.Questions, true, "questions must be a JSON array"); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := validateJSONShape(body.Rubric, true, "rubric must be a JSON array"); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	patch := UpdatePatch{
		Canvas:           body.Canvas,
		Questions:        body.Questions,
		Notes:            body.Notes,
		Rubric:           body.Rubric,
		Recommendation:   body.Recommendation,
		CanvasLocked:     body.CanvasLocked,
		GuestLinkEnabled: body.GuestLinkEnabled,
	}
	if body.Title != nil {
		t := SanitizeTitle(*body.Title)
		patch.Title = &t
	}
	if patch.IsEmpty() {
		platformhttp.RespondError(w, r, apperr.BadRequest("no fields to update"))
		return
	}
	row, err := h.repo.Update(r.Context(), chi.URLParam(r, "id"), patch)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	if body.CanvasLocked != nil {
		h.hub.setLocked(r.Context(), roomKey(row.TenantID, row.ID), *body.CanvasLocked)
	}
	if body.GuestLinkEnabled != nil && !*body.GuestLinkEnabled {
		h.hub.kickGuests(r.Context(), roomKey(row.TenantID, row.ID))
	}
	platformhttp.RespondJSON(w, http.StatusOK, toDTO(row))
}

// EndSession handles POST /interview-canvas/sessions/{id}/end.
func (h *Handler) EndSession(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "recruitment", "interview_canvas_end")
	row, err := h.repo.End(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	h.hub.broadcastSessionEnded(r.Context(), row.TenantID, row.ID)
	platformhttp.RespondJSON(w, http.StatusOK, toDTO(row))
}

// ReopenSession handles POST /interview-canvas/sessions/{id}/reopen.
func (h *Handler) ReopenSession(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "recruitment", "interview_canvas_reopen")
	row, err := h.repo.Reopen(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	h.hub.setEnded(r.Context(), roomKey(row.TenantID, row.ID), false)
	platformhttp.RespondJSON(w, http.StatusOK, toDTO(row))
}

// RotateToken handles POST /interview-canvas/sessions/{id}/rotate-token.
// Rotation invalidates the previous guest link immediately.
func (h *Handler) RotateToken(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "recruitment", "interview_canvas_rotate")
	token, err := NewGuestToken()
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Internal("failed to generate guest token", err))
		return
	}
	row, err := h.repo.RotateToken(r.Context(), chi.URLParam(r, "id"), token)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	// Guests already in the room joined with the old link.
	h.hub.kickGuests(r.Context(), roomKey(row.TenantID, row.ID))
	platformhttp.RespondJSON(w, http.StatusOK, toDTO(row))
}

// GetPublicSession handles GET /api/v1/public/interview-canvas/{token}
// (anonymous, sanitized). Disabled and expired links are indistinguishable
// from missing sessions on purpose.
func (h *Handler) GetPublicSession(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "recruitment", "interview_canvas_public")

	row, err := h.repo.GetByGuestToken(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	// Repair 168: the lookup above bypassed RLS to discover the tenant; every
	// check from here on must continue in that session's tenant, not the
	// unscoped ctx the public request arrived with (plugin-enablement reads
	// are RLS-scoped too and would otherwise silently see "disabled").
	ctx := tenant.WithScope(r.Context(), tenant.Scope{TenantID: row.TenantID, CompanyID: row.CompanyID})
	if !GuestLinkOpen(row, time.Now()) || !h.recruitmentEnabledFor(ctx, row.TenantID) {
		platformhttp.RespondError(w, r, apperr.NotFoundMsg("interview session not found"))
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, toPublicDTO(row))
}

func validateJSONShape(raw json.RawMessage, wantArray bool, msg string) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return apperr.BadRequest(msg)
	}
	if wantArray {
		var dst []any
		if err := json.Unmarshal(trimmed, &dst); err != nil {
			return apperr.BadRequest(msg)
		}
		return nil
	}
	var dst map[string]any
	if err := json.Unmarshal(trimmed, &dst); err != nil {
		return apperr.BadRequest(msg)
	}
	return nil
}

/* ------------------------------------------------------------------ */
/* WebSocket room                                                      */
/* ------------------------------------------------------------------ */

type wsInbound struct {
	Type string          `json:"type"`
	Name string          `json:"name,omitempty"`
	Op   json.RawMessage `json:"op,omitempty"`
}

// ServeWS authenticates (JWT subprotocol = interviewer, otherwise guest),
// upgrades, and runs the interview room protocol: join/room_state handshake,
// op relay with server-side role gating, keepalive, and leave broadcasts.
