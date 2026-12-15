package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// serverlessFunctionsResource is the RBAC resource of the ServerlessFunction
// entity; publishing is its approve action.
const serverlessFunctionsResource = "serverlessfunction"

type storedFunction struct {
	scriptBody string
	active     bool
}

// publishGate separates editing a function from publishing it: a change to
// script_body unpublishes the function (active=false) unless the caller holds
// the approve permission and asks for it to stay active, and turning a
// function on requires the approve permission.
type publishGate struct {
	load       func(ctx context.Context, id string) (storedFunction, bool, error)
	canPublish func(ctx context.Context) bool
}

func (g publishGate) normalizeUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := NormalizeServerlessFunctionUpdate(ctx, data); err != nil {
		return err
	}
	_, touchesScript := data["script_body"]
	wantsActive, _ := data["active"].(bool)
	if !touchesScript && !wantsActive {
		return nil
	}
	old, found, err := g.load(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return apperr.NotFound("serverless_functions", id)
	}
	if touchesScript {
		if script, _ := data["script_body"].(string); script != old.scriptBody {
			// Only an approver may put changed code live in the same save;
			// anyone else's edit leaves the function unpublished for review.
			if !wantsActive || !g.canPublish(ctx) {
				data["active"] = false
			}
			return nil
		}
	}
	if wantsActive && !old.active && !g.canPublish(ctx) {
		return apperr.Forbidden("publishing an edge function requires the serverlessfunction approve permission")
	}
	return nil
}

func callerCanPublish(ctx context.Context) bool {
	return authcore.HasPermissionCtx(ctx, serverlessFunctionsResource, authcore.ActionApprove)
}

func storedFunctionLoader(deps pluginkit.ServiceDeps) func(ctx context.Context, id string) (storedFunction, bool, error) {
	return func(ctx context.Context, id string) (storedFunction, bool, error) {
		tenantID := strings.TrimSpace(tenant.FromContext(ctx).TenantID)
		if tenantID == "" {
			return storedFunction{}, false, apperr.Unauthorized("tenant scope required")
		}
		var (
			f      storedFunction
			active *bool
		)
		err := postgres.Querier(ctx, deps.DB).QueryRow(ctx,
			`SELECT script_body, active FROM serverless_functions WHERE id = $1 AND tenant_id = $2`,
			id, tenantID,
		).Scan(&f.scriptBody, &active)
		if errors.Is(err, pgx.ErrNoRows) {
			return storedFunction{}, false, nil
		}
		if err != nil {
			return storedFunction{}, false, err
		}
		f.active = active != nil && *active
		return f, true, nil
	}
}
