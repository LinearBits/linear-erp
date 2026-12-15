package erp

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// entityLister reads rows through the run's entity CRUD for the settings reader.
type entityLister struct{ crud nodes.EntityCRUD }

func (l entityLister) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := l.crud.List(ctx, entity, filters, int(limit), int(offset))
	return rows, int64(total), err
}

// lowStockAlertRecipients are the users a low-stock alert notifies when its
// notify step names no user or role: everyone holding one of the company's
// "who gets low-stock alerts" roles (Settings → Inventory). It returns nil for
// any other run, when the company chose no roles, or when nobody holds them,
// so the alert keeps today's recipient (the user the run acts for).
func lowStockAlertRecipients(nc nodes.NodeContext, crud nodes.EntityCRUD) ([]string, error) {
	env, ok := nc.Env.(nodes.Env)
	if !ok || env.ERPTrigger == nil || env.ERPTrigger.EventType != string(events.StockLow) {
		return nil, nil
	}
	scope := tenant.FromContext(nc.Ctx)
	companyID := scope.CompanyID
	if companyID == "" {
		companyID = env.ERPTrigger.CompanyID
	}
	tenantID := scope.TenantID
	if tenantID == "" {
		tenantID = env.ERPTrigger.TenantID
	}
	settings, err := inventorysettings.ReadInventory(nc.Ctx, entityLister{crud}, tenantID, companyID)
	if err != nil {
		logging.InfraEvent(nc.Ctx, slog.LevelWarn, "workflow.erp.low_stock_recipients.read_inventory_failed",
			logging.ErrorAttr(err),
			slog.String("tenant_id", tenantID),
			slog.String("company_id", companyID),
			slog.String(logging.FieldFailureLocation, "workflow.nodes.erp.lowStockAlertRecipients"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return nil, nil
	}
	if len(settings.LowStockAlertRoles) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	var users []string
	for _, role := range settings.LowStockAlertRoles {
		holders, err := roleUsers(nc, crud, role)
		if err != nil {
			return nil, err
		}
		for _, id := range holders {
			if !seen[id] {
				seen[id] = true
				users = append(users, id)
			}
		}
	}
	return users, nil
}
