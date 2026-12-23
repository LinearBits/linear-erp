package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

// referenceFields are what the document names besides its customer and lines:
// who sold it and, on an order, where it ships from and what its invoices fall
// due by.
func (d salesDocument) referenceFields() []string {
	if d.entity == entitySalesOrder {
		return []string{"warehouse_id", salesperson.Field, "payment_terms"}
	}
	return []string{salesperson.Field}
}

func anyKey(patch map[string]any, fields []string) bool {
	for _, f := range fields {
		if _, ok := patch[f]; ok {
			return true
		}
	}
	return false
}

// checkReferences checks the reference fields patch changes on a quotation or
// a sales order (stored is nil for a new one). The warehouse is fixed once the
// order's goods are set aside in it; the order's deliveries and invoices can
// still name another.
func (h salesDocumentHooks) checkReferences(ctx context.Context, tenantID, companyID string, stored, patch map[string]any) error {
	changed := entitypolicy.ChangedFields(stored, patch, h.doc.referenceFields())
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
		case salesperson.Field:
			if _, err := salesperson.Check(ctx, h.port(), tenantID, companyID, value); err != nil {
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
