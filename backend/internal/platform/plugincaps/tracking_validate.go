package plugincaps

import (
	"fmt"
	"math"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const trackingEpsilon = 1e-6

// TrackingFlags says whether a product (or its variant) is serial- or
// batch-tracked.
type TrackingFlags struct {
	Serial bool
	Batch  bool
	Name   string
}

// TrackedSelection is the serials/batch a stock line names.
type TrackedSelection struct {
	Serials     []string
	BatchNumber string
	ExpiryDate  string
	Quantity    float64
}

// TrackingValidateOptions tunes shared serial/batch checks. Exclusive is
// receiving's rule: a serial-tracked line must not send a batch, and a
// batch-tracked line must not send serials. Inventory allows both on one
// product.
type TrackingValidateOptions struct {
	Exclusive bool
}

// ValidateTrackedSelection normalizes sel and checks it matches flags:
// one serial per whole unit when serial-tracked, a batch when batch-tracked,
// and neither when untracked.
func ValidateTrackedSelection(flags TrackingFlags, sel *TrackedSelection, opts TrackingValidateOptions) error {
	if sel == nil {
		return apperr.Validation("tracked line is required")
	}
	if math.IsNaN(sel.Quantity) || math.IsInf(sel.Quantity, 0) {
		return apperr.Validation("tracked quantity must be finite")
	}
	name := strings.TrimSpace(flags.Name)
	if name == "" {
		name = "product"
	}
	if opts.Exclusive && flags.Serial {
		for _, sn := range sel.Serials {
			if strings.TrimSpace(sn) == "" {
				return apperr.Validation(name + ": a serial number is blank")
			}
		}
	}
	serials, err := uniqueSerials(sel.Serials)
	if err != nil {
		return err
	}
	sel.Serials = serials
	sel.BatchNumber = strings.TrimSpace(sel.BatchNumber)
	sel.ExpiryDate = strings.TrimSpace(sel.ExpiryDate)
	qty := math.Abs(sel.Quantity)
	if opts.Exclusive && !flags.Serial && !flags.Batch {
		if len(sel.Serials) > 0 || sel.BatchNumber != "" || sel.ExpiryDate != "" {
			return apperr.Validation(name + " does not track serial numbers or batches")
		}
		return nil
	}
	switch {
	case flags.Serial:
		if opts.Exclusive && (sel.BatchNumber != "" || sel.ExpiryDate != "") {
			return apperr.Validation(name + " is serial-tracked: send serial_numbers, not a batch")
		}
		if math.Abs(qty-math.Round(qty)) > trackingEpsilon || float64(len(sel.Serials)) != math.Round(qty) {
			if opts.Exclusive && math.Abs(qty-math.Round(qty)) > trackingEpsilon {
				return apperr.Validation(name + " is serial-tracked: its quantity must be a whole number")
			}
			if opts.Exclusive {
				return apperr.Validation(fmt.Sprintf("%s is serial-tracked: enter %v serial numbers (got %d)", name, qty, len(sel.Serials)))
			}
			return apperr.Validation(fmt.Sprintf("%s is serial-tracked: name %v serial number(s) (got %d)", name, qty, len(sel.Serials)))
		}
		for _, sn := range sel.Serials {
			if sn == "" {
				return apperr.Validation(name + ": a serial number is blank")
			}
		}
	case len(sel.Serials) > 0:
		if opts.Exclusive && flags.Batch {
			return apperr.Validation(name + " is batch-tracked: send batch_number, not serial_numbers")
		}
		return apperr.Validation(name + " is not serial-tracked; remove the serial numbers")
	}
	switch {
	case flags.Batch && sel.BatchNumber == "":
		if opts.Exclusive {
			return apperr.Validation(name + " is batch-tracked: enter its batch number")
		}
		return apperr.Validation(name + " is batch-tracked: name the batch")
	case !flags.Batch && sel.BatchNumber != "":
		return apperr.Validation(name + " is not batch-tracked; remove the batch number")
	}
	if sel.ExpiryDate != "" {
		if _, err := time.Parse("2006-01-02", sel.ExpiryDate); err != nil {
			if opts.Exclusive {
				return apperr.Validation(name + ": expiry_date must be a date (YYYY-MM-DD)")
			}
			return apperr.Validation("expiry_date must be YYYY-MM-DD")
		}
	}
	if !flags.Serial && !flags.Batch && (len(sel.Serials) > 0 || sel.BatchNumber != "" || sel.ExpiryDate != "") {
		return apperr.Validation(name + " does not track serial numbers or batches")
	}
	return nil
}

func uniqueSerials(serials []string) ([]string, error) {
	out := make([]string, 0, len(serials))
	seen := map[string]bool{}
	for _, sn := range serials {
		sn = strings.TrimSpace(sn)
		if sn == "" {
			continue
		}
		if seen[sn] {
			return nil, apperr.Validation("serial number " + sn + " is entered twice")
		}
		seen[sn] = true
		out = append(out, sn)
	}
	return out, nil
}
