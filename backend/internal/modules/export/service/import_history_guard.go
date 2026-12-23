package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// importHistoryMoves are the steps an import takes that a web page runs itself, as
// pages from before server-side imports do.
var importHistoryMoves = map[string]map[string]struct{}{
	"pending":     {"in_progress": {}, "failed": {}},
	"in_progress": {"completed": {}, "partial": {}, "failed": {}, "cancelled": {}},
	"completed":   {"rolled_back": {}},
	"partial":     {"rolled_back": {}},
}

// serverImportFields are set only by [ImportService]: they decide what the job
// runs, and as whom.
var serverImportFields = []string{
	"entity", "on_match", "match_field", "request_key", "started_by_id", "attempts", "last_run_at",
	"undo_until", "undone_by_id", "undone_at", "undone_records", "kept_records", "updated_records", "skipped_records",
}

func dropServerFields(data map[string]any) {
	for _, field := range serverImportFields {
		delete(data, field)
	}
}

// NewImportHistoryService constructs the validated CRUD service for ImportHistory.
func NewImportHistoryService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("ImportHistory", "export")
	cfg.NormalizeCreate = func(_ context.Context, data map[string]any) error {
		dropServerFields(data)
		status := strings.ToLower(strings.TrimSpace(conv.AsString(data["status"])))
		if status == "" {
			data["status"] = "pending"
			return nil
		}
		if status != "pending" {
			return apperr.Forbidden("an import starts pending; a save cannot create one " + status)
		}
		data["status"] = status
		return nil
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		dropServerFields(data)
		if deps.CRUD == nil {
			return apperr.Forbidden("an import can only follow the import wizard")
		}
		row, err := deps.CRUD.Get(ctx, "ImportHistory", id)
		if err != nil {
			return err
		}
		if strings.TrimSpace(conv.AsString(row["entity"])) != "" {
			return apperr.Forbidden("the server runs this import; stop, resume or undo it in the import monitor")
		}
		raw, ok := data["status"]
		if !ok {
			return nil
		}
		next := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		data["status"] = next
		current := strings.ToLower(strings.TrimSpace(conv.AsString(row["status"])))
		if next == current {
			return nil
		}
		if _, ok := importHistoryMoves[current][next]; !ok {
			return apperr.Forbidden("an import in status " + current + " cannot move to " + next)
		}
		return nil
	}
	cfg.BeforeDelete = func(context.Context, string) error {
		return apperr.Forbidden("an import history row cannot be deleted")
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}
