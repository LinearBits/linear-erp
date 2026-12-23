package service

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// blindCountFields are the stock count line fields that tell a counter what
// the system expects.
var blindCountFields = []string{"expected_quantity", "variance", "differences"}

// blindCountItems is the StockCountItem read API. With the company's blind
// counts on (inventory setting blind_counts), a caller who cannot approve
// stock counts gets the lines without their expected quantity and variance.
// Approval and posting read the lines through the repository, unaffected.
type blindCountItems struct {
	*crud.CompositeService
	svc *DefaultService
}

// hidesExpected reports whether this caller must not see expected quantities.
func (b blindCountItems) hidesExpected(ctx context.Context) bool {
	return b.svc.countIsBlind(ctx)
}

// countIsBlind reports whether the caller counts blind: the company's blind
// counts are on and the caller cannot approve stock counts. The count sheet
// (getWarehouseStock) and the count lines then hold back the book quantities.
func (s *DefaultService) countIsBlind(ctx context.Context) bool {
	scope := tenant.FromContext(ctx)
	if scope.CompanyID == "" {
		return false
	}
	settings, err := inventorysettings.ReadInventory(ctx, s.deps.CRUD, scope.TenantID, scope.CompanyID)
	if err != nil {
		// Unknown settings hide the expected quantities from a counter: a
		// failed read must not open a blind count.
		logging.InfraEvent(ctx, slog.LevelWarn, "inventory.blind_counts.read_settings_failed",
			logging.ErrorAttr(err),
			slog.String("company_id", scope.CompanyID),
		)
	} else if !settings.BlindCounts {
		return false
	}
	if s.auth == nil {
		return true
	}
	return s.auth.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "stockcount", plugincaps.ActionApprove) != nil
}

// blindRows returns copies of rows without the expected fields (a cached row
// is never changed in place).
func blindRows(rows []map[string]any) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		copied := make(map[string]any, len(row))
		for k, v := range row {
			copied[k] = v
		}
		for _, field := range blindCountFields {
			delete(copied, field)
		}
		out[i] = copied
	}
	return out
}

func (b blindCountItems) List(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := b.CompositeService.List(ctx, filters, limit, offset)
	if err == nil && b.hidesExpected(ctx) {
		rows = blindRows(rows)
	}
	return rows, total, err
}

func (b blindCountItems) ListData(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	rows, err := b.CompositeService.ListData(ctx, filters, limit, offset)
	if err == nil && b.hidesExpected(ctx) {
		rows = blindRows(rows)
	}
	return rows, err
}

func (b blindCountItems) Get(ctx context.Context, id string) (map[string]any, error) {
	row, err := b.CompositeService.Get(ctx, id)
	if err == nil && row != nil && b.hidesExpected(ctx) {
		row = blindRows([]map[string]any{row})[0]
	}
	return row, err
}

func (b blindCountItems) Search(ctx context.Context, query string, limit int) ([]map[string]any, error) {
	rows, err := b.CompositeService.Search(ctx, query, limit)
	if err == nil && b.hidesExpected(ctx) {
		rows = blindRows(rows)
	}
	return rows, err
}

func (b blindCountItems) SearchPage(ctx context.Context, query string, limit, offset int) ([]map[string]any, int64, error) {
	rows, total, err := b.CompositeService.SearchPage(ctx, query, limit, offset)
	if err == nil && b.hidesExpected(ctx) {
		rows = blindRows(rows)
	}
	return rows, total, err
}

func (b blindCountItems) ListWithCursor(ctx context.Context, filters map[string]any, limit int32, cursor string) ([]map[string]any, int64, int64, error) {
	rows, total, remaining, err := b.CompositeService.ListWithCursor(ctx, filters, limit, cursor)
	if err == nil && b.hidesExpected(ctx) {
		rows = blindRows(rows)
	}
	return rows, total, remaining, err
}

func (b blindCountItems) QueryPage(ctx context.Context, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	res, err := b.CompositeService.QueryPage(ctx, params)
	if err == nil && b.hidesExpected(ctx) {
		res.Items = blindRows(res.Items)
		for key, group := range res.Groups {
			res.Groups[key] = blindRows(group)
		}
	}
	return res, err
}
