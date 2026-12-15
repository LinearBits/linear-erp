package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Serial and batch records follow every stock change of a tracked product:
// goods receipts create them, sales and returns (sales module) and supplier
// returns (receiving) take them, and the inventory documents below name the
// serials or batch they move. Batches are per company and product (not per
// warehouse), so a transfer only checks its batch.
const (
	serialAvailable  = "available"
	serialInTransit  = "in_transit"
	serialWrittenOff = "written_off"

	batchActive   = "active"
	batchDepleted = "depleted"

	trackingEpsilon = 1e-6
)

type productTracking struct {
	serial bool
	batch  bool
	name   string
}

// trackingOf reads whether the product (or its variant) is serial- or
// batch-tracked.
func (s *DefaultService) trackingOf(ctx context.Context, productID, variantID string) (productTracking, error) {
	row, err := s.Repo().Get(ctx, "Product", productID)
	if err != nil && !apperr.IsNotFound(err) {
		return productTracking{}, err
	}
	var t productTracking
	if row != nil {
		t.serial, _ = row["track_serial_numbers"].(bool)
		t.batch, _ = row["track_batches"].(bool)
		t.name = conv.AsString(row["name"])
	}
	if variantID != "" {
		v, err := s.Repo().Get(ctx, "ProductVariant", variantID)
		if err != nil && !apperr.IsNotFound(err) {
			return productTracking{}, err
		}
		if v != nil {
			if on, _ := v["track_serial_numbers"].(bool); on {
				t.serial = true
			}
			if on, _ := v["track_batches"].(bool); on {
				t.batch = true
			}
		}
	}
	if t.name == "" {
		t.name = productID
	}
	return t, nil
}

// trackedMove is one tracked line of a stock document: the serials or the
// batch its quantity moves.
type trackedMove struct {
	productID   string
	variantID   string
	warehouseID string
	delta       float64
	serials     []string
	batchNumber string
	expiryDate  string
}

func cleanSerials(serials []string) ([]string, error) {
	out := make([]string, 0, len(serials))
	seen := map[string]bool{}
	for _, sn := range serials {
		sn = strings.TrimSpace(sn)
		if sn == "" {
			continue
		}
		if seen[sn] {
			return nil, apperr.Validation("serial number " + sn + " is listed twice")
		}
		seen[sn] = true
		out = append(out, sn)
	}
	return out, nil
}

// CheckNewSerials refuses a serial number that holds a comma. A stock movement
// lists the serials it carried joined by ", ", so such a serial could not be
// told from two. It guards registration only: a serial already in stock stays
// sellable and can be written off.
func CheckNewSerials(serials []string) error {
	for _, sn := range serials {
		if strings.Contains(sn, ",") {
			return apperr.Validation("serial number " + sn + " contains a comma; a serial number cannot contain one")
		}
	}
	return nil
}

// checkTrackedSelection validates that a line names what it moves: one serial
// per unit for a serial-tracked product, a batch for a batch-tracked one, and
// nothing for an untracked product. An increase registers its serials, so it
// also passes CheckNewSerials.
func (s *DefaultService) checkTrackedSelection(ctx context.Context, m *trackedMove) (productTracking, error) {
	t, err := s.trackingOf(ctx, m.productID, m.variantID)
	if err != nil {
		return t, err
	}
	m.batchNumber = strings.TrimSpace(m.batchNumber)
	sel := plugincaps.TrackedSelection{
		Serials: m.serials, BatchNumber: m.batchNumber, ExpiryDate: m.expiryDate, Quantity: math.Abs(m.delta),
	}
	if err := plugincaps.ValidateTrackedSelection(plugincaps.TrackingFlags{
		Serial: t.serial, Batch: t.batch, Name: t.name,
	}, &sel, plugincaps.TrackingValidateOptions{}); err != nil {
		return t, err
	}
	m.serials, m.batchNumber, m.expiryDate = sel.Serials, sel.BatchNumber, sel.ExpiryDate
	if t.serial && m.delta > 0 {
		if err := CheckNewSerials(m.serials); err != nil {
			return t, err
		}
	}
	return t, nil
}

// lockSerials locks the company's serial rows by serial number.
func (s *DefaultService) lockSerials(ctx context.Context, resolved tenant.ResolvedScope, serials []string) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	if len(serials) == 0 {
		return out, nil
	}
	sorted := append([]string(nil), serials...)
	sort.Strings(sorted)
	// A line of more than 500 units names more serials than one $in list takes.
	for start := 0; start < len(sorted); start += valuationIDChunk {
		chunk := sorted[start:min(start+valuationIDChunk, len(sorted))]
		rows, _, err := s.Repo().ListForUpdate(ctx, "SerialNumber", map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "serial": map[string]any{"$in": chunk},
		}, int32(len(chunk)+1), 0)
		if err != nil {
			return nil, fmt.Errorf("lock serial numbers: %w", err)
		}
		for _, row := range rows {
			out[conv.AsString(row["serial"])] = row
		}
	}
	return out, nil
}

