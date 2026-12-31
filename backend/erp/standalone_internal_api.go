package erp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	erphttpport "github.com/LinearBits/linear-bits/shared/erpcontract/httpport"
	"github.com/LinearBits/linear-bits/shared/httputil"
	"github.com/LinearBits/linear-bits/shared/mcp"
	"github.com/LinearBits/linear-bits/shared/serviceauth"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func mountStandaloneInternalAPI(mux *http.ServeMux, rt *Runtime, ports *StandalonePorts) {
	if mux == nil || ports == nil || ports.Verifier == nil {
		return
	}
	guard := serviceauth.Middleware(ports.Verifier, func(w http.ResponseWriter, r *http.Request, _ error) {
		httputil.WriteErrForRequest(w, r, http.StatusUnauthorized, "unauthorized", "invalid service token")
	})
	internalMux := http.NewServeMux()
	internalMux.HandleFunc("POST /api/internal/v1/events/webhook", handleInternalWebhook(rt))
	internalMux.HandleFunc("POST /api/internal/v1/people/presence", handleInternalPeoplePresence(rt))
	internalMux.HandleFunc("POST /api/internal/v1/people/accounts", handleInternalPeopleAccounts(rt))
	internalMux.HandleFunc("POST /api/internal/v1/search", handleInternalSearch(rt))
	internalMux.HandleFunc("POST /api/internal/v1/revenue/postings", handleInternalRevenuePosting(rt))
	internalMux.HandleFunc("POST /api/internal/v1/training/progress", handleInternalTrainingProgress(rt))
	internalMux.HandleFunc("POST /api/internal/v1/training/certifications", handleInternalCertifications(rt))
	internalMux.HandleFunc("GET /api/internal/v1/training/open-assignments", handleInternalOpenAssignments(rt))
	internalMux.HandleFunc("POST /api/internal/v1/training/import-courses", handleInternalImportCourses(rt))
	internalMux.HandleFunc("POST /api/internal/v1/admin/workspaces", handleInternalAdminWorkspaces(rt))
	internalMux.HandleFunc("POST /api/internal/v1/admin/overview", handleInternalAdminOverview(rt))
	internalMux.HandleFunc("POST /api/internal/v1/admin/sync-profile", handleInternalAdminSyncProfile(rt))
	internalMux.HandleFunc("POST /api/internal/v1/privacy/check", handleInternalPrivacyCheck(rt))
	internalMux.HandleFunc("POST /api/internal/v1/privacy/export", handleInternalPrivacyExport(rt))
	internalMux.HandleFunc("POST /api/internal/v1/privacy/erase", handleInternalPrivacyErase(rt))
	internalMux.HandleFunc("POST /api/internal/v1/mcp/discover", handleInternalMCPDiscover(rt))
	internalMux.HandleFunc("POST /api/internal/v1/mcp/invoke", handleInternalMCPInvoke(rt))
	mountStandaloneHiringAPI(internalMux, rt)
	mux.Handle("/api/internal/v1/", guard(internalMux))
}

func decodeInternalJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	if err := dec.Decode(dst); err != nil {
		httputil.WriteErrForRequest(w, r, http.StatusBadRequest, "invalid_json", "invalid request body")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		httputil.WriteErrForRequest(w, r, http.StatusBadRequest, "invalid_json", "unexpected trailing JSON data")
		return false
	}
	return true
}

