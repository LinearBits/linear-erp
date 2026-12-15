package service

import (
	"context"
	"maps"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// approvalChainFields are the columns a client writes on a chain.
var approvalChainFields = []string{"name", "record_type", "min_amount", "max_amount", "is_active", "stages"}

// newApprovalChainService is the entity service of approval chains: every
// save is checked and stored in its canonical shape (approvalchain.Normalize),
// its stages' roles against the company's own roles. An update is checked as
// the whole chain it leaves behind, so turning a chain on or off is checked
// like any other save.
func newApprovalChainService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor(approvalchain.Entity, "system")
	// namedApprovers checks that the people the chain names can decide: they
	// are active members of the company (read in the save's transaction when
	// it has one).
	namedApprovers := func(ctx context.Context, doc map[string]any) error {
		if tx := db.TxFromContext(ctx); tx != nil {
			return approvalchain.CheckNamedApprovers(ctx, tx, doc)
		}
		if deps.DB == nil {
			return nil
		}
		return approvalchain.CheckNamedApprovers(ctx, deps.DB, doc)
	}
	companyRoles := func(ctx context.Context) (approvalchain.Roles, error) {
		if deps.CRUD == nil {
			return nil, apperr.ServiceUnavailable("approval chains are not available")
		}
		return approvalchain.LoadRoles(ctx, deps.CRUD)
	}
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := mayChangeApprovalChains(ctx); err != nil {
			return err
		}
		keepChainFields(data)
		roles, err := companyRoles(ctx)
		if err != nil {
			return err
		}
		if err := approvalchain.Normalize(data, roles); err != nil {
			return err
		}
		return namedApprovers(ctx, data)
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := mayChangeApprovalChains(ctx); err != nil {
			return err
		}
		keepChainFields(data)
		if len(data) == 0 {
			return nil
		}
		roles, err := companyRoles(ctx)
		if err != nil {
			return err
		}
		stored, err := deps.CRUD.Get(ctx, approvalchain.Entity, id)
		if err != nil {
			return err
		}
		doc := maps.Clone(stored)
		maps.Copy(doc, data)
		if err := approvalchain.Normalize(doc, roles); err != nil {
			return err
		}
		if err := namedApprovers(ctx, doc); err != nil {
			return err
		}
		for key := range data {
			data[key] = doc[key]
		}
		return nil
	}
	cfg.BeforeDelete = func(ctx context.Context, _ string) error {
		return mayChangeApprovalChains(ctx)
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

// errApprovalChainsAdminOnly refuses anyone but a company administrator.
var errApprovalChainsAdminOnly = apperr.Forbidden(
	"Only a company administrator can change approval chains: they decide who approves what.",
)

// mayChangeApprovalChains is who may create, change or delete a chain: the
// company's administrators (and the server itself, a scope without a user).
// A chain decides who approves a record; the permission to build workflows,
// which managers hold, must not let a manager name themselves the approver of
// their own purchase orders or delete the chain that sends them to the owner.
func mayChangeApprovalChains(ctx context.Context) error {
	scope := tenant.FromContext(ctx)
	if scope.UserID == "" || approvalchain.IsAdminRole(scope.Role) || approvalchain.IsAdminRole(scope.BaseRoleType) || tenant.IsPlatformAdminRole(scope.Role) {
		return nil
	}
	return errApprovalChainsAdminOnly
}

// keepChainFields drops what a client may not write on a chain: ids, scope,
// timestamps and anything that is not a chain column.
func keepChainFields(data map[string]any) {
	for key := range data {
		keep := false
		for _, field := range approvalChainFields {
			if key == field {
				keep = true
				break
			}
		}
		if !keep {
			delete(data, key)
		}
	}
}
