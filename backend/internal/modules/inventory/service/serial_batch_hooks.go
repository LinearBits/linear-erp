package service

import (
	"context"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Serial numbers and batches are recorded by goods receipts and consumed by
// sales and returns (each in its own stock transaction); on the entity API
// only their descriptive fields are editable.
var (
	serialNumberEditableFields = fieldSet("notes", "warranty_start", "warranty_end")
	batchEditableFields        = fieldSet("expiry_date")
	// Fields a generic write carries along that are not the record's data.
	genericWriteBookkeepingFields = fieldSet("id", "tenant_id", "company_id", "created_at", "updated_at", "version", "is_rollback")
)

func fieldSet(fields ...string) map[string]bool {
	out := make(map[string]bool, len(fields))
	for _, f := range fields {
		out[f] = true
	}
	return out
}

func receiptOwnedCreateHook(label string) func(context.Context, map[string]any) error {
	return func(context.Context, map[string]any) error {
		return apperr.Validation(label + " are recorded by goods receipts")
	}
}

func receiptOwnedDeleteHook(label string) func(context.Context, string) error {
	return func(context.Context, string) error {
		return apperr.Validation(label + " are part of the stock ledger and cannot be deleted")
	}
}

// editableFieldsUpdateHook refuses a patch that changes any field other than
// the editable ones (an unchanged echo passes).
func editableFieldsUpdateHook(repo plugincaps.CRUDPort, entity string, editable map[string]bool) func(context.Context, string, map[string]any) error {
	return func(ctx context.Context, id string, data map[string]any) error {
		stored, err := repo.Get(ctx, entity, id)
		if err != nil || stored == nil {
			return err
		}
		var locked []string
		for field, value := range data {
			if editable[field] || genericWriteBookkeepingFields[field] || sameFieldValue(value, stored[field]) {
				continue
			}
			locked = append(locked, field)
		}
		if len(locked) == 0 {
			return nil
		}
		sort.Strings(locked)
		allowed := make([]string, 0, len(editable))
		for f := range editable {
			allowed = append(allowed, f)
		}
		sort.Strings(allowed)
		return apperr.Validation(strings.Join(locked, ", ") + " cannot be edited; only " + strings.Join(allowed, ", ") + " can")
	}
}

// refuseTrackedLines refuses a stock change the serial and batch records
// cannot follow: a count variance does not name the serials or batches it
// moves, so for a serial- or batch-tracked product (or variant) those
// quantities would drift from their serial and batch rows. Such stock is
// corrected with an adjustment that names its serials or batch.
func (s *DefaultService) refuseTrackedLines(ctx context.Context, action string, lines []types.StockUpdateItem) error {
	return s.refuseTracked(ctx, lines, action+" cannot say which serials or batches move; post a stock adjustment that names them")
}

// refuseTracked refuses the first line of a serial- or batch-tracked product
// (or variant), saying why.
func (s *DefaultService) refuseTracked(ctx context.Context, lines []types.StockUpdateItem, why string) error {
	seen := map[types.StockKey]bool{}
	for _, l := range lines {
		key := types.StockKey{ProductID: l.ProductID, VariantID: l.VariantID}
		if l.ProductID == "" || seen[key] {
			continue
		}
		seen[key] = true
		t, err := s.trackingOf(ctx, l.ProductID, l.VariantID)
		if err != nil {
			return err
		}
		if t.serial || t.batch {
			return apperr.Validation(t.name + " is serial- or batch-tracked: " + why)
		}
	}
	return nil
}