func handleInternalWebhook(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID         int64           `json:"id"`
			Topic      string          `json:"topic"`
			ProfileID  string          `json:"profile_id"`
			Payload    json.RawMessage `json:"payload"`
			OccurredAt time.Time       `json:"occurred_at"`
		}
		if !decodeInternalJSON(w, r, 256<<10, &body) {
			return
		}
		eventID := strings.TrimSpace(r.Header.Get("X-Event-ID"))
		if eventID == "" && body.ID > 0 {
			eventID = strconv.FormatInt(body.ID, 10)
		}
		topic := strings.TrimSpace(r.Header.Get("X-Event-Topic"))
		if topic == "" {
			topic = strings.TrimSpace(body.Topic)
		}
		if eventID == "" || topic == "" {
			httputil.WriteErrForRequest(w, r, http.StatusBadRequest, "invalid_event", "event id and topic are required")
			return
		}
		var payloadMap map[string]any
		if len(body.Payload) > 0 {
			if err := json.Unmarshal(body.Payload, &payloadMap); err != nil {
				httputil.WriteErrForRequest(w, r, http.StatusBadRequest, "invalid_json", "invalid event payload")
				return
			}
		}
		dedupInserted := false
		if rt != nil && rt.app != nil && rt.app.DBPool() != nil {
			var inserted string
			err := rt.app.DBPool().QueryRow(tenant.BypassContext(r.Context()),
				`INSERT INTO inbound_webhook_deliveries (event_id, topic)
				 VALUES ($1, $2)
				 ON CONFLICT (event_id) DO NOTHING
				 RETURNING event_id`,
				eventID, topic,
			).Scan(&inserted)
			if errors.Is(err, pgx.ErrNoRows) {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if err != nil {
				httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "webhook dedup failed")
				return
			}
			dedupInserted = inserted != ""
		}
		if rt != nil {
			if err := applyWebhookEvent(r, rt, topic, body.ProfileID, body.OccurredAt, payloadMap); err != nil {
				if dedupInserted && rt.app != nil && rt.app.DBPool() != nil {
					cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(tenant.BypassContext(r.Context())), 5*time.Second)
					defer cancel()
					if _, delErr := rt.app.DBPool().Exec(cleanCtx,
						`DELETE FROM inbound_webhook_deliveries WHERE event_id = $1`, eventID,
					); delErr != nil {
						slog.WarnContext(r.Context(), "failed to roll back webhook dedup row", "event_id", eventID, "error", delErr)
					}
				}
				httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "webhook processing failed")
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func applyWebhookEvent(r *http.Request, rt *Runtime, topic, profileID string, occurredAt time.Time, payload map[string]any) error {
	ctx := r.Context()
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	entityID := stringField(payload, "entity_id")
	rt.PublishExternalEvent(ctx, "pad."+topic, profileID, entityID, payload)
	switch topic {
	case "lesson.completed", "course.started":
		courseID := stringField(payload, "course_id")
		if profileID != "" && courseID != "" {
			if _, err := rt.SyncLearnCourseProgress(ctx, erpcontract.LearnCourseProgress{
				ProfileID: profileID,
				CourseID:  courseID,
				StartedAt: &occurredAt,
			}); err != nil {
				return fmt.Errorf("sync learn course progress (%s): %w", topic, err)
			}
		}
	case "course.completed":
		courseID := stringField(payload, "course_id")
		if profileID != "" && courseID != "" {
			if _, err := rt.SyncLearnCourseProgress(ctx, erpcontract.LearnCourseProgress{
				ProfileID:   profileID,
				CourseID:    courseID,
				CompletedAt: &occurredAt,
			}); err != nil {
				return fmt.Errorf("sync learn course completion: %w", err)
			}
		}
	case "credential.issued":
		if strings.EqualFold(stringField(payload, "subject_kind"), "course") && profileID != "" {
			status := stringField(payload, "status")
			if status == "" {
				if boolField(payload, "revoked") {
					status = "revoked"
				} else {
					status = "active"
				}
			}
			if _, err := rt.SyncEmployeeCertification(ctx, erpcontract.EmployeeCertificationSync{
				ProfileID:         profileID,
				CredentialID:      stringField(payload, "credential_id"),
				CertificationSlug: stringField(payload, "subject_id"),
				Title:             stringField(payload, "title"),
				Issuer:            stringField(payload, "issuer"),
				VerificationCode:  stringField(payload, "verification_code"),
				IssuedAt:          occurredAt,
				Status:            status,
			}); err != nil {
				return fmt.Errorf("sync employee certification: %w", err)
			}
		}
	}
	return nil
}

