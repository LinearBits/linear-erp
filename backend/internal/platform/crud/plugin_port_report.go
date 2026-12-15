package crud

import (
	"context"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

var _ plugincaps.ReportReader = crudPort{}

// QueryReport runs a report on the repository when it can run one.
func (p crudPort) QueryReport(ctx context.Context, entity string, query plugincaps.ReportQuery) ([]map[string]any, error) {
	reader, ok := p.repo.(plugincaps.ReportReader)
	if !ok {
		return nil, apperr.BadRequest("reports are not available on this data store")
	}
	return reader.QueryReport(ctx, entity, query)
}
