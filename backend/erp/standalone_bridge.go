package erp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	"github.com/LinearBits/linear-bits/shared/httputil"
)

func mountStandaloneBridgeRoutes(mux *http.ServeMux, rt *Runtime, ports *StandalonePorts) {
	if mux == nil || rt == nil {
		return
	}
	b := &standaloneBridge{rt: rt, ports: ports}
	mux.HandleFunc("GET /api/erp/status", b.handleStatus)
	mux.HandleFunc("GET /api/erp/host-context", b.handleHostContext)
	mux.HandleFunc("GET /api/erp/workspaces", b.handleListWorkspaces)
	mux.HandleFunc("POST /api/erp/workspaces", b.handleProvisionWorkspace)
	mux.HandleFunc("POST /api/erp/workspaces/restore", b.handleRestoreWorkspace)
	mux.HandleFunc("POST /api/erp/invitations/accept", b.handleAcceptInvitation)
	mux.HandleFunc("GET /api/erp/invitations/by-token", b.handleInvitationByToken)
	mux.HandleFunc("POST /api/erp/invitations/accept-token", b.handleAcceptInvitationToken)
	mux.HandleFunc("GET /api/erp/admin/overview", b.handleAdminOverview)
	mux.HandleFunc("GET /api/erp/admin/users/{profileId}/workspaces", b.handleAdminUserWorkspaces)
	mux.HandleFunc("POST /api/erp/training/learn-courses", b.handleImportLearnCourses)
	mux.HandleFunc("GET /api/erp/certifications", b.handleListCertifications)
}

type standaloneBridge struct {
	rt    *Runtime
	ports *StandalonePorts
}

func (b *standaloneBridge) erpFlagOn(ctx context.Context) bool {
	return b.ports.FeatureEnabled(ctx, "erp")
}

func (b *standaloneBridge) selfServeFlagOn(ctx context.Context) bool {
	return b.ports.FeatureEnabled(ctx, "erp_self_serve_workspaces")
}

func writeStandaloneERPDisabled(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	httputil.WriteErr(w, http.StatusServiceUnavailable, "feature temporarily unavailable")
}

func (b *standaloneBridge) requireEnabled(w http.ResponseWriter, r *http.Request) bool {
	if !b.erpFlagOn(r.Context()) {
		writeStandaloneERPDisabled(w)
		return false
	}
	return true
}

func (b *standaloneBridge) authenticateIdentity(w http.ResponseWriter, r *http.Request) (*erpcontract.PadIdentity, bool) {
	if b.ports == nil {
		httputil.WriteErr(w, http.StatusUnauthorized, "authentication required")
		return nil, false
	}
	id, status, msg := b.ports.SessionResolver()(r.Context(), r)
	if status != 0 || id == nil {
		if status == 0 {
			status = http.StatusUnauthorized
		}
		if msg == "" {
			msg = "authentication required"
		}
		httputil.WriteErr(w, status, msg)
		return nil, false
	}
	return id, true
}

func (b *standaloneBridge) requireVerifiedMember(w http.ResponseWriter, r *http.Request) (*erpcontract.PadIdentity, bool) {
	id, ok := b.authenticateIdentity(w, r)
	if !ok {
		return nil, false
	}
	if denied := id.AccessError(); denied != nil {
		httputil.WriteErr(w, denied.Status, denied.Message)
		return nil, false
	}
	return id, true
}

func (b *standaloneBridge) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"mounted":             true,
		"enabled":             b.erpFlagOn(r.Context()),
		"selfServeWorkspaces": b.selfServeFlagOn(r.Context()),
		"moduleCount":         len(b.rt.Modules()),
	})
}

func (b *standaloneBridge) handleHostContext(w http.ResponseWriter, r *http.Request) {
	rawHost := strings.TrimSpace(r.URL.Query().Get("host"))
	if rawHost == "" {
		rawHost = strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	}
	if rawHost == "" {
		rawHost = strings.TrimSpace(r.Host)
	}
	info, err := b.rt.ResolveWorkspaceHost(r.Context(), rawHost)
	if err != nil {
		httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "failed to resolve ERP host")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, info)
}

