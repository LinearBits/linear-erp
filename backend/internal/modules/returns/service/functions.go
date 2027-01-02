package service

import (
	"context"
	"strings"
	"time"

	returnstypes "github.com/LinearBits/linear-erp/internal/modules/returns/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ReturnsProcessPort validates a return. Refund, restock, and the return journal
// stay in sales (processReturn) until reverse logistics, including RMA, has one owner.
type ReturnsProcessPort interface {
	ValidateReturn(ctx context.Context, req plugincaps.ValidateReturnRequest) (*plugincaps.ValidateReturnResponse, error)
}

// ReturnMetricsStore is the company-scoped return list KPI query.
type ReturnMetricsStore interface {
	AggregateReturnMetrics(ctx context.Context, tenantID, companyID string) (*returnstypes.ReturnMetricsSnapshot, error)
	AggregateReturnWindow(ctx context.Context, tenantID, companyID string, since time.Time) (*returnstypes.ReturnWindowMetrics, error)
}

// returnMetricsRequest optionally asks for the returns recorded since From
// (an RFC 3339 instant, the viewer's midnight on a window's first day).
type returnMetricsRequest struct {
	From string `json:"from"`
}

type validateReturnInput struct {
	TenantID             string                      `json:"tenant_id"`
	CompanyID            string                      `json:"company_id"`
	SaleID               string                      `json:"sale_id"`
	Reason               string                      `json:"reason"`
	ReturnWindowDays     int                         `json:"return_window_days"`
	ApprovalToken        string                      `json:"approval_token"`
	RestockingFeePercent *float64                    `json:"restocking_fee_percent"`
	Items                []plugincaps.ReturnItemItem `json:"items"`
}

// RegisterFunctions wires return validation and list KPIs into the platform
// function registry. Returns are processed (refund, restock, journal) only by
// the sales module's processReturn.
func RegisterFunctions(registry *functions.Registry, port ReturnsProcessPort, metrics ReturnMetricsStore) {
	functions.RegisterTyped(registry, "validateReturn", func(ctx context.Context, input validateReturnInput) (any, error) {
		// A preview pays nothing out: a cashier sees what the refund comes to,
		// then processReturn asks for refund authority or a manager's approval.
		req := plugincaps.ValidateReturnRequest{
			TenantID:            input.TenantID,
			CompanyID:           input.CompanyID,
			SaleID:              input.SaleID,
			Reason:              input.Reason,
			ReturnWindowDays:    input.ReturnWindowDays,
			ApprovalToken:       input.ApprovalToken,
			Items:               input.Items,
			SkipRefundAuthority: true,
		}
		if input.RestockingFeePercent != nil {
			req.RestockingFeePercent = *input.RestockingFeePercent
			req.RestockingFeeGiven = true
		}
		return port.ValidateReturn(withReturnPreview(ctx), req)
	}, functions.WithPermission("return", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getReturnMetrics",
		func(ctx context.Context, req returnMetricsRequest) (map[string]any, error) {
			ctx, span := observability.StartServiceSpan(ctx, "service.getReturnMetrics")
			defer span.End()
			scope := tenant.FromContext(ctx)
			if scope.TenantID == "" || scope.CompanyID == "" {
				return nil, apperr.Validation("a company is required")
			}
			if metrics == nil {
				return nil, apperr.ServiceUnavailable("returns repository is not initialized")
			}
			var since time.Time
			if from := strings.TrimSpace(req.From); from != "" {
				parsed, err := time.Parse(time.RFC3339, from)
				if err != nil {
					return nil, apperr.Validation("from must be an RFC 3339 time")
				}
				since = parsed
			}
			snap, err := metrics.AggregateReturnMetrics(ctx, scope.TenantID, scope.CompanyID)
			if err != nil {
				return nil, err
			}
			if snap == nil {
				snap = &returnstypes.ReturnMetricsSnapshot{}
			}
			out := map[string]any{
				"total_count":         snap.TotalCount,
				"total_amount":        snap.TotalAmount,
				"amounts_by_currency": snap.AmountsByCurrency,
			}
			if !since.IsZero() {
				window, err := metrics.AggregateReturnWindow(ctx, scope.TenantID, scope.CompanyID, since)
				if err != nil {
					return nil, err
				}
				if window == nil {
					window = &returnstypes.ReturnWindowMetrics{}
				}
				if window.ByMethod == nil {
					window.ByMethod = []returnstypes.ReturnMethodTotal{}
				}
				if window.ByCurrency == nil {
					window.ByCurrency = []returnstypes.ReturnCurrencyTotal{}
				}
				out["window"] = window
			}
			return out, nil
		},
		functions.WithPermission("return", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
}
