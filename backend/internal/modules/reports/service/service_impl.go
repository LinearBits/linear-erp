package service

import (
	"context"
	"log/slog"
	"math"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// DefaultReportService is the production implementation of [ReportService].
// The finance, catalog, inventory and budgeting capabilities are resolved on
// each call, so the provider's per-tenant enablement applies to every use.
type DefaultReportService struct {
	deps          pluginkit.ServiceDeps
	repo          plugincaps.CRUDPort
	authz         plugincaps.AuthorizationPort
	cfg           config.Config
	financeLookup plugincaps.FinanceLookupPort
	catalogLookup plugincaps.CatalogLookupPort
	inventory     plugincaps.InventoryLookupPort
	budgeting     plugincaps.BudgetingPort
}

// listAll fetches the matching rows in batches, up to reportMaxRows; capped
// reports that the cap was reached.
func (s *DefaultReportService) listAll(
	ctx context.Context,
	entity string,
	filters map[string]any,
) ([]map[string]any, bool, error) {
	batchSize := pagination.InternalScanBatch
	maxRows := reportMaxRows
	res := pagination.Resolve(1, batchSize)
	if filters == nil {
		filters = map[string]any{}
	}
	filters["__skip_total"] = true
	var all []map[string]any
	var offset int64
	for {
		if offset > math.MaxInt32 {
			return all, true, nil
		}
		items, _, err := s.repo.List(ctx, entity, filters, res.Size, int32(offset))
		if err != nil {
			return nil, false, logging.LogInfraErrorAndReturn(
				ctx,
				"reports.list_all.failed",
				"reports.service",
				"list_all",
				err,
			)
		}
		all = append(all, items...)
		if int64(len(all)) >= maxRows {
			logging.InfraEvent(ctx, slog.LevelWarn, "reports.list_all.row_cap_reached",
				slog.String(logging.FieldFailureLocation, "reports.service.listAll"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
				slog.String("entity", entity),
				slog.Int64("max_rows", maxRows),
				slog.String("operation", "list_all"),
				slog.String("module", "reports"),
			)
			return all, true, nil
		}
		if len(items) < int(res.Size) {
			break
		}
		offset += int64(res.Size)
		if offset == int64(batchSize) {
			logging.InfraEvent(ctx, slog.LevelWarn, "reports.list_all.large_scan_detected",
				slog.String(logging.FieldFailureLocation, "reports.service.listAll"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
				slog.String("entity", entity),
				slog.Int("rows_so_far", len(all)),
				slog.String("operation", "list_all"),
				slog.String("module", "reports"),
			)
		}
	}
	return all, false, nil
}

// NewService constructs a [DefaultReportService].
func NewService(deps pluginkit.ServiceDeps) ReportService {
	return &DefaultReportService{
		deps:          deps,
		repo:          deps.CRUD,
		authz:         pluginkit.AuthorizationFromRegistry(deps.Registry),
		cfg:           deps.Config,
		financeLookup: pluginkit.FinanceLookupFromRegistry(deps.Registry),
		catalogLookup: pluginkit.CatalogLookupFromRegistry(deps.Registry),
		inventory:     pluginkit.InventoryLookupFromRegistry(deps.Registry),
		budgeting:     pluginkit.BudgetingFromRegistry(deps.Registry),
	}
}