func (b *standaloneBridge) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	if !b.requireEnabled(w, r) {
		return
	}
	id, ok := b.requireVerifiedMember(w, r)
	if !ok {
		return
	}
	workspaces, err := b.rt.ListWorkspacesForProfile(r.Context(), id.ProfileID, id.Email)
	if err != nil {
		httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "failed to load ERP workspaces")
		return
	}
	if !id.IsImpersonating && id.HasPlatformAccess() {
		if platformWS, pwErr := b.rt.EnsurePlatformWorkspace(r.Context(), id); pwErr == nil && platformWS != nil {
			filtered := make([]erpcontract.WorkspaceSummary, 0, len(workspaces)+1)
			filtered = append(filtered, *platformWS)
			for _, ws := range workspaces {
				if ws.TenantID != platformWS.TenantID {
					filtered = append(filtered, ws)
				}
			}
			workspaces = filtered
		}
	}
	type wsDTO struct {
		erpcontract.WorkspaceSummary
		LinkSource string `json:"linkSource,omitempty"`
	}
	joined := make(map[string]struct{}, len(workspaces))
	out := make([]wsDTO, 0, len(workspaces))
	for _, ws := range workspaces {
		src := "email_match"
		if ws.ProfileLinked {
			src = "profile_link"
		}
		out = append(out, wsDTO{WorkspaceSummary: ws, LinkSource: src})
		for _, c := range ws.Companies {
			joined[ws.TenantID+"/"+c.ID] = struct{}{}
		}
	}
	invitations := []erpcontract.WorkspaceInvitation{}
	if pending, invErr := b.rt.ListInvitationsForEmail(r.Context(), id.Email); invErr == nil {
		for _, inv := range pending {
			if _, ok := joined[inv.TenantID+"/"+inv.CompanyID]; !ok {
				invitations = append(invitations, inv)
			}
		}
	}
	var deleted []erpcontract.DeletedWorkspace
	if !id.IsImpersonating {
		deleted, _ = b.rt.DeletedWorkspacesForProfile(r.Context(), id.ProfileID, id.Email)
	}
	canCreate := false
	var quota erpcontract.WorkspaceCreationQuota
	if id.IsPlatformOwner || b.selfServeFlagOn(r.Context()) {
		if !id.IsImpersonating {
			quota, err = b.rt.WorkspaceCreationQuotaForIdentity(r.Context(), id)
			if err == nil {
				canCreate = quota.CanCreate
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"workspaces":             out,
		"invitations":            invitations,
		"deletedWorkspaces":      deleted,
		"canCreateWorkspace":     canCreate,
		"ownedWorkspaceCount":    quota.Owned,
		"maxOwnedWorkspaces":     quota.Limit,
		"baseDomain":             b.rt.appBaseDomain,
		"canLaunchPlatformAdmin": id.IsPlatformOwner || id.CanViewERPPlatform,
		"canManagePlatformAdmin": id.IsPlatformOwner || id.CanManageERPPlatform,
		"moduleCount":            len(b.rt.Modules()),
	})
}

func (b *standaloneBridge) handleProvisionWorkspace(w http.ResponseWriter, r *http.Request) {
	if !b.requireEnabled(w, r) {
		return
	}
	id, ok := b.requireVerifiedMember(w, r)
	if !ok {
		return
	}
	if !id.IsPlatformOwner && !b.selfServeFlagOn(r.Context()) {
		httputil.WriteErr(w, http.StatusForbidden, "workspace creation is currently disabled")
		return
	}
	if id.IsImpersonating {
		httputil.WriteErr(w, http.StatusForbidden, "workspace creation is unavailable while impersonating")
		return
	}
	var req erpcontract.ProvisionWorkspaceRequest
	if !decodeInternalJSON(w, r, 32<<10, &req) {
		return
	}
	req.ProfileID = id.ProfileID
	req.Email = id.Email
	req.DisplayName = id.DisplayName
	req.IsPlatformOwner = id.IsPlatformOwner
	res, err := b.rt.ProvisionWorkspaceForPadUser(r.Context(), req)
	if err != nil {
		writeBridgeClientErr(w, r, err, "failed to provision ERP workspace")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusCreated, map[string]any{"workspace": res})
}

