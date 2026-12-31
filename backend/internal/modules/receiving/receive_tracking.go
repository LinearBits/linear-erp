package receiving

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// lineTracking is how a product (or its variant) is tracked; sales reads the
// same flags (product OR variant) when it takes serials and batches. Name is
// the product's own.
type lineTracking struct {
	Serial, Batch bool
	Name          string
}

// productKey names a product and variant.
type productKey struct{ ProductID, VariantID string }

// checkTracking validates the serial numbers and batches of a receipt's lines
// against how each product is tracked, normalizing them in place: a
// serial-tracked line needs a whole quantity and exactly that many distinct
// serial numbers (and no batch); a batch-tracked line needs its batch number
// and optionally an expiry date; an untracked line sends neither.
func checkTracking(lines []receiptLine, tracked map[productKey]lineTracking) error {
	seen := map[string]bool{}
	for i := range lines {
		l := &lines[i]
		t := tracked[productKey{l.ProductID, l.VariantID}]
		// A quick receipt names no product: its bill and receipt read the catalog's name.
		if l.ProductName == "" {
			l.ProductName = t.Name
		}
		name := l.ProductName
		if name == "" {
			name = "product " + l.ProductID
		}
		sel := plugincaps.TrackedSelection{
			Serials: l.SerialNumbers, BatchNumber: l.BatchNumber, ExpiryDate: l.ExpiryDate, Quantity: l.Quantity,
		}
		if err := plugincaps.ValidateTrackedSelection(plugincaps.TrackingFlags{
			Serial: t.Serial, Batch: t.Batch, Name: name,
		}, &sel, plugincaps.TrackingValidateOptions{Exclusive: true}); err != nil {
			return err
		}
		l.SerialNumbers, l.BatchNumber, l.ExpiryDate = sel.Serials, sel.BatchNumber, sel.ExpiryDate
		for _, sn := range l.SerialNumbers {
			if seen[sn] {
				return apperr.Validation("serial number " + sn + " is entered twice")
			}
			seen[sn] = true
		}
	}
	return nil
}

// recordTracking checks the lines' serials and batches and, in the receipt's
// transaction, registers each serial number as available in the receiving
// warehouse, so the goods can be sold with them. The batches come in with the
// receipt's stock lines.
func (r *receiver) recordTracking(ctx context.Context, scope receiptScope, head receiptHead, lines []receiptLine) error {
	keys := make([]productKey, 0, len(lines))
	for _, l := range lines {
		keys = append(keys, productKey{l.ProductID, l.VariantID})
	}
	tracked, err := r.receipts.ProductTracking(ctx, scope, keys)
	if err != nil {
		return err
	}
	if err := checkTracking(lines, tracked); err != nil {
		return err
	}
	var serials []string
	for _, l := range lines {
		serials = append(serials, l.SerialNumbers...)
	}
	if len(serials) > 0 {
		taken, err := r.receipts.ExistingSerials(ctx, scope, serials)
		if err != nil {
			return err
		}
		if len(taken) > 0 {
			return apperr.Conflict("serial number(s) already registered: " + strings.Join(taken, ", "))
		}
	}
	return r.receipts.RecordTracking(ctx, scope, head, lines)
}