func stringField(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return strings.TrimSpace(v)
}

func boolField(m map[string]any, key string) bool {
	v, _ := m[key].(bool)
	return v
}

func handleInternalPeoplePresence(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email string `json:"email"`
		}
		if !decodeInternalJSON(w, r, 16<<10, &req) {
			return
		}
		out, err := rt.WorkspacePresenceForEmail(r.Context(), req.Email)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "workspace presence failed")
			return
		}
		if out == nil {
			out = []erpcontract.PersonWorkspace{}
		}
		httputil.WriteJSON(w, http.StatusOK, out)
	}
}

func handleInternalPeopleAccounts(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Refs []erpcontract.PersonRef `json:"refs"`
		}
		if !decodeInternalJSON(w, r, 128<<10, &req) {
			return
		}
		out, err := rt.AccountsForPeople(r.Context(), req.Refs)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "accounts lookup failed")
			return
		}
		if out == nil {
			out = map[string][]erpcontract.PersonAccount{}
		}
		httputil.WriteJSON(w, http.StatusOK, out)
	}
}

func handleInternalSearch(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ProfileID     string `json:"profile_id"`
			VerifiedEmail string `json:"verified_email"`
			TenantID      string `json:"tenant_id"`
			Query         string `json:"query"`
			Limit         int    `json:"limit"`
		}
		if !decodeInternalJSON(w, r, 32<<10, &req) {
			return
		}
		hits, err := rt.SearchWorkspaceEntities(r.Context(), req.ProfileID, req.VerifiedEmail, req.TenantID, req.Query, req.Limit)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "erp search failed")
			return
		}
		if hits == nil {
			hits = []erpcontract.ERPSearchHit{}
		}
		httputil.WriteJSON(w, http.StatusOK, hits)
	}
}

func handleInternalRevenuePosting(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var ev erpcontract.PlatformRevenueEvent
		if !decodeInternalJSON(w, r, 32<<10, &ev) {
			return
		}
		posting, err := rt.PostPlatformRevenue(r.Context(), ev)
		if err != nil {
			switch {
			case errors.Is(err, erpcontract.ErrPlatformRevenueUnavailable):
				httputil.WriteErrForRequest(w, r, http.StatusServiceUnavailable, "revenue_unavailable", err.Error())
			case errors.Is(err, erpcontract.ErrPlatformChargeNotPosted):
				httputil.WriteErrForRequest(w, r, http.StatusPreconditionFailed, "charge_not_posted", err.Error())
			default:
				httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "revenue posting failed")
			}
			return
		}
		httputil.WriteJSON(w, http.StatusOK, posting)
	}
}

func handleInternalTrainingProgress(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var progress erpcontract.LearnCourseProgress
		if !decodeInternalJSON(w, r, 16<<10, &progress) {
			return
		}
		res, err := rt.SyncLearnCourseProgress(r.Context(), progress)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "training sync failed")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, res)
	}
}

func handleInternalCertifications(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var cert erpcontract.EmployeeCertificationSync
		if !decodeInternalJSON(w, r, 32<<10, &cert) {
			return
		}
		count, err := rt.SyncEmployeeCertification(r.Context(), cert)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "certification sync failed")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, struct {
			Count int `json:"count"`
		}{Count: count})
	}
}

func handleInternalOpenAssignments(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(strings.TrimSpace(q.Get("limit")))
		if limit <= 0 {
			limit = 100
		}
		after := erpcontract.LearnAssignment{
			ProfileID: strings.TrimSpace(q.Get("after_profile_id")),
			CourseID:  strings.TrimSpace(q.Get("after_course_id")),
		}
		items, err := rt.OpenLearnAssignments(r.Context(), after, limit)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "list open assignments failed")
			return
		}
		if items == nil {
			items = []erpcontract.LearnAssignment{}
		}
		httputil.WriteJSON(w, http.StatusOK, items)
	}
}