func (b *standaloneBridge) handleRestoreWorkspace(w http.ResponseWriter, r *http.Request) {
	if !b.requireEnabled(w, r) {
		return
	}
	id, ok := b.requireVerifiedMember(w, r)
	if !ok {
		return
	}
	if id.IsImpersonating {
		httputil.WriteErr(w, http.StatusForbidden, "only the workspace owner can restore the workspace")
		return
	}
	var req struct {
		TenantID string `json:"tenantId"`
	}
	if !decodeInternalJSON(w, r, 4<<10, &req) {
		return
	}
	restored, err := b.rt.RestoreWorkspaceForProfile(r.Context(), id.ProfileID, id.Email, strings.TrimSpace(req.TenantID))
	if err != nil {
		if errors.Is(err, erpcontract.ErrDeletedWorkspaceNotFound) {
			httputil.WriteErr(w, http.StatusNotFound, "this workspace can no longer be restored")
			return
		}
		writeBridgeClientErr(w, r, err, "failed to restore ERP workspace")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, restored)
}

func (b *standaloneBridge) handleAcceptInvitation(w http.ResponseWriter, r *http.Request) {
	if !b.requireEnabled(w, r) {
		return
	}
	id, ok := b.requireVerifiedMember(w, r)
	if !ok {
		return
	}
	var req struct {
		InvitationID string `json:"invitationId"`
	}
	if !decodeInternalJSON(w, r, 4<<10, &req) {
		return
	}
	if strings.TrimSpace(req.InvitationID) == "" {
		httputil.WriteErr(w, http.StatusBadRequest, "invitationId is required")
		return
	}
	res, err := b.rt.AcceptInvitationForEmail(r.Context(), erpcontract.AcceptInvitationRequest{
		ProfileID:    id.ProfileID,
		Email:        id.Email,
		DisplayName:  id.DisplayName,
		InvitationID: strings.TrimSpace(req.InvitationID),
	})
	if err != nil {
		if errors.Is(err, erpcontract.ErrInvitationNotFound) {
			httputil.WriteErr(w, http.StatusNotFound, "this invitation is no longer valid")
			return
		}
		writeBridgeClientErr(w, r, err, "failed to accept ERP invitation")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, map[string]string{
		"tenantId":  res.TenantID,
		"companyId": res.CompanyID,
	})
}

func (b *standaloneBridge) handleInvitationByToken(w http.ResponseWriter, r *http.Request) {
	if !b.requireEnabled(w, r) {
		return
	}
	id, ok := b.requireVerifiedMember(w, r)
	if !ok {
		return
	}
	tok := strings.TrimSpace(r.URL.Query().Get("token"))
	if tok == "" || len(tok) > 512 {
		httputil.WriteErr(w, http.StatusBadRequest, "token is required")
		return
	}
	inv, err := b.rt.InvitationForToken(r.Context(), tok, id.Email)
	if err != nil {
		writeBridgeTokenErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"tenantName":   inv.TenantName,
		"companyName":  inv.CompanyName,
		"invitedEmail": inv.InvitedEmail,
		"emailMatches": inv.EmailMatches,
		"status":       inv.Status,
		"role":         inv.Role,
		"expiresAt":    inv.ExpiresAt,
	})
}

func (b *standaloneBridge) handleAcceptInvitationToken(w http.ResponseWriter, r *http.Request) {
	if !b.requireEnabled(w, r) {
		return
	}
	id, ok := b.requireVerifiedMember(w, r)
	if !ok {
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if !decodeInternalJSON(w, r, 4<<10, &req) {
		return
	}
	tok := strings.TrimSpace(req.Token)
	if tok == "" || len(tok) > 512 {
		httputil.WriteErr(w, http.StatusBadRequest, "token is required")
		return
	}
	res, err := b.rt.AcceptInvitationByTokenForEmail(r.Context(), erpcontract.AcceptInvitationByTokenRequest{
		ProfileID:   id.ProfileID,
		Email:       id.Email,
		DisplayName: id.DisplayName,
		Token:       tok,
	})
	if err != nil {
		writeBridgeTokenErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, map[string]string{
		"tenantId":  res.TenantID,
		"companyId": res.CompanyID,
	})
}
