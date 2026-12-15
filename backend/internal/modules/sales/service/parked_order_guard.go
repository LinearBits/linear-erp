package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const parkedOrderEntity = "ParkedOrder"

// parkedOrderStampedFields are written by the server on a parked order; a
// client may send them back unchanged but never change them.
var parkedOrderStampedFields = []string{"register_id", "cashier_id", "created_by_id", "created_by"}

// ParkedOrders is the CRUD service for carts a till parks. The parker is the
// caller (cashier_id, created_by_id), never a client-sent id. Only the parker
// or a POS manager or supervisor may resume, change, discard, archive, void or
// delete the order, and a till only on the register it was parked on. The
// database keeps the register and session in the order's company.
func (s *DefaultService) ParkedOrders() crud.Service {
	return newParkedOrderService(s.deps, s.auth)
}

func newParkedOrderService(deps pluginkit.ServiceDeps, auth plugincaps.AuthorizationPort) *crud.CompositeService {
	g := parkedOrderGuard{repo: deps.CRUD, auth: auth}
	cfg := crud.EntityConfigFor(parkedOrderEntity, "sales")
	cfg.NormalizeCreate = g.normalizeCreate
	cfg.NormalizeUpdate = g.normalizeUpdate
	cfg.BeforeDelete = g.beforeDelete
	cfg.AfterLifecycle = func(ctx context.Context, id, _ string, _ map[string]any) error {
		_, err := g.authorize(ctx, id)
		return err
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

type parkedOrderGuard struct {
	repo plugincaps.CRUDPort
	auth plugincaps.AuthorizationPort
}

func (g parkedOrderGuard) normalizeCreate(ctx context.Context, data map[string]any) error {
	scope := tenant.FromContext(ctx)
	registerID := strings.TrimSpace(crud.Stringify(data["register_id"]))
	if registerID == "" {
		return apperr.Validation("register_id is required: an order is parked on a register")
	}
	if err := tillOnRegister(scope, registerID); err != nil {
		return err
	}
	if scope.UserID == "" {
		return apperr.Forbidden("parking an order needs a signed-in cashier")
	}
	data["register_id"] = registerID
	data["cashier_id"] = scope.UserID
	data["created_by_id"] = scope.UserID
	data["created_by"] = scope.UserID
	for _, key := range []string{"recalled_by_register_id", "recalled_by_cashier_id", "retrieved_at"} {
		delete(data, key)
	}
	return nil
}

func (g parkedOrderGuard) normalizeUpdate(ctx context.Context, id string, data map[string]any) error {
	stored, err := g.authorize(ctx, id)
	if err != nil {
		return err
	}
	for _, key := range parkedOrderStampedFields {
		if v, ok := data[key]; ok && strings.TrimSpace(crud.Stringify(v)) != strings.TrimSpace(crud.Stringify(stored[key])) {
			return apperr.Forbidden("a parked order's " + key + " cannot change")
		}
	}
	registerID := strings.TrimSpace(crud.Stringify(stored["register_id"]))
	if v, ok := data["recalled_by_register_id"]; ok {
		if recalled := strings.TrimSpace(crud.Stringify(v)); recalled != "" && recalled != registerID {
			return apperr.Forbidden("a parked order is resumed on the register it was parked on").
				WithDetails(map[string]any{"reason": "parked_order_other_register"})
		}
	}
	if strings.EqualFold(strings.TrimSpace(crud.Stringify(data["status"])), "retrieved") {
		data["recalled_by_cashier_id"] = tenant.FromContext(ctx).UserID
		if registerID != "" {
			data["recalled_by_register_id"] = registerID
		}
	} else {
		delete(data, "recalled_by_cashier_id")
	}
	return nil
}

func (g parkedOrderGuard) beforeDelete(ctx context.Context, id string) error {
	_, err := g.authorize(ctx, id)
	return err
}

// authorize loads the caller's company's parked order and refuses anyone but
// its parker or a POS manager or supervisor, and a till on another register.
func (g parkedOrderGuard) authorize(ctx context.Context, id string) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	if g.repo == nil {
		return nil, apperr.ServiceUnavailable("parked orders are unavailable; please retry")
	}
	stored, err := g.repo.Get(ctx, parkedOrderEntity, id)
	if err != nil {
		return nil, err
	}
	if stored == nil || !rowInCallerCompany(stored, scope) {
		return nil, apperr.NotFound(parkedOrderEntity, id)
	}
	if err := tillOnRegister(scope, strings.TrimSpace(crud.Stringify(stored["register_id"]))); err != nil {
		return nil, err
	}
	if parkedBy(stored, scope.UserID) || g.posManager(ctx) {
		return stored, nil
	}
	return nil, apperr.Forbidden("only the cashier who parked this order, or a manager, can resume or discard it").
		WithDetails(map[string]any{"reason": "parked_order_not_yours"})
}

// parkedBy reports whether userID parked the order.
func parkedBy(row map[string]any, userID string) bool {
	if userID == "" {
		return false
	}
	for _, key := range []string{"cashier_id", "created_by_id"} {
		if strings.TrimSpace(crud.Stringify(row[key])) == userID {
			return true
		}
	}
	return false
}

// posManager reports whether the caller manages (pos:admin) or supervises
// (pos:approve) the till.
func (g parkedOrderGuard) posManager(ctx context.Context) bool {
	if g.auth == nil {
		return false
	}
	silent := plugincaps.WithSilentPermissionCheck(ctx)
	return g.auth.CheckPermission(silent, "pos", plugincaps.ActionAdmin) == nil ||
		g.auth.CheckPermission(silent, "pos", plugincaps.ActionApprove) == nil
}

// tillOnRegister refuses a till signed in for another register.
func tillOnRegister(scope tenant.Scope, registerID string) error {
	if till := scope.TillRegisterID; till != "" && till != registerID {
		return apperr.Forbidden("this till is set up for another register").
			WithDetails(map[string]any{"reason": "till_register_mismatch"})
	}
	return nil
}

// rowInCallerCompany reports whether a row belongs to the caller's tenant and
// company.
func rowInCallerCompany(row map[string]any, scope tenant.Scope) bool {
	if tid := strings.TrimSpace(crud.Stringify(row["tenant_id"])); scope.TenantID != "" && tid != scope.TenantID {
		return false
	}
	if cid := strings.TrimSpace(crud.Stringify(row["company_id"])); scope.CompanyID != "" && cid != scope.CompanyID {
		return false
	}
	return true
}
