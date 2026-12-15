package plugincaps

import (
	"context"
	"errors"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

func logCRUDFailure(ctx context.Context, event, location, step string, err error) {
	logging.LogInfraFailure(ctx, event, location, step, err)
}

func crudGetRecord(ctx context.Context, crud CRUDPort, entity, id, requiredMsg, event, location string) (map[string]any, error) {
	if id == "" {
		return nil, apperr.Validation(requiredMsg)
	}
	row, err := crud.Get(ctx, entity, id)
	if err != nil {
		logCRUDFailure(ctx, event, location, "crud_get", err)
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFound(entity, id)
	}
	return row, nil
}

// crudListRecords lists one page with its total: a list counts its rows only
// when its filters ask for it, and these lookups return the total. A caller
// that reads rows only opts out with __skip_total.
func crudListRecords(ctx context.Context, crud CRUDPort, entity, event, location string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if skip, _ := filters["__skip_total"].(bool); !skip {
		filters = pagination.IncludeTotal(filters)
	}
	items, total, err := crud.List(ctx, entity, filters, limit, offset)
	if err != nil {
		logCRUDFailure(ctx, event, location, "crud_list", err)
		return nil, 0, err
	}
	return items, total, nil
}

func crudListCapped(ctx context.Context, crud CRUDPort, entity, event, location string, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 500
	}
	items, _, err := crud.List(ctx, entity, nil, int32(limit), 0)
	if err != nil {
		logCRUDFailure(ctx, event, location, "crud_list", err)
		return nil, err
	}
	return items, nil
}

func crudCountScoped(ctx context.Context, crud CRUDPort, entity, event, location, tenantID, companyID string) (int64, error) {
	filters := map[string]any{}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	total, err := crud.Count(ctx, entity, filters)
	if err != nil {
		logCRUDFailure(ctx, event, location, "crud_count", err)
		return 0, err
	}
	return total, nil
}

// errNotSupportedByCRUDLookup is returned by CRUD-backed lookup methods that
// need provider-specific queries the generic CRUD port cannot express.
var errNotSupportedByCRUDLookup = errors.New("not supported by the CRUD-backed lookup")
