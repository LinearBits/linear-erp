package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

// salesOrderReferenceFields are what a sales order names besides its
// customer and lines: where it ships from, who sold it and what its invoices
// fall due by.
var salesOrderReferenceFields = []string{"warehouse_id", "sales_rep_id", "payment_terms"}

func anyKey(patch map[string]any, fields []string) bool {
	for _, f := range fields {
		if _, ok := patch[f]; ok {
			return true
		}
	}
	return false
}

// checkOrderReferences checks the reference fields patch changes on a sales
// order (stored is nil for a new one). The warehouse is fixed once the
// order's goods are set aside in it; the order's deliveries and invoices can
// still name another.
func (h salesDocumentHooks) checkOrderReferences(ctx context.Context, tenantID, companyID string, stored, patch map[string]any) error {
	if h.doc.entity != entitySalesOrder {
		return nil
	}
	changed := entitypolicy.ChangedFields(stored, patch, salesOrderReferenceFields)
	for _, field := range changed {
		value := strings.TrimSpace(conv.AsString(patch[field]))
		if field == "warehouse_id" && stored != nil {
			if status := conv.AsString(stored["status"]); !h.doc.editable[status] {
				return apperr.Validation(fmt.Sprintf("the sales order is %s; the warehouse it ships from can no longer change. Choose another one on its delivery or invoice", status))
			}
		}
		if value == "" {
			patch[field] = nil
			continue
		}
		switch field {
		case "warehouse_id":
			if err := h.checkOwnRow(ctx, "Warehouse", value, tenantID, companyID, "choose an active warehouse of this company", func(row map[string]any) bool {
				return conv.ToBool(row["is_active"])
			}); err != nil {
				return err
			}
		case "sales_rep_id":
			if err := h.checkOwnRow(ctx, "Employee", value, tenantID, companyID, "the sales rep must be an employee of this company", nil); err != nil {
				return err
			}
		case "payment_terms":
			if !salessettings.IsPaymentTerms(value) {
				return apperr.Validation("payment terms must be one of: immediate, net_7, net_15, net_30, net_45, net_60, net_90")
			}
		}
	}
	return nil
}

// checkOwnRow refuses, with message, a reference to a row that is not this
// company's or that ok (when given) turns down.
func (h salesDocumentHooks) checkOwnRow(ctx context.Context, entity, id, tenantID, companyID, message string, ok func(map[string]any) bool) error {
	row, err := h.port().Get(ctx, entity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if row == nil || conv.AsString(row["tenant_id"]) != tenantID || conv.AsString(row["company_id"]) != companyID || (ok != nil && !ok(row)) {
		return apperr.Validation(message)
	}
	return nil
}
