package app

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// validateEntityFlagColumnParity cross-checks each entity's PolicyFlags against
// pg_attribute to verify that the backing table has the expected columns.
// Missing columns are emitted as structured warnings; the function never fails
// startup so deploys survive a brief migration lag.
//
// FlagArchivable   → requires archived (bool) + archived_at (timestamptz)
// FlagVoidable     → requires voided (bool) + voided_at (timestamptz)
// FlagSoftDeletable → requires deleted_at (timestamptz)
func validateEntityFlagColumnParity(ctx context.Context, pool db.Pool, manifests []pluginkit.Manifest) {
	if pool == nil {
		return
	}
	type flagCheck struct {
		flag    uint32
		columns []string
	}
	checks := []flagCheck{
		{pluginkit.FlagArchivable, []string{"archived", "archived_at"}},
		{pluginkit.FlagVoidable, []string{"voided", "voided_at"}},
		{pluginkit.FlagSoftDeletable, []string{"deleted_at"}},
	}

	for _, m := range manifests {
		for _, e := range m.Entities {
			if e.Table == "" {
				continue
			}
			for _, chk := range checks {
				if e.PolicyFlags&chk.flag == 0 {
					continue
				}
				for _, col := range chk.columns {
					const q = `SELECT EXISTS(
						SELECT 1 FROM pg_attribute a
						JOIN pg_class c ON c.oid = a.attrelid
						WHERE c.relname = $1 AND a.attname = $2 AND a.attnum > 0 AND NOT a.attisdropped
					)`
					var exists bool
					if err := pool.QueryRow(ctx, q, e.Table, col).Scan(&exists); err != nil {
						// DB unavailable during boot validation — warn once and stop checking.
						logging.InfraEvent(
							ctx,
							slog.LevelWarn,
							"server.plugins.entity_flag_column_check_failed",
							slog.String("plugin", m.ID),
							slog.String("entity", e.Name),
							slog.String("table", e.Table),
							slog.String("column", col),
							logging.ErrorAttr(err),
							slog.String(logging.FieldFailureLocation, "app.validateEntityFlagColumnParity"),
							slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
						)
						return
					}
					if !exists {
						logging.InfraEvent(
							ctx,
							slog.LevelWarn,
							"server.plugins.entity_flag_column_missing",
							slog.String("plugin", m.ID),
							slog.String("entity", e.Name),
							slog.String("table", e.Table),
							slog.String("flag", flagName(chk.flag)),
							slog.String("missing_column", col),
							slog.String(logging.FieldFailureLocation, "app.validateEntityFlagColumnParity"),
							slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
						)
					}
				}
			}
		}
	}
}

func flagName(f uint32) string {
	switch f {
	case pluginkit.FlagArchivable:
		return "FlagArchivable"
	case pluginkit.FlagVoidable:
		return "FlagVoidable"
	case pluginkit.FlagSoftDeletable:
		return "FlagSoftDeletable"
	default:
		return "unknown"
	}
}
