package receiving

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// lockedReceipt is a posted goods receipt locked for a return.
type lockedReceipt struct {
	receiptHead
	Status  string
	Lines   []receiptLine
	Returns []supplierReturn
}

// supplierReturn is one return of a receipt's goods, kept on the receipt
// (raw_payload.supplier_returns) so a retry finds it.
type supplierReturn struct {
	ID           string         `json:"id"`
	Date         string         `json:"date"`
	Value        float64        `json:"value"`
	Replace      bool           `json:"replace,omitempty"`
	Reason       string         `json:"reason,omitempty"`
	BillID       string         `json:"bill_id,omitempty"`
	CreditNoteID string         `json:"credit_note_id,omitempty"`
	OrderStatus  string         `json:"purchase_order_status,omitempty"`
	Lines        []returnedLine `json:"lines"`
}

// returnedLine is the part of receipt line Line a return sent back; Value is
// what the receipt accrued for it, in the company currency.
type returnedLine struct {
	Line          int      `json:"line"`
	Quantity      float64  `json:"quantity"`
	Value         float64  `json:"value"`
	SerialNumbers []string `json:"serial_numbers,omitempty"`
}

// receiptBillDoc is the receipt's supplier bill as a return reads it.
type receiptBillDoc struct {
	ID, Status, Currency, SupplierID string
	ExchangeRate, Subtotal, Total    float64
	Items                            []map[string]any
}

// ReceiptOrderID is the purchase order a receipt was received against, read
// without a lock so the order can be locked first.
func (s *postgresGoodsReceiptStore) ReceiptOrderID(ctx context.Context, scope receiptScope, receiptID string) (string, error) {
	var orderID string
	err := s.q(ctx).QueryRow(ctx, `SELECT COALESCE(purchase_order_id, '') FROM goods_receipts
		WHERE id = $1 AND tenant_id::text = $2 AND company_id = $3 AND deleted_at IS NULL`,
		receiptID, scope.TenantID, scope.CompanyID).Scan(&orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("goods_receipt", receiptID)
	}
	if err != nil {
		return "", fmt.Errorf("read goods receipt: %w", err)
	}
	return orderID, nil
}

func (s *postgresGoodsReceiptStore) LockReceipt(ctx context.Context, scope receiptScope, receiptID string) (lockedReceipt, error) {
	var out lockedReceipt
	var items, payload []byte
	var receivedAt *time.Time
	err := s.q(ctx).QueryRow(ctx, `SELECT id, LOWER(COALESCE(status, '')), COALESCE(purchase_order_id, ''), COALESCE(po_number, ''),
			COALESCE(warehouse_id, ''), COALESCE(supplier_id, ''), COALESCE(supplier_name, ''), COALESCE(receipt_number, ''),
			COALESCE(currency, ''), COALESCE(receipt_date, received_at), COALESCE(items, '[]'::jsonb), COALESCE(raw_payload, '{}'::jsonb)
		FROM goods_receipts
		WHERE id = $1 AND tenant_id::text = $2 AND company_id = $3 AND deleted_at IS NULL
		FOR UPDATE`, receiptID, scope.TenantID, scope.CompanyID).Scan(
		&out.ID, &out.Status, &out.PurchaseOrderID, &out.PurchaseOrderNumber, &out.WarehouseID, &out.SupplierID,
		&out.SupplierName, &out.Number, &out.Currency, &receivedAt, &items, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, apperr.NotFound("goods_receipt", receiptID)
	}
	if err != nil {
		return out, fmt.Errorf("lock goods receipt: %w", err)
	}
	if receivedAt != nil {
		out.ReceivedAt = *receivedAt
	}
	if err := json.Unmarshal(items, &out.Lines); err != nil {
		return out, fmt.Errorf("decode goods receipt lines: %w", err)
	}
	var stored struct {
		Returns []supplierReturn `json:"supplier_returns"`
	}
	if err := json.Unmarshal(payload, &stored); err != nil {
		return out, fmt.Errorf("decode goods receipt returns: %w", err)
	}
	out.Returns = stored.Returns
	return out, nil
}