func handleInternalImportCourses(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req erpcontract.ImportLearnCoursesRequest
		if !decodeInternalJSON(w, r, 128<<10, &req) {
			return
		}
		res, err := rt.ImportLearnCourses(r.Context(), req)
		if err != nil {
			var ce *erpcontract.ClientError
			if errors.As(err, &ce) && ce.Status >= 400 && ce.Status < 500 {
				httputil.WriteErrForRequest(w, r, ce.Status, httputil.DefaultCodeForStatus(ce.Status), ce.Message)
				return
			}
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "import courses failed")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, res)
	}
}

func handleInternalAdminWorkspaces(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ProfileID     string `json:"profile_id"`
			VerifiedEmail string `json:"verified_email"`
		}
		if !decodeInternalJSON(w, r, 16<<10, &req) {
			return
		}
		list, err := rt.ListWorkspacesForProfile(r.Context(), req.ProfileID, req.VerifiedEmail)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "admin workspaces failed")
			return
		}
		if list == nil {
			list = []erpcontract.WorkspaceSummary{}
		}
		httputil.WriteJSON(w, http.StatusOK, list)
	}
}

func handleInternalAdminOverview(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Limit int `json:"limit"`
		}
		if !decodeInternalJSON(w, r, 8<<10, &req) {
			return
		}
		list, err := rt.ListAllTenants(r.Context(), req.Limit)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "admin overview failed")
			return
		}
		if list == nil {
			list = []erpcontract.TenantOverview{}
		}
		httputil.WriteJSON(w, http.StatusOK, list)
	}
}

func handleInternalAdminSyncProfile(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ProfileID   string `json:"profile_id"`
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
		}
		if !decodeInternalJSON(w, r, 16<<10, &req) {
			return
		}
		rt.SyncPadProfile(r.Context(), req.ProfileID, req.Email, req.DisplayName)
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleInternalPrivacyCheck(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ProfileID string `json:"profile_id"`
			Email     string `json:"email"`
		}
		if !decodeInternalJSON(w, r, 16<<10, &req) {
			return
		}
		blocking, err := rt.WorkspacesLeftWithoutAdmin(r.Context(), req.ProfileID, req.Email)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "privacy check failed")
			return
		}
		if blocking == nil {
			blocking = []string{}
		}
		httputil.WriteJSON(w, http.StatusOK, erphttpport.PrivacyCheckResult{BlockingWorkspaces: blocking})
	}
}

func handleInternalPrivacyExport(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ProfileID string `json:"profile_id"`
			Email     string `json:"email"`
		}
		if !decodeInternalJSON(w, r, 16<<10, &req) {
			return
		}
		workspaces, err := rt.ListWorkspacesForProfile(r.Context(), req.ProfileID, req.Email)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "privacy export failed")
			return
		}
		if workspaces == nil {
			workspaces = []erpcontract.WorkspaceSummary{}
		}
		httputil.WriteJSON(w, http.StatusOK, erphttpport.PrivacyExportResult{Workspaces: workspaces})
	}
}

