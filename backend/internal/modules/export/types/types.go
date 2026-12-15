package types

import (
	"context"
	"errors"
	"io"
)

// ErrTooManyRows refuses an export larger than the row limit (see
// config ExportMaxRows): a partial file would look complete.
var ErrTooManyRows = errors.New("export exceeds the row limit")

// ExportService streams entity data the caller may read.
type ExportService interface {
	// Count is how many rows the export would write, and the row limit.
	Count(ctx context.Context, entityName string, filters map[string]any) (rows, limit int64, err error)
	ExportCSV(ctx context.Context, entityName string, filters map[string]any, columns []string, w io.Writer) error
	ExportJSON(ctx context.Context, entityName string, filters map[string]any, w io.Writer) error
}
