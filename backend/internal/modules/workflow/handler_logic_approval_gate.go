package workflow

import (
	"context"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// logicApprovalGateBody is the tenant's logic approval gate: with it on, a
// published logic change waits for a second approver before it runs.
// CanChange (answers only) says whether the caller may switch it.
type logicApprovalGateBody struct {
	Enabled   *bool `json:"enabled"`
	CanChange bool  `json:"canChange"`
	// CanChangeTenantDefaults (answers only) says whether the caller may pin
	// a rule as the workspace's default or remove such a default: a tenant
	// administrator who may edit rules (mayWriteTenantTemplates).
	CanChangeTenantDefaults bool `json:"canChangeTenantDefaults"`
}

// errLogicApprovalGateTenantAdminOnly refuses a company-level administrator.
var errLogicApprovalGateTenantAdminOnly = apperr.Forbidden(
	"Only a tenant administrator can change this: it applies to every company.",
)

// mayChangeLogicApprovalGate is who may turn the gate on or off. The setting
// is the tenant's, so it applies to every company of the tenant: it takes a
// tenant administrator (or a platform operator) who may approve logic
// changes. A company administrator, who may approve within one company, may not.
func mayChangeLogicApprovalGate(ctx context.Context) error {
	if err := checkLogicApprove(ctx); err != nil {
		return err
	}
	if !tenant.IsTenantAdminRole(tenant.FromContext(ctx).Role) {
		return errLogicApprovalGateTenantAdminOnly
	}
	return nil
}

// GetLogicApprovalGate handles GET /tenants/{tenantId}/logic/approval-gate.
func (h *Handler) GetLogicApprovalGate(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "get_logic_approval_gate")
	if err := verifyTenant(r); err != nil {
		respondAPIError(w, r, err)
		return
	}
	if err := checkLogicView(r.Context()); err != nil {
		respondAPIError(w, r, err)
		return
	}
	enabled, err := h.svc().LogicApprovalGate(r.Context())
	if err != nil {
		respondAPIError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, logicApprovalGateBody{
		Enabled:                 &enabled,
		CanChange:               mayChangeLogicApprovalGate(r.Context()) == nil,
		CanChangeTenantDefaults: mayWriteTenantTemplates(r.Context()) == nil,
	})
}

// SetLogicApprovalGate handles PUT /tenants/{tenantId}/logic/approval-gate.
// Only a tenant administrator who may approve logic revisions decides whether
// they are needed (mayChangeLogicApprovalGate).
func (h *Handler) SetLogicApprovalGate(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "set_logic_approval_gate")
	if err := verifyTenant(r); err != nil {
		respondAPIError(w, r, err)
		return
	}
	if err := mayChangeLogicApprovalGate(r.Context()); err != nil {
		respondAPIError(w, r, err)
		return
	}
	var body logicApprovalGateBody
	if err := platformhttp.DecodeJSON(r, &body); err != nil || body.Enabled == nil {
		respondAPIError(w, r, apperr.Validation("enabled is required"))
		return
	}
	if err := h.svc().SetLogicApprovalGate(r.Context(), *body.Enabled); err != nil {
		respondAPIError(w, r, err)
		return
	}
	body.CanChange = true
	body.CanChangeTenantDefaults = mayWriteTenantTemplates(r.Context()) == nil
	platformhttp.RespondJSON(w, http.StatusOK, body)
}