func handleInternalPrivacyErase(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ProfileID string `json:"profile_id"`
			Email     string `json:"email"`
		}
		if !decodeInternalJSON(w, r, 16<<10, &req) {
			return
		}
		if err := rt.DetachPadProfile(r.Context(), req.ProfileID, req.Email); err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "privacy erase failed")
			return
		}
		if rt != nil && rt.app != nil && rt.app.DBPool() != nil && strings.TrimSpace(req.ProfileID) != "" {
			if _, err := rt.app.DBPool().Exec(
				tenant.BypassContext(r.Context()),
				`DELETE FROM extension_storage WHERE account_id = $1::text`,
				strings.TrimSpace(req.ProfileID),
			); err != nil {
				httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "privacy storage erase failed")
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleInternalMCPDiscover(_ *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ProfileID     string `json:"profile_id"`
			VerifiedEmail string `json:"verified_email"`
		}
		if !decodeInternalJSON(w, r, 16<<10, &req) {
			return
		}
		if strings.TrimSpace(req.ProfileID) == "" || strings.TrimSpace(req.VerifiedEmail) == "" {
			httputil.WriteJSON(w, http.StatusOK, erphttpport.MCPContribution{})
			return
		}
		tools := []mcp.RemoteTool{
			erpMCPTool(
				"list_erp_workspaces",
				"List ERP workspaces",
				"Find workspaces available to your verified account and the tenant IDs required by search_erp.",
				mcp.Input(mcp.Fields{}),
			),
			erpMCPTool(
				"search_erp",
				"Search ERP records",
				"Find records visible to your company roles in one workspace, including customers, products, orders, invoices and documents.",
				mcp.Input(mcp.Fields{
					"tenantId": mcp.Text("Workspace UUID.", 36),
					"query":    mcp.Text("Search query.", 120),
					"limit":    mcp.Integer(1, 25),
				}, "tenantId", "query"),
			),
		}
		httputil.WriteJSON(w, http.StatusOK, erphttpport.MCPContribution{Tools: tools})
	}
}

func erpMCPTool(name, title, desc string, schema mcp.Schema) mcp.RemoteTool {
	raw, _ := json.Marshal(schema)
	return mcp.RemoteTool{
		Name:        name,
		Title:       title,
		Description: desc,
		InputSchema: raw,
		Annotations: mcp.ReadOnly(),
	}
}

func handleInternalMCPInvoke(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Op            string         `json:"op"`
			ProfileID     string         `json:"profile_id"`
			VerifiedEmail string         `json:"verified_email"`
			Name          string         `json:"name"`
			Arguments     map[string]any `json:"arguments"`
		}
		if !decodeInternalJSON(w, r, 64<<10, &req) {
			return
		}
		if strings.TrimSpace(req.ProfileID) == "" || strings.TrimSpace(req.VerifiedEmail) == "" {
			httputil.WriteJSON(w, http.StatusOK, mcpErrorResult("Sign in with a verified email to access ERP workspaces."))
			return
		}
		switch req.Name {
		case "list_erp_workspaces":
			list, err := rt.ListWorkspacesForProfile(r.Context(), req.ProfileID, req.VerifiedEmail)
			if err != nil {
				httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "list_erp_workspaces failed")
				return
			}
			httputil.WriteJSON(w, http.StatusOK, mcpJSONResult(map[string]any{"workspaces": list}))
		case "search_erp":
			tenantID, _ := req.Arguments["tenantId"].(string)
			query, _ := req.Arguments["query"].(string)
			limit := 12
			if n, ok := req.Arguments["limit"].(float64); ok && n > 0 {
				limit = int(n)
			}
			hits, err := rt.SearchWorkspaceEntities(r.Context(), req.ProfileID, req.VerifiedEmail, tenantID, query, limit)
			if err != nil {
				httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "search_erp failed")
				return
			}
			httputil.WriteJSON(w, http.StatusOK, mcpJSONResult(map[string]any{"results": hits}))
		default:
			httputil.WriteJSON(w, http.StatusOK, mcpErrorResult("Unknown ERP MCP tool: "+req.Name))
		}
	}
}

func mcpJSONResult(v any) mcp.CallResult {
	raw, _ := json.Marshal(v)
	return mcp.CallResult{
		Content:           []mcp.ContentBlock{{Type: "text", Text: string(raw)}},
		StructuredContent: raw,
	}
}

func mcpErrorResult(msg string) mcp.CallResult {
	return mcp.CallResult{
		Content: []mcp.ContentBlock{{Type: "text", Text: msg}},
		IsError: true,
	}
}
