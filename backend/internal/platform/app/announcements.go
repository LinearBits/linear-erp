package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A platform announcement is a message the platform operator shows to the
// users of every tenant (or of the tenants it names) between starts_at and
// ends_at: a maintenance window, a release note, an incident.
//
//	/api/v1/platform/announcements      platform operators: list, create, edit, delete
//	/api/v1/announcements               any signed-in user: the ones showing now for their tenant
//
// A change is pushed to every connected client (an entity_change of
// PlatformAnnouncement) so banners appear and go without a reload; clients
// also refetch on an interval.

type announcementInput struct {
	Title     string     `json:"title"`
	Message   string     `json:"message"`
	Severity  string     `json:"severity"`
	ActionURL string     `json:"action_url"`
	TenantIDs []string   `json:"tenant_ids"`
	StartsAt  *time.Time `json:"starts_at"`
	EndsAt    *time.Time `json:"ends_at"`
}

type announcement struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Message   string     `json:"message"`
	Severity  string     `json:"severity"`
	ActionURL *string    `json:"action_url"`
	TenantIDs []string   `json:"tenant_ids,omitempty"`
	StartsAt  time.Time  `json:"starts_at"`
	EndsAt    *time.Time `json:"ends_at"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// normalize trims and checks an announcement before it is written.
func (in *announcementInput) normalize(now time.Time) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Message = strings.TrimSpace(in.Message)
	in.ActionURL = strings.TrimSpace(in.ActionURL)
	in.Severity = strings.ToLower(strings.TrimSpace(in.Severity))
	switch {
	case in.Title == "":
		return apperr.Validation("an announcement needs a title")
	case len(in.Title) > 200:
		return apperr.Validation("the title is longer than 200 characters")
	case len(in.Message) > 2000:
		return apperr.Validation("the message is longer than 2000 characters")
	}
	if in.Severity == "" {
		in.Severity = "info"
	}
	if in.Severity != "info" && in.Severity != "warning" && in.Severity != "critical" {
		return apperr.Validation("severity must be info, warning or critical")
	}
	if in.ActionURL != "" {
		inApp := strings.HasPrefix(in.ActionURL, "/") && !strings.HasPrefix(in.ActionURL, "//")
		if !inApp && !strings.HasPrefix(in.ActionURL, "https://") {
			return apperr.Validation("the link must be an app path (/…) or an https:// address")
		}
		if len(in.ActionURL) > 500 {
			return apperr.Validation("the link is longer than 500 characters")
		}
	}
	seen := map[string]bool{}
	ids := make([]string, 0, len(in.TenantIDs))
	for _, raw := range in.TenantIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			return apperr.Validation("tenant_ids holds an id that is not a tenant id")
		}
		if !seen[id.String()] {
			seen[id.String()] = true
			ids = append(ids, id.String())
		}
	}
	in.TenantIDs = ids
	if in.StartsAt == nil {
		in.StartsAt = &now
	}
	if in.EndsAt != nil && !in.EndsAt.After(*in.StartsAt) {
		return apperr.Validation("the end must be after the start")
	}
	return nil
}

func nullableText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

const announcementColumns = `id::text, title, message, severity, action_url, tenant_ids::text[], starts_at, ends_at, created_at, updated_at`

func scanAnnouncements(rows pgx.Rows) ([]announcement, error) {
	defer rows.Close()
	out := []announcement{}
	for rows.Next() {
		var a announcement
		var created, updated time.Time
		if err := rows.Scan(&a.ID, &a.Title, &a.Message, &a.Severity, &a.ActionURL, &a.TenantIDs, &a.StartsAt, &a.EndsAt, &created, &updated); err != nil {
			return nil, err
		}
		a.CreatedAt, a.UpdatedAt = &created, &updated
		out = append(out, a)
	}
	return out, rows.Err()
}

func notifyAnnouncementsChanged(hub *adaptershttp.WSHub) {
	if hub != nil {
		// The entity_change shape every client already handles: it refetches
		// the queries of entity PlatformAnnouncement.
		hub.BroadcastToAllTenants(adaptershttp.WSMessage{Type: "entity_change", Timestamp: time.Now(), Data: map[string]any{
			"entity_name": "PlatformAnnouncement", "action": "update", "entity_id": "", "company_id": "",
		}})
	}
}

// mountAnnouncementRoutes registers the operator CRUD (platform operators
// only) and the active-announcements read (any signed-in user).
func mountAnnouncementRoutes(
	router chi.Router,
	cfg platformcfg.Config,
	rdb *redis.Client,
	authMW func(http.Handler) http.Handler,
	pool dbpkg.Pool,
	hub *adaptershttp.WSHub,
) {
	userMiddleware := []func(http.Handler) http.Handler{
		platformhttp.OriginCheckMiddleware(cfg.CORSOrigins),
		authMW,
		platformhttp.ActiveUserMiddleware(),
		platformhttp.TenantScopeMiddleware(nil),
	}
	if cfg.RateLimitPerMin > 0 {
		rl := ratelimit.DistributedRateLimitMiddleware(rdb, cfg.RateLimitPerMin, 1*time.Minute)
		userMiddleware = append([]func(http.Handler) http.Handler{rl}, userMiddleware...)
	}
	adminMiddleware := append(append([]func(http.Handler) http.Handler{}, userMiddleware...), platformhttp.RequirePlatformSuperUser)
	router.Route("/api/v1/platform/announcements", func(r chi.Router) {
		for _, mw := range adminMiddleware {
			r.Use(mw)
		}
		r.Get("/", handleListAnnouncements(pool))
		r.Post("/", handleSaveAnnouncement(pool, hub, false))
		r.Put("/{id}", handleSaveAnnouncement(pool, hub, true))
		r.Delete("/{id}", handleDeleteAnnouncement(pool, hub))
	})
	router.Route("/api/v1/announcements", func(r chi.Router) {
		for _, mw := range userMiddleware {
			r.Use(mw)
		}
		r.Get("/", handleActiveAnnouncements(pool))
	})
}

func handleListAnnouncements(pool dbpkg.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `SELECT `+announcementColumns+` FROM platform_announcements ORDER BY starts_at DESC, created_at DESC LIMIT 500`)
		if err != nil {
			platformhttp.RespondError(w, r, apperr.Internal("failed to list announcements", err))
			return
		}
		list, err := scanAnnouncements(rows)
		if err != nil {
			platformhttp.RespondError(w, r, apperr.Internal("failed to read announcements", err))
			return
		}
		platformhttp.RespondJSON(w, http.StatusOK, list)
	}
}

func handleSaveAnnouncement(pool dbpkg.Pool, hub *adaptershttp.WSHub, update bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in announcementInput
		if err := platformhttp.DecodeJSON(r, &in); err != nil {
			platformhttp.RespondError(w, r, err)
			return
		}
		if err := in.normalize(time.Now()); err != nil {
			platformhttp.RespondError(w, r, err)
			return
		}
		var rows pgx.Rows
		var err error
		if update {
			id := chi.URLParam(r, "id")
			if _, perr := uuid.Parse(id); perr != nil {
				platformhttp.RespondError(w, r, apperr.NotFound("announcement", id))
				return
			}
			rows, err = pool.Query(r.Context(), `UPDATE platform_announcements
				SET title=$2, message=$3, severity=$4, action_url=$5, tenant_ids=$6::uuid[], starts_at=$7, ends_at=$8, updated_at=now()
				WHERE id=$1 RETURNING `+announcementColumns,
				id, in.Title, in.Message, in.Severity, nullableText(in.ActionURL), in.TenantIDs, *in.StartsAt, in.EndsAt)
		} else {
			rows, err = pool.Query(r.Context(), `INSERT INTO platform_announcements
				(title, message, severity, action_url, tenant_ids, starts_at, ends_at, created_by)
				VALUES ($1, $2, $3, $4, $5::uuid[], $6, $7, $8) RETURNING `+announcementColumns,
				in.Title, in.Message, in.Severity, nullableText(in.ActionURL), in.TenantIDs, *in.StartsAt, in.EndsAt,
				nullableText(tenant.FromContext(r.Context()).UserID))
		}
		if err != nil {
			platformhttp.RespondError(w, r, apperr.Internal("failed to save the announcement", err))
			return
		}
		list, err := scanAnnouncements(rows)
		if err != nil {
			platformhttp.RespondError(w, r, apperr.Internal("failed to save the announcement", err))
			return
		}
		if len(list) == 0 {
			platformhttp.RespondError(w, r, apperr.NotFound("announcement", chi.URLParam(r, "id")))
			return
		}
		notifyAnnouncementsChanged(hub)
		status := http.StatusCreated
		if update {
			status = http.StatusOK
		}
		platformhttp.RespondJSON(w, status, list[0])
	}
}

func handleDeleteAnnouncement(pool dbpkg.Pool, hub *adaptershttp.WSHub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if _, err := uuid.Parse(id); err != nil {
			platformhttp.RespondError(w, r, apperr.NotFound("announcement", id))
			return
		}
		tag, err := pool.Exec(r.Context(), `DELETE FROM platform_announcements WHERE id=$1`, id)
		if err != nil {
			platformhttp.RespondError(w, r, apperr.Internal("failed to delete the announcement", err))
			return
		}
		if tag.RowsAffected() == 0 {
			platformhttp.RespondError(w, r, apperr.NotFound("announcement", id))
			return
		}
		notifyAnnouncementsChanged(hub)
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleActiveAnnouncements returns what shows now for the caller's tenant:
// the message, never the audience.
func handleActiveAnnouncements(pool dbpkg.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID := strings.TrimSpace(tenant.FromContext(r.Context()).TenantID)
		var tenantArg any
		if _, err := uuid.Parse(tenantID); err == nil {
			tenantArg = tenantID
		}
		rows, err := pool.Query(r.Context(), `SELECT `+announcementColumns+` FROM platform_announcements
			WHERE starts_at <= now() AND (ends_at IS NULL OR ends_at > now())
			  AND (cardinality(tenant_ids) = 0 OR $1::uuid = ANY(tenant_ids))
			ORDER BY CASE severity WHEN 'critical' THEN 0 WHEN 'warning' THEN 1 ELSE 2 END, starts_at DESC
			LIMIT 5`, tenantArg)
		if err != nil {
			platformhttp.RespondError(w, r, apperr.Internal("failed to load announcements", err))
			return
		}
		list, err := scanAnnouncements(rows)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			platformhttp.RespondError(w, r, apperr.Internal("failed to load announcements", err))
			return
		}
		for i := range list {
			list[i].TenantIDs, list[i].CreatedAt, list[i].UpdatedAt = nil, nil, nil
		}
		platformhttp.RespondJSON(w, http.StatusOK, list)
	}
}
