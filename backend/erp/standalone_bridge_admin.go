package erp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	"github.com/LinearBits/linear-bits/shared/httputil"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (b *standaloneBridge) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	id, ok := b.authenticateIdentity(w, r)
	if !ok {
		return
	}
	if id.IsAnonymous || id.IsSuspended || id.IsImpersonating || (!id.IsPlatformOwner && !id.CanViewERPPlatform) {
		httputil.WriteErr(w, http.StatusForbidden, "ERP platform console access required")
		return
	}
	tenants, err := b.rt.ListAllTenants(r.Context(), 100)
	if err != nil {
		slog.WarnContext(r.Context(), "erp standalone admin overview failed", "error", err)
		tenants = []erpcontract.TenantOverview{}
	}
	var sys, pers, org int
	total := len(tenants)
	for _, t := range tenants {
		switch t.TenantType {
		case "system":
			sys++
		case "personal":
			pers++
		default:
			org++
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"mounted":             true,
		"enabled":             b.erpFlagOn(r.Context()),
		"selfServeWorkspaces": b.selfServeFlagOn(r.Context()),
		"canManage":           id.IsPlatformOwner || id.CanManageERPPlatform,
		"isPlatformOwner":     id.IsPlatformOwner,
		"runtime":             b.rt.Status(r.Context()),
		"tenants":             tenants,
		"tenantSummary": map[string]int{
			"total":        total,
			"system":       sys,
			"personal":     pers,
			"organization": org,
		},
	})
}

func (b *standaloneBridge) handleAdminUserWorkspaces(w http.ResponseWriter, r *http.Request) {
	if !b.requireEnabled(w, r) {
		return
	}
	id, ok := b.authenticateIdentity(w, r)
	if !ok {
		return
	}
	if id.IsAnonymous || id.IsSuspended || id.IsImpersonating || (!id.IsPlatformOwner && !id.CanViewERPPlatform) {
		httputil.WriteErr(w, http.StatusForbidden, "user or ERP platform console access required")
		return
	}
	profileID := strings.TrimSpace(r.PathValue("profileId"))
	if _, err := uuid.Parse(profileID); err != nil {
		httputil.WriteErr(w, http.StatusBadRequest, "invalid profile id")
		return
	}
	email, _ := b.lookupLinkedEmail(r.Context(), profileID)
	var list []erpcontract.WorkspaceSummary
	var pending []erpcontract.WorkspaceInvitation
	if email != "" {
		list, _ = b.rt.ListWorkspacesForProfile(r.Context(), profileID, email)
		pending, _ = b.rt.ListInvitationsForEmail(r.Context(), email)
	}
	type wsOut struct {
		TenantID   string              `json:"tenantId"`
		TenantName string              `json:"tenantName"`
		Role       string              `json:"role"`
		Companies  []map[string]string `json:"companies"`
		LinkSource string              `json:"linkSource"`
	}
	workspaces := make([]wsOut, 0, len(list))
	for _, ws := range list {
		comps := make([]map[string]string, 0, len(ws.Companies))
		for _, c := range ws.Companies {
			comps = append(comps, map[string]string{"id": c.ID, "name": c.Name})
		}
		src := "email_match"
		if ws.ProfileLinked {
			src = "profile_link"
		}
		workspaces = append(workspaces, wsOut{
			TenantID:   ws.TenantID,
			TenantName: ws.TenantName,
			Role:       ws.Role,
			Companies:  comps,
			LinkSource: src,
		})
	}
	invs := make([]map[string]any, 0, len(pending))
	for _, p := range pending {
		invs = append(invs, map[string]any{
			"id":          p.InvitationID,
			"tenantName":  p.TenantName,
			"companyName": p.CompanyName,
			"role":        p.Role,
			"expiresAt":   p.ExpiresAt,
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"workspaces":         workspaces,
		"pendingInvitations": invs,
		"emailVerified":      email != "",
	})
}

func (b *standaloneBridge) lookupLinkedEmail(ctx context.Context, profileID string) (string, error) {
	if b.rt == nil || b.rt.app == nil || b.rt.app.DBPool() == nil {
		return "", nil
	}
	var email string
	err := b.rt.app.DBPool().QueryRow(
		tenant.BypassContext(ctx),
		`SELECT COALESCE(email, '') FROM workspace_members WHERE user_id = $1::uuid AND deleted_at IS NULL ORDER BY created_at ASC LIMIT 1`,
		profileID,
	).Scan(&email)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(email), nil
}

func (b *standaloneBridge) handleImportLearnCourses(w http.ResponseWriter, r *http.Request) {
	if !b.requireEnabled(w, r) {
		return
	}
	id, ok := b.requireVerifiedMember(w, r)
	if !ok {
		return
	}
	var req struct {
		TenantID  string   `json:"tenantId"`
		CompanyID string   `json:"companyId"`
		CourseIDs []string `json:"courseIds"`
	}
	if !decodeInternalJSON(w, r, 32<<10, &req) {
		return
	}
	if strings.TrimSpace(req.TenantID) == "" || strings.TrimSpace(req.CompanyID) == "" || len(req.CourseIDs) == 0 {
		httputil.WriteErr(w, http.StatusBadRequest, "tenantId, companyId and courseIds are required")
		return
	}
	if b.ports == nil || b.ports.Client == nil {
		httputil.WriteErr(w, http.StatusServiceUnavailable, "Linear Learn catalog unavailable")
		return
	}
	catalog, err := b.ports.Client.ListLearnCatalogCourses(r.Context(), req.CourseIDs)
	if err != nil {
		httputil.LogAndWriteErrForRequest(w, r, err, http.StatusBadGateway, "failed to read Linear Learn catalog")
		return
	}
	byID := make(map[string]erpcontract.LearnCatalogCourse, len(catalog))
	for _, c := range catalog {
		byID[c.ID] = c
	}
	courses := make([]erpcontract.LearnCatalogCourse, 0, len(req.CourseIDs))
	missing := make([]string, 0)
	for _, cid := range req.CourseIDs {
		cid = strings.TrimSpace(cid)
		if c, ok := byID[cid]; ok {
			courses = append(courses, c)
		} else if cid != "" {
			missing = append(missing, cid)
		}
	}
	if len(courses) == 0 {
		httputil.WriteErr(w, http.StatusNotFound, "no such Linear Learn course")
		return
	}
	ctx := erpcontract.WithSignIn(r.Context(), erpcontract.SignIn{Method: id.SignInMethod, At: id.SignedInAt})
	res, err := b.rt.ImportLearnCourses(ctx, erpcontract.ImportLearnCoursesRequest{
		ProfileID: id.ProfileID,
		Email:     id.Email,
		TenantID:  req.TenantID,
		CompanyID: req.CompanyID,
		Courses:   courses,
	})
	if err != nil {
		writeBridgeClientErr(w, r, err, "failed to import Linear Learn courses")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"courses": res.Courses,
		"missing": missing,
	})
}

