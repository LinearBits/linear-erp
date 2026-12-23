package sales

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const quotationEntity = "Quotation"

// quotationDrafts starts quotations for other modules.
type quotationDrafts struct {
	records *entityaccess.Service
	authz   plugincaps.AuthorizationPort
}

// NewQuotationDrafts returns the port that starts quotations for other modules.
func NewQuotationDrafts(deps pluginkit.ServiceDeps) plugincaps.QuotationDraftPort {
	return quotationDrafts{records: entityaccess.FromDeps(deps), authz: pluginkit.AuthorizationFromRegistry(deps.Registry)}
}

func (q quotationDrafts) DraftQuotation(ctx context.Context, draft plugincaps.QuotationDraft) (plugincaps.QuotationRef, error) {
	if err := entityaccess.CheckPermission(ctx, q.authz, quotationEntity, plugincaps.ActionCreate); err != nil {
		return plugincaps.QuotationRef{}, err
	}
	row, err := q.records.Create(ctx, quotationEntity, map[string]any{
		"customer_id": draft.CustomerID, "notes": draft.Notes, "items": []any{},
	})
	if err != nil {
		return plugincaps.QuotationRef{}, err
	}
	return plugincaps.QuotationRef{ID: conv.AsString(row["id"]), Number: conv.AsString(row["quotation_number"])}, nil
}