// RecordReturn stores the receipt's lines with what has gone back and adds
// the return to the receipt's list.
func (s *postgresGoodsReceiptStore) RecordReturn(ctx context.Context, scope receiptScope, receiptID string, lines []receiptLine, ret supplierReturn) error {
	items, err := json.Marshal(lines)
	if err != nil {
		return fmt.Errorf("encode goods receipt lines: %w", err)
	}
	entry, err := json.Marshal([]supplierReturn{ret})
	if err != nil {
		return fmt.Errorf("encode supplier return: %w", err)
	}
	tag, err := s.q(ctx).Exec(ctx, `UPDATE goods_receipts
		SET items = $4::jsonb,
			raw_payload = jsonb_set(COALESCE(raw_payload, '{}'::jsonb), '{supplier_returns}',
				COALESCE(raw_payload->'supplier_returns', '[]'::jsonb) || $5::jsonb),
			updated_at = NOW(), version = COALESCE(version, 0) + 1
		WHERE id = $1 AND tenant_id::text = $2 AND company_id = $3 AND deleted_at IS NULL`,
		receiptID, scope.TenantID, scope.CompanyID, items, entry)
	if err != nil {
		return fmt.Errorf("record supplier return: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperr.Conflict("goods receipt changed while returning")
	}
	return nil
}

func (s *postgresGoodsReceiptStore) ReturnReceipt(ctx context.Context, scope receiptScope, returnID, exceptReceiptID string) (string, error) {
	var number string
	err := s.q(ctx).QueryRow(ctx, `SELECT COALESCE(NULLIF(receipt_number, ''), id) FROM goods_receipts
		WHERE tenant_id::text = $1 AND company_id = $2 AND id <> $3 AND deleted_at IS NULL
			AND raw_payload->'supplier_returns' @> jsonb_build_array(jsonb_build_object('id', $4::text))
		LIMIT 1`, scope.TenantID, scope.CompanyID, exceptReceiptID, returnID).Scan(&number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("look up supplier return: %w", err)
	}
	return number, nil
}

func (s *postgresGoodsReceiptStore) ReturnPurchaseOrderReceipt(ctx context.Context, scope receiptScope, purchaseOrderID string, returned map[string]float64) (string, error) {
	if s.purchasing == nil {
		return "", apperr.ServiceUnavailable("purchasing receive is unavailable")
	}
	return s.purchasing.ReturnPurchaseOrderReceipt(ctx, scope.TenantID, scope.CompanyID, purchaseOrderID, returned)
}

func (s *postgresGoodsReceiptStore) invoiceService() crud.Service {
	return crud.Get("Invoice")
}

// ReceiptBill is the receipt's own supplier bill; found is false when the
// receipt left none or finance is off.
func (s *postgresGoodsReceiptStore) ReceiptBill(ctx context.Context, scope receiptScope, receiptID string) (receiptBillDoc, bool, error) {
	billID, err := s.PostedReceiptBillID(ctx, scope, receiptID)
	if err != nil || billID == "" {
		return receiptBillDoc{}, false, err
	}
	invoices := s.invoiceService()
	if invoices == nil {
		return receiptBillDoc{}, false, nil
	}
	row, err := invoices.Get(ctx, billID)
	if apperr.IsNotFound(err) {
		return receiptBillDoc{}, false, nil
	}
	if err != nil {
		return receiptBillDoc{}, false, fmt.Errorf("read the receipt's bill: %w", err)
	}
	doc := receiptBillDoc{
		ID:           billID,
		Status:       strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))),
		Currency:     conv.AsString(row["currency"]),
		SupplierID:   conv.AsString(row["supplier_id"]),
		ExchangeRate: conv.ToFloat64(row["exchange_rate"]),
		Subtotal:     conv.ToFloat64(row["subtotal"]),
		Total:        conv.ToFloat64(row["total"]),
	}
	if doc.Items, err = decodeItems(row["items"]); err != nil {
		return receiptBillDoc{}, false, err
	}
	return doc, true, nil
}

