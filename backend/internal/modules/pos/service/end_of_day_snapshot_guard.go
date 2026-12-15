package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// endOfDaySnapshot is the row session close writes. The service only lists it.
type endOfDaySnapshot struct {
	ID         string  `json:"id"`
	SessionID  string  `json:"session_id"`
	Status     string  `json:"status"`
	TotalSales float64 `json:"total_sales"`
}

// newEndOfDaySnapshotService lists snapshots and refuses generic writes.
// Session close inserts the only row, through the repository.
func newEndOfDaySnapshotService(deps pluginkit.ServiceDeps) *crud.BaseService[endOfDaySnapshot] {
	cfg := crud.EntityConfigFor("endofdaysnapshot", "pos")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = rejectEndOfDaySnapshotCreate
	cfg.NormalizeUpdate = rejectEndOfDaySnapshotUpdate
	cfg.BeforeDelete = rejectEndOfDaySnapshotDelete
	return crud.NewBaseServiceFromDeps[endOfDaySnapshot](cfg, deps)
}

func rejectEndOfDaySnapshotCreate(context.Context, map[string]any) error {
	return endOfDaySnapshotWriteForbidden()
}

func rejectEndOfDaySnapshotUpdate(context.Context, string, map[string]any) error {
	return endOfDaySnapshotWriteForbidden()
}

func rejectEndOfDaySnapshotDelete(context.Context, string) error {
	return endOfDaySnapshotWriteForbidden()
}

func endOfDaySnapshotWriteForbidden() error {
	return apperr.Forbidden("an end-of-day snapshot can only be written by session close")
}