func (b *standaloneBridge) handleListCertifications(w http.ResponseWriter, r *http.Request) {
	if !b.requireEnabled(w, r) {
		return
	}
	id, ok := b.requireVerifiedMember(w, r)
	if !ok {
		return
	}
	if id.IsImpersonating {
		httputil.WriteErr(w, http.StatusForbidden, "certifications cannot be viewed while impersonating")
		return
	}
	tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
	employeeID := strings.TrimSpace(r.URL.Query().Get("employee_id"))
	var (
		rows []erpcontract.EmployeeCertificationRecord
		err  error
	)
	if tenantID == "" {
		rows, err = b.rt.ListEmployeeCertificationsForProfile(r.Context(), id.ProfileID)
	} else {
		if _, parseErr := uuid.Parse(tenantID); parseErr != nil {
			httputil.WriteErr(w, http.StatusBadRequest, "invalid tenant_id")
			return
		}
		ctx := erpcontract.WithSignIn(r.Context(), erpcontract.SignIn{Method: id.SignInMethod, At: id.SignedInAt})
		rows, err = b.rt.listAuthorizedWorkspaceEmployeeCertifications(ctx, id.ProfileID, id.Email, tenantID, employeeID)
	}
	if err != nil {
		writeBridgeClientErr(w, r, err, "failed to load certifications")
		return
	}
	if rows == nil {
		rows = []erpcontract.EmployeeCertificationRecord{}
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"certifications": rows})
}

func writeBridgeClientErr(w http.ResponseWriter, r *http.Request, err error, fallback string) {
	var ce *erpcontract.ClientError
	if errors.As(err, &ce) && ce.Status >= 400 && ce.Status < 500 {
		httputil.WriteErrForRequest(w, r, ce.Status, httputil.DefaultCodeForStatus(ce.Status), ce.Message)
		return
	}
	httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, fallback)
}

func writeBridgeTokenErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, erpcontract.ErrInvitationExpired):
		httputil.WriteErr(w, http.StatusGone, "expired")
	case errors.Is(err, erpcontract.ErrInvitationEmailMismatch):
		httputil.WriteErr(w, http.StatusForbidden, "email_mismatch")
	case errors.Is(err, erpcontract.ErrInvitationAccepted):
		httputil.WriteErr(w, http.StatusConflict, "already_accepted")
	default:
		httputil.WriteErr(w, http.StatusNotFound, "not_found")
	}
}
