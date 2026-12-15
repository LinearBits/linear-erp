package core

import (
	"net/http"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// PreviewExpression handles POST /{tenantId}/expression/preview.
func (h *HTTP) PreviewExpression(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "expression_preview")
	if !h.allowWorkflow(w, r, plugincaps.ActionView) {
		return
	}
	var req wftypes.ExpressionPreviewRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	if req.Expression == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("expression is required"))
		return
	}
	if len(req.Expression) > 8192 {
		platformhttp.RespondError(w, r, apperr.BadRequest("expression too long (max 8192 bytes)"))
		return
	}
	resp, err := h.deps.Svc.PreviewExpression(r.Context(), req)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

// ListExpressionFunctions handles GET /{tenantId}/expression/functions.
func (h *HTTP) ListExpressionFunctions(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "expression_functions")
	if !h.allowWorkflow(w, r, plugincaps.ActionView) {
		return
	}
	catalog := expressions.FunctionCatalog()
	vars := expressions.ContextVariables()
	resp := wftypes.ListExpressionFunctionsResponse{
		Functions: make([]wftypes.ExpressionFunctionInfo, 0, len(catalog)),
		Variables: make([]wftypes.ExpressionVariableInfo, 0, len(vars)),
	}
	for _, fn := range catalog {
		resp.Functions = append(resp.Functions, wftypes.ExpressionFunctionInfo{
			Name:        fn.Name,
			Category:    fn.Category,
			Signature:   fn.Signature,
			Description: fn.Description,
			Example:     fn.Example,
		})
	}
	for _, v := range vars {
		resp.Variables = append(resp.Variables, wftypes.ExpressionVariableInfo{
			Name:        v.Name,
			Description: v.Description,
			Example:     v.Example,
		})
	}
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

// ExecuteNode handles POST /{tenantId}/workflows/execute-node.
// Playground path: run a node payload without a saved workflow graph.
// For NDV execute-step on a persisted workflow, prefer POST /workflows/{id}/run-node.
func (h *HTTP) ExecuteNode(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "execute_node")
	if !h.allowWorkflow(w, r, plugincaps.ActionManage) {
		return
	}
	var req wftypes.ExecuteNodeRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	if req.Node.ID == "" || req.Node.Type == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("node.id and node.type are required"))
		return
	}
	ne, err := h.deps.Svc.ExecuteNode(r.Context(), req)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, ne)
}
