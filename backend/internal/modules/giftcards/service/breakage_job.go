package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// BreakageJob recognises the expired balances of every company that turned
// automatic breakage on (Settings, Sales & CRM). It finds the companies with
// cards to look at in one cross-tenant query; each company's run decides its
// cards by its own calendar and setting, in its tenant scope.
type BreakageJob struct {
	companies     func(ctx context.Context) ([][2]string, error)
	runner        types.BreakageRunner
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
}

// Companies with a live card that holds value and is EXPIRED, or ACTIVE with
// an expiry instant behind us (the company's whole-day rule decides).
const breakageCompaniesSQL = `
SELECT DISTINCT tenant_id::text, company_id::text
FROM gift_cards
WHERE deleted_at IS NULL AND COALESCE(archived, FALSE) = FALSE AND balance > 0
  AND (upper(status) = 'EXPIRED'
       OR (upper(status) = 'ACTIVE' AND expiry_date IS NOT NULL AND expiry_date < now()))
ORDER BY 1, 2`

// NewBreakageJob builds the job. pluginEnabled, when set, skips tenants
// without the gift cards plugin.
func NewBreakageJob(pool db.Pool, runner types.BreakageRunner, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *BreakageJob {
	return &BreakageJob{
		runner:        runner,
		pluginEnabled: pluginEnabled,
		companies: func(ctx context.Context) ([][2]string, error) {
			if pool == nil {
				return nil, nil
			}
			rows, err := pool.Query(tenant.BypassContext(ctx), breakageCompaniesSQL)
			if err != nil {
				return nil, fmt.Errorf("list companies with expired gift cards: %w", err)
			}
			defer rows.Close()
			var out [][2]string
			for rows.Next() {
				var scope [2]string
				if err := rows.Scan(&scope[0], &scope[1]); err != nil {
					return nil, err
				}
				out = append(out, scope)
			}
			return out, rows.Err()
		},
	}
}

// RunOnce runs breakage for each company with expired cards and returns how
// many cards were recognised.
func (j *BreakageJob) RunOnce(ctx context.Context) (int64, error) {
	if j == nil || j.runner == nil {
		return 0, nil
	}
	scopes, err := j.companies(ctx)
	if err != nil {
		return 0, err
	}
	enabled := map[string]bool{}
	var cards int64
	for _, sc := range scopes {
		if j.pluginEnabled != nil {
			on, known := enabled[sc[0]]
			if !known {
				on = j.pluginEnabled(ctx, sc[0], "giftcards")
				enabled[sc[0]] = on
			}
			if !on {
				continue
			}
		}
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: sc[0], CompanyID: sc[1]})
		res, ran, err := j.runner.AutoRecognizeBreakage(scoped)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "giftcards.breakage_job.scope_failed",
				logging.ErrorAttr(err), slog.String("tenant_id", sc[0]), slog.String("company_id", sc[1]))
			continue
		}
		if !ran || res == nil {
			continue
		}
		cards += res.Cards
		if len(res.Failed) > 0 {
			logging.InfraEvent(ctx, slog.LevelWarn, "giftcards.breakage_job.cards_left",
				slog.String("tenant_id", sc[0]), slog.String("company_id", sc[1]),
				slog.Int("cards", len(res.Failed)), slog.String("reason", res.Failed[0].Reason))
		}
	}
	return cards, nil
}