func serialState(row map[string]any) string {
	return strings.ToLower(strings.TrimSpace(conv.AsString(row["status"])))
}

// takeSerials moves serials that are available in the line's warehouse to the
// given status (a write-off, or in transit on a shipped transfer).
func (s *DefaultService) takeSerials(ctx context.Context, resolved tenant.ResolvedScope, m trackedMove, status string, now time.Time) error {
	rows, err := s.lockSerials(ctx, resolved, m.serials)
	if err != nil {
		return err
	}
	for _, sn := range m.serials {
		row := rows[sn]
		if err := checkSerialAvailable(sn, row, m); err != nil {
			return err
		}
		if _, err := s.Repo().Update(ctx, "SerialNumber", conv.AsString(row["id"]), map[string]any{
			"status": status, "updated_at": now,
		}); err != nil {
			return fmt.Errorf("update serial number %s: %w", sn, err)
		}
	}
	return nil
}

// checkSerialAvailable refuses a serial that is not an available unit of the
// line's product (and variant) in the line's warehouse.
func checkSerialAvailable(sn string, row map[string]any, m trackedMove) error {
	switch {
	case row == nil:
		return apperr.Validation("serial number " + sn + " is not registered")
	case conv.AsString(row["product_id"]) != m.productID:
		return apperr.Validation("serial number " + sn + " belongs to another product")
	case m.variantID != "" && conv.AsString(row["product_variant_id"]) != "" && conv.AsString(row["product_variant_id"]) != m.variantID:
		return apperr.Validation("serial number " + sn + " belongs to another variant")
	case serialState(row) != serialAvailable:
		return apperr.Validation(fmt.Sprintf("serial number %s is not available (status %s)", sn, serialState(row)))
	case conv.AsString(row["warehouse_id"]) != m.warehouseID:
		return apperr.Validation("serial number " + sn + " is not in this warehouse")
	}
	return nil
}

// checkTrackedAvailable checks, without moving anything, that the line's
// serials are available in its warehouse and its batch holds the quantity.
// It returns the batch id of a batch-tracked line.
func (s *DefaultService) checkTrackedAvailable(ctx context.Context, resolved tenant.ResolvedScope, t productTracking, m trackedMove) (string, error) {
	if t.serial {
		rows, err := s.lockSerials(ctx, resolved, m.serials)
		if err != nil {
			return "", err
		}
		for _, sn := range m.serials {
			if err := checkSerialAvailable(sn, rows[sn], m); err != nil {
				return "", err
			}
		}
	}
	if !t.batch {
		return "", nil
	}
	row, err := s.lockBatch(ctx, resolved, m.productID, m.batchNumber)
	if err != nil {
		return "", err
	}
	if row == nil {
		return "", apperr.Validation("batch " + m.batchNumber + " is not registered")
	}
	if have := conv.ToFloat64(row["quantity"]); have+trackingEpsilon < math.Abs(m.delta) {
		return "", apperr.Validation(fmt.Sprintf("batch %s has only %v unit(s), %v requested", m.batchNumber, have, math.Abs(m.delta)))
	}
	return conv.AsString(row["id"]), nil
}

// moveInTransitSerials settles serials shipped on a transfer: they arrive
// (available) or are written off, in the given warehouse.
func (s *DefaultService) moveInTransitSerials(ctx context.Context, resolved tenant.ResolvedScope, productID string, serials []string, status, warehouseID string, now time.Time) error {
	rows, err := s.lockSerials(ctx, resolved, serials)
	if err != nil {
		return err
	}
	for _, sn := range serials {
		row := rows[sn]
		switch {
		case row == nil:
			return apperr.Validation("serial number " + sn + " is not registered")
		case conv.AsString(row["product_id"]) != productID:
			return apperr.Validation("serial number " + sn + " belongs to another product")
		case serialState(row) != serialInTransit:
			return apperr.Validation(fmt.Sprintf("serial number %s is not in transit (status %s)", sn, serialState(row)))
		}
		if _, err := s.Repo().Update(ctx, "SerialNumber", conv.AsString(row["id"]), map[string]any{
			"status": status, "warehouse_id": warehouseID, "updated_at": now,
		}); err != nil {
			return fmt.Errorf("update serial number %s: %w", sn, err)
		}
	}
	return nil
}