// UpdateDraftBillItems re-saves a draft bill's lines; finance prices them
// again.
func (s *postgresGoodsReceiptStore) UpdateDraftBillItems(ctx context.Context, billID string, items []map[string]any) error {
	invoices := s.invoiceService()
	if invoices == nil {
		return apperr.ServiceUnavailable("invoice update is unavailable")
	}
	patch := map[string]any{"items": items}
	if len(items) == 0 {
		// Every billed unit went back: nothing is left to bill.
		patch = map[string]any{"status": "cancelled"}
	}
	if _, err := invoices.Update(crud.WithModuleWrite(ctx), billID, patch); err != nil {
		return fmt.Errorf("update the receipt's draft bill: %w", err)
	}
	return nil
}

// CreateSupplierCreditNote drafts a supplier credit note against the
// receipt's issued bill for goods sent back. returnedValue is what the
// receipt accrued for them, which the note clears from goods received not
// invoiced.
func (s *postgresGoodsReceiptStore) CreateSupplierCreditNote(ctx context.Context, scope receiptScope, note supplierCreditNote) error {
	invoices := s.invoiceService()
	if invoices == nil {
		return apperr.ServiceUnavailable("invoice create is unavailable")
	}
	payload := map[string]any{
		"id":                  note.ID,
		"tenant_id":           scope.TenantID,
		"company_id":          scope.CompanyID,
		"supplier_id":         note.SupplierID,
		"supplier_name":       note.SupplierName,
		"invoice_type":        "purchase_credit_note",
		"status":              "draft",
		"goods_receipt_id":    note.ReceiptID,
		"credited_invoice_id": note.BillID,
		"items":               note.Items,
		"invoice_date":        note.Date,
		"reference":           note.Reference,
		"notes":               note.Notes,
		"raw_payload": map[string]any{
			"supplier_return_id": note.ReturnID,
			"returned_value":     note.ReturnedValue,
			"prices_include_tax": false,
		},
	}
	if note.Currency != "" {
		payload["currency"] = note.Currency
	}
	if scope.UserID != "" {
		payload["created_by_id"] = scope.UserID
		payload["created_by"] = scope.UserID
	}
	if _, err := invoices.Create(ctx, payload); err != nil {
		return fmt.Errorf("create supplier credit note: %w", err)
	}
	return nil
}

type supplierCreditNote struct {
	ID, ReceiptID, BillID, ReturnID string
	SupplierID, SupplierName        string
	Currency, Reference, Notes      string
	Date                            time.Time
	Items                           []map[string]any
	ReturnedValue                   float64
}

func decodeItems(raw any) ([]map[string]any, error) {
	var b []byte
	switch v := raw.(type) {
	case nil:
		return nil, nil
	case []map[string]any:
		return v, nil
	case []any:
		out := make([]map[string]any, 0, len(v))
		for _, it := range v {
			if m, ok := it.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out, nil
	case []byte:
		b = v
	case json.RawMessage:
		b = v
	case string:
		b = []byte(v)
	default:
		var err error
		if b, err = json.Marshal(v); err != nil {
			return nil, fmt.Errorf("read bill lines: %w", err)
		}
	}
	var out []map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("read bill lines: %w", err)
	}
	return out, nil
}

// OrderReceiptIDs are the posted receipts of a purchase order, oldest first.
func (s *postgresGoodsReceiptStore) OrderReceiptIDs(ctx context.Context, scope receiptScope, purchaseOrderID string) ([]string, error) {
	rows, err := s.q(ctx).Query(ctx, `SELECT id FROM goods_receipts
		WHERE purchase_order_id = $1 AND tenant_id::text = $2 AND company_id = $3
			AND LOWER(status) = 'received' AND deleted_at IS NULL
		ORDER BY COALESCE(receipt_date, received_at, created_at), id`, purchaseOrderID, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("list the order's receipts: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read the order's receipts: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// UpdateBill saves a change to a bill through finance, which prices, numbers
// and posts it as for any bill.
func (s *postgresGoodsReceiptStore) UpdateBill(ctx context.Context, billID string, patch map[string]any) (map[string]any, error) {
	invoices := s.invoiceService()
	if invoices == nil {
		return nil, apperr.ServiceUnavailable("invoice update is unavailable")
	}
	return invoices.Update(crud.WithModuleWrite(ctx), billID, patch)
}
