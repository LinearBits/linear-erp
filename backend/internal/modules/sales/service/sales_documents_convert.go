package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
)

// ConvertQuotationRequest converts an accepted quotation into a sales order.
type ConvertQuotationRequest struct {
	QuotationID string `json:"quotation_id"`
}

// ConvertQuotationResult names the sales order the quotation became.
type ConvertQuotationResult struct {
	QuotationID  string `json:"quotation_id"`
	SalesOrderID string `json:"sales_order_id"`
	OrderNumber  string `json:"order_number"`
}

// ConvertQuotation raises a pending sales order from an accepted quotation, at
// its lines, prices and discount (taxed afresh), and marks the quotation
// converted, in one transaction. A sales order is in the company's currency,
// so a quotation in another currency is refused. A converted quotation
// answers with its order.
func (s *DefaultService) ConvertQuotation(ctx context.Context, req ConvertQuotationRequest) (*ConvertQuotationResult, error) {
	if err := pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, "salesorder", plugincaps.ActionCreate); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.QuotationID)
	if id == "" {
		return nil, apperr.Validation("quotation_id is required")
	}
	var out ConvertQuotationResult
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		port := s.Repo()
		locked, _, err := port.ListForUpdate(txCtx, entityQuotation, map[string]any{"id": id}, 1, 0)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return apperr.NotFound(entityQuotation, id)
		}
		q := locked[0]
		out.QuotationID = id
		switch conv.AsString(q["status"]) {
		case quotationConverted:
			order, err := port.Get(txCtx, entitySalesOrder, conv.AsString(q["sales_order_id"]))
			if err != nil {
				return err
			}
			out.SalesOrderID, out.OrderNumber = conv.AsString(q["sales_order_id"]), conv.AsString(order["order_number"])
			return nil
		case quotationAccepted:
		default:
			return apperr.Conflict("only an accepted quotation can be converted; it is " + conv.AsString(q["status"]))
		}
		if currency := strings.ToUpper(strings.TrimSpace(conv.AsString(q["currency"]))); currency != "" {
			pricing, err := s.companySalePricing(txCtx, conv.AsString(q["tenant_id"]), conv.AsString(q["company_id"]))
			if err != nil {
				return err
			}
			if base := strings.ToUpper(strings.TrimSpace(pricing.Currency)); currency != base {
				return apperr.Validation(fmt.Sprintf(
					"the quotation is in %s; a sales order is in the company currency %s", currency, base))
			}
		}
		order, err := s.salesOrders.Create(audit.OnlyCommitted(txCtx), map[string]any{
			"customer_id":          q["customer_id"],
			"customer_name":        q["customer_name"],
			"items":                q["items"],
			"discount_amount":      q["discount_amount"],
			"notes":                q["notes"],
			"terms_and_conditions": q["terms"],
			"quotation_id":         id,
			fieldDepositPercent:    q[fieldDepositPercent],
			fieldDepositAmount:     q[fieldDepositAmount],
			salesperson.Field:      q[salesperson.Field],
			"order_date":           time.Now(),
		})
		if err != nil {
			return err
		}
		out.SalesOrderID, out.OrderNumber = conv.AsString(order["id"]), conv.AsString(order["order_number"])
		converted, err := port.Update(txCtx, entityQuotation, id, map[string]any{
			"status": quotationConverted, "sales_order_id": out.SalesOrderID,
		})
		if err != nil {
			return err
		}
		deposits, err := heldDepositsPort(txCtx, s.deps.Registry)
		switch {
		case errors.Is(err, plugincaps.ErrCapabilityUnavailable):
		case err != nil:
			return err
		default:
			if err := deposits.MoveDeposits(txCtx, quotationDocument.depositOwner(q), salesOrderDocument.depositOwner(order)); err != nil {
				return err
			}
		}
		return crud.PublishStatusChange(txCtx, entityQuotation, id, q, converted)
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}
