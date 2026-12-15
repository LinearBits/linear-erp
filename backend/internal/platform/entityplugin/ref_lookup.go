package entityplugin

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// LockRow takes a row lock (SELECT ... FOR UPDATE) on entity id inside the
// caller's transaction and returns the locked row.
func LockRow(ctx context.Context, port plugincaps.CRUDPort, entity, id string) (map[string]any, error) {
	rows, _, err := port.ListForUpdate(ctx, entity, map[string]any{"id": id}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound(entity, id)
	}
	return rows[0], nil
}

// StatusOf returns the lowercased status of a stored row.
func StatusOf(row map[string]any) string {
	return strings.ToLower(strings.TrimSpace(conv.AsString(row["status"])))
}
