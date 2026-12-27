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
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Serial and batch records follow every stock change of a tracked product: the
// document that moves stock names the serials or batches it moves. Batches move
// with the stock line that names them (batch_stock.go). Serials are moved by
// the document's own flow: goods receipts create them, sales and returns (sales
// module) and supplier returns (receiving) take them, and the inventory
// documents below move theirs.
const (
	serialAvailable  = "available"
	serialInTransit  = "in_transit"
	serialWrittenOff = "written_off"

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

// lockSerials locks the company's serial rows by serial number. A document
// locks all of its serials at once, before any stock.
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

// saveSerial changes a serial number, for workflows to hear. No rule on serial
// numbers is asked: they follow from the document that moves the goods, which
// was judged itself, and a sale made offline has happened.
func (s *DefaultService) saveSerial(ctx context.Context, row, patch map[string]any) error {
	id := conv.AsString(row["id"])
	saved, err := s.Repo().Update(ctx, "SerialNumber", id, patch)
	if err != nil {
		return fmt.Errorf("update serial number %s: %w", conv.AsString(row["serial"]), err)
	}
	return crud.PublishUpdated(rulehooks.Settled(ctx), "SerialNumber", id, row, saved)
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
		if err := s.saveSerial(ctx, row, map[string]any{"status": status, "updated_at": now}); err != nil {
			return err
		}
	}
	return nil
}

// checkSerialAvailable refuses a serial that is not an available unit of the
// line's product (and variant) in the line's warehouse. One whose warehouse
// was never recorded is taken as being there, as the till does.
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
	case conv.AsString(row["warehouse_id"]) != "" && conv.AsString(row["warehouse_id"]) != m.warehouseID:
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
	rows, err := s.Repo().ListData(ctx, "Batch", batchFilter(resolved, m.productID, m.batchNumber), 1, 0)
	if err != nil {
		return "", fmt.Errorf("find batch %s: %w", m.batchNumber, err)
	}
	if len(rows) == 0 {
		return "", apperr.Validation("batch " + m.batchNumber + " is not registered")
	}
	id := conv.AsString(rows[0]["id"])
	have, err := batchUnitsAt(ctx, resolved, m.productID, batchPlace{id, m.variantID, m.warehouseID}, conv.ToFloat64(rows[0]["quantity"]))
	if err != nil {
		return "", err
	}
	if have+trackingEpsilon < math.Abs(m.delta) {
		return "", apperr.Validation(fmt.Sprintf("batch %s has only %v unit(s) in this warehouse, %v requested", m.batchNumber, have, math.Abs(m.delta)))
	}
	return id, nil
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
		if err := s.saveSerial(ctx, row, map[string]any{"status": status, "warehouse_id": warehouseID, "updated_at": now}); err != nil {
			return err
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
			saved, err := s.Repo().Create(ctx, "SerialNumber", data)
			if err != nil {
				return fmt.Errorf("register serial number %s: %w", sn, err)
			}
			if err := crud.PublishCreated(rulehooks.Settled(ctx), "SerialNumber", conv.AsString(data["id"]), saved); err != nil {
				return err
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
		if err := s.saveSerial(ctx, row, map[string]any{"status": serialAvailable, "warehouse_id": m.warehouseID, "updated_at": now}); err != nil {
			return err
		}
	}
	return nil
}

func batchFilter(resolved tenant.ResolvedScope, productID, batchNumber string) map[string]any {
	return map[string]any{
		"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "product_id": productID, "batch_number": batchNumber,
	}
}

// lockBatch locks the product's batch row (nil when it does not exist).
func (s *DefaultService) lockBatch(ctx context.Context, resolved tenant.ResolvedScope, productID, batchNumber string) (map[string]any, error) {
	rows, _, err := s.Repo().ListForUpdate(ctx, "Batch", batchFilter(resolved, productID, batchNumber), 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock batch %s: %w", batchNumber, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// adjustSerials moves the serials of an adjusted line: a decrease writes them
// off, an increase registers or recovers them.
func (s *DefaultService) adjustSerials(ctx context.Context, resolved tenant.ResolvedScope, m trackedMove, source string, now time.Time) error {
	if m.delta < 0 {
		return s.takeSerials(ctx, resolved, m, serialWrittenOff, now)
	}
	return s.putSerials(ctx, resolved, m, "", source, now)
}

// batches is the line's batch as its stock movement carries it.
func (m trackedMove) batches() []plugincaps.StockBatch {
	if m.batchNumber == "" {
		return nil
	}
	return []plugincaps.StockBatch{{BatchNumber: m.batchNumber, Quantity: math.Abs(m.delta), ExpiryDate: m.expiryDate}}
}
