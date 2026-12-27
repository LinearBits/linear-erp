package service

import (
	"context"
	"fmt"
	"sync"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const maxWidgetDataBatch = 32

func (s *DefaultConfigService) QueryWidgetsData(ctx context.Context, req types.QueryWidgetsDataRequest) (types.QueryWidgetsDataResponse, error) {
	if len(req.Widgets) > maxWidgetDataBatch {
		return types.QueryWidgetsDataResponse{}, apperr.Validation(
			fmt.Sprintf("at most %d widgets can be queried together", maxWidgetDataBatch),
		)
	}
	results := make([]types.QueryWidgetDataBatchItem, len(req.Widgets))
	var wg sync.WaitGroup
	for i, widget := range req.Widgets {
		i, widget := i, widget
		if widget.TenantID == "" {
			widget.TenantID = req.TenantID
		}
		if widget.CompanyID == "" {
			widget.CompanyID = req.CompanyID
		}
		safe.GoWG(ctx, &wg, "erp.dashboard.query_widget", func(ctx context.Context) {
			out, err := s.QueryWidgetData(ctx, widget)
			if err != nil {
				results[i] = types.QueryWidgetDataBatchItem{Error: apperr.ClientMessage(err)}
				return
			}
			results[i] = types.QueryWidgetDataBatchItem{Data: out.Data}
		})
	}
	wg.Wait()
	return types.QueryWidgetsDataResponse{Results: results}, nil
}