// putSerials makes serials available in the line's warehouse: new ones are
// registered, written-off ones are found again, and (on a transfer) in-transit
// ones arrive. Any other state is refused.
func (s *DefaultService) putSerials(ctx context.Context, resolved tenant.ResolvedScope, m trackedMove, from string, source string, now time.Time) error {
	rows, err := s.lockSerials(ctx, resolved, m.serials)
	if err != nil {
		return err
	}
	for _, sn := range m.serials {
		row := rows[sn]
		if row == nil {
			if from != "" {
				return apperr.Validation("serial number " + sn + " is not registered")
			}
			data := map[string]any{
				"id": uuid.New().String(), "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
				"product_id": m.productID, "warehouse_id": m.warehouseID, "serial": sn, "status": serialAvailable,
				"notes": source, "created_at": now, "updated_at": now,
			}
			if m.variantID != "" {
				data["product_variant_id"] = m.variantID
			}
			if _, err := s.Repo().Create(ctx, "SerialNumber", data); err != nil {
				return fmt.Errorf("register serial number %s: %w", sn, err)
			}
			continue
		}
		if conv.AsString(row["product_id"]) != m.productID {
			return apperr.Validation("serial number " + sn + " belongs to another product")
		}
		want := from
		if want == "" {
			want = serialWrittenOff
		}
		if serialState(row) != want {
			return apperr.Validation(fmt.Sprintf("serial number %s is already registered (status %s)", sn, serialState(row)))
		}
		if _, err := s.Repo().Update(ctx, "SerialNumber", conv.AsString(row["id"]), map[string]any{
			"status": serialAvailable, "warehouse_id": m.warehouseID, "updated_at": now,
		}); err != nil {
			return fmt.Errorf("update serial number %s: %w", sn, err)
		}
	}
	return nil
}

// lockBatch locks the product's batch row (nil when it does not exist).
func (s *DefaultService) lockBatch(ctx context.Context, resolved tenant.ResolvedScope, productID, batchNumber string) (map[string]any, error) {
	rows, _, err := s.Repo().ListForUpdate(ctx, "Batch", map[string]any{
		"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "product_id": productID, "batch_number": batchNumber,
	}, 2, 0)
	if err != nil {
		return nil, fmt.Errorf("lock batch %s: %w", batchNumber, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// moveBatch applies delta to the batch: a decrease needs the quantity (a
// write-off may take from an expired batch), an increase adds to it or
// registers it.
func (s *DefaultService) moveBatch(ctx context.Context, resolved tenant.ResolvedScope, m trackedMove, now time.Time) error {
	row, err := s.lockBatch(ctx, resolved, m.productID, m.batchNumber)
	if err != nil {
		return err
	}
	expiry := strings.TrimSpace(m.expiryDate)
	if expiry != "" {
		if _, err := time.Parse(time.DateOnly, expiry); err != nil {
			return apperr.Validation("expiry_date must be YYYY-MM-DD")
		}
		if previous := conv.AsString(row["expiry_date"]); previous != "" && !strings.HasPrefix(previous, expiry) {
			return apperr.Conflict(fmt.Sprintf("batch %s already expires on %s", m.batchNumber, previous))
		}
	}
	if row == nil {
		if m.delta < 0 {
			return apperr.Validation("batch " + m.batchNumber + " is not registered")
		}
		data := map[string]any{
			"id": uuid.New().String(), "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
			"product_id": m.productID, "batch_number": m.batchNumber, "quantity": m.delta, "status": batchActive,
			"created_at": now, "updated_at": now,
		}
		if expiry != "" {
			data["expiry_date"] = expiry
		}
		if _, err := s.Repo().Create(ctx, "Batch", data); err != nil {
			return fmt.Errorf("register batch %s: %w", m.batchNumber, err)
		}
		return nil
	}
	qty := conv.ToFloat64(row["quantity"])
	next := qty + m.delta
	if next < -trackingEpsilon {
		return apperr.Validation(fmt.Sprintf("batch %s has only %v unit(s), %v requested", m.batchNumber, qty, -m.delta))
	}
	if next < trackingEpsilon {
		next = 0
	}
	update := map[string]any{"quantity": next, "updated_at": now}
	if expiry != "" && row["expiry_date"] == nil {
		update["expiry_date"] = expiry
	}

	switch status := strings.ToLower(conv.AsString(row["status"])); {
	case next == 0:
		update["status"] = batchDepleted
	case m.delta > 0 && status == batchDepleted:
		update["status"] = batchActive
	}
	if _, err := s.Repo().Update(ctx, "Batch", conv.AsString(row["id"]), update); err != nil {
		return fmt.Errorf("update batch %s: %w", m.batchNumber, err)
	}
	return nil
}

// applyTrackedMove moves the serials or batch of an adjustment-like line
// (adjustment, count variance, transfer loss): a decrease writes serials off,
// an increase registers or recovers them; the batch moves by delta.
func (s *DefaultService) applyTrackedMove(ctx context.Context, resolved tenant.ResolvedScope, t productTracking, m trackedMove, source string, now time.Time) error {
	if t.serial {
		if m.delta < 0 {
			if err := s.takeSerials(ctx, resolved, m, serialWrittenOff, now); err != nil {
				return err
			}
		} else if err := s.putSerials(ctx, resolved, m, "", source, now); err != nil {
			return err
		}
	}
	if t.batch {
		return s.moveBatch(ctx, resolved, m, now)
	}
	return nil
}
