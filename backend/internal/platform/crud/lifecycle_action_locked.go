package crud

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// ApplyEntityActionLocked is ApplyEntityAction run in one transaction that
// first locks the stored row (SELECT ... FOR UPDATE). The action's From-status
// check then reads the row after any concurrent transition of it committed, so
// two reviewers cannot both move the same submitted record (approve vs reject).
// deps supplies the transaction manager and CRUD port.
func ApplyEntityActionLocked(
	ctx context.Context,
	deps pluginkit.ServiceDeps,
	cfg ApplyActionConfig,
	id string,
	action string,
) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	var out map[string]any
	err := deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rows, _, lockErr := deps.CRUD.ListForUpdate(txCtx, cfg.EntityName, map[string]any{"id": id}, 1, 0)
		if lockErr != nil {
			return lockErr
		}
		if len(rows) == 0 {
			return apperr.NotFound(cfg.EntityName, id)
		}
		var applyErr error
		out, applyErr = ApplyEntityAction(txCtx, cfg, id, action)
		return applyErr
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
