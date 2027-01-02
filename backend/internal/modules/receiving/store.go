package receiving

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type postgresGoodsReceiptStore struct {
	pool       db.Pool
	txMgr      db.TxManager
	purchasing plugincaps.PurchasingReceivePort
	tracking   plugincaps.InventoryTrackingPort
	// invoices creates the draft bill; nil means finance's registered
	// Invoice service.
	invoices invoiceCreator
	// financeDocs reads the receipt's bill from finance; registers reads a
	// register's warehouse from POS. Each is resolved per call and runs on
	// the transaction carried by ctx.
	financeDocs func(context.Context) (plugincaps.FinanceDocumentsPort, error)
	registers   func(context.Context) (plugincaps.POSRegistersPort, error)
}

func newGoodsReceiptStore(deps pluginkit.ServiceDeps) goodsReceiptStore {
	store := &postgresGoodsReceiptStore{
		pool:       deps.DB,
		txMgr:      deps.TxMgr,
		purchasing: pluginkit.PurchasingReceiveFromRegistry(deps.Registry),
		tracking:   pluginkit.InventoryTrackingFromRegistry(deps.Registry),
	}
	if deps.Registry != nil {
		store.financeDocs = pluginkit.NewPort(deps.Registry, pluginkit.FinanceDocumentsCapability).Resolve
		store.registers = pluginkit.NewPort(deps.Registry, pluginkit.POSRegistersCapability).Resolve
	}
	return store
}

func (s *postgresGoodsReceiptStore) InTx(ctx context.Context, fn func(context.Context) error) error {
	if s == nil || s.pool == nil {
		return apperr.ServiceUnavailable("goods receipt database is unavailable")
	}
	return s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return fn(txCtx)
	})
}

func (s *postgresGoodsReceiptStore) q(ctx context.Context) db.DBTX {
	if tx := db.TxFromContext(ctx); tx != nil {
		return tx
	}
	return s.pool
}

func (s *postgresGoodsReceiptStore) LockPurchaseOrder(ctx context.Context, scope receiptScope, purchaseOrderID string) (purchaseOrderHead, []orderLine, error) {
	if s.purchasing == nil {
		return purchaseOrderHead{}, nil, apperr.ServiceUnavailable("purchasing receive is unavailable")
	}
	head, lines, err := s.purchasing.LockPurchaseOrder(ctx, scope.TenantID, scope.CompanyID, purchaseOrderID)
	if err != nil {
		return purchaseOrderHead{}, nil, err
	}
	po := purchaseOrderHead{
		ID: head.ID, Status: head.Status, Currency: head.Currency,
		SupplierID: head.SupplierID, SupplierName: head.SupplierName, OrderNumber: head.OrderNumber,
		PaymentTerms: head.PaymentTerms, WarehouseID: head.WarehouseID,
	}
	out := make([]orderLine, 0, len(lines))
	for _, l := range lines {
		out = append(out, orderLine{
			ID: l.ID, ProductID: l.ProductID, VariantID: l.VariantID, Description: l.Description,
			Ordered: l.Ordered, Received: l.Received, UnitCost: l.UnitCost, BillUnitPrice: l.BillUnitPrice,
			Unit: l.Unit, UnitsPerPack: l.UnitsPerPack,
		})
	}
	return po, out, nil
}

func (s *postgresGoodsReceiptStore) CheckWarehouse(ctx context.Context, scope receiptScope, warehouseID string) error {
	var ok bool
	if err := s.q(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses
		WHERE id = $1 AND tenant_id::text = $2 AND company_id = $3 AND deleted_at IS NULL
			AND COALESCE(is_active, true) AND NOT COALESCE(archived, false))`,
		warehouseID, scope.TenantID, scope.CompanyID).Scan(&ok); err != nil {
		return fmt.Errorf("check warehouse: %w", err)
	}
	if !ok {
		return apperr.Validation("warehouse " + warehouseID + " was not found, or is inactive or archived")
	}
	return nil
}

func (s *postgresGoodsReceiptStore) DefaultWarehouseID(ctx context.Context, scope receiptScope) (string, error) {
	var id string
	err := s.q(ctx).QueryRow(ctx, `SELECT id FROM warehouses
		WHERE tenant_id::text = $1 AND company_id = $2 AND deleted_at IS NULL
			AND COALESCE(is_active, true) AND NOT COALESCE(archived, false)
		ORDER BY created_at, id
		LIMIT 1`, scope.TenantID, scope.CompanyID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("load default warehouse: %w", err)
	}
	return id, nil
}

func (s *postgresGoodsReceiptStore) BeginReceipt(ctx context.Context, scope receiptScope, head receiptHead) (bool, string, []receiptLine, error) {
	q := s.q(ctx)
	// The row goes in first and only a new one takes the next GRN number: a
	// replay of the same receipt_id, even one racing the original, waits on
	// the row and never burns a number of the gap-free series. No conflict
	// target: every unique index of the table holds id, and a racing replay
	// meets the owner-scope index first.
	tag, err := q.Exec(ctx, `INSERT INTO goods_receipts (
			id, tenant_id, company_id, status, purchase_order_id, po_number, warehouse_id, warehouse_name,
			supplier_id, supplier_name, receipt_date, notes, items, created_by_id, created_by, currency
		) VALUES ($1, $2::uuid, $3, 'draft', NULLIF($4, ''), NULLIF($5, ''), $6,
			(SELECT name FROM warehouses WHERE id = $6 AND tenant_id = $2::uuid AND company_id = $3),
			NULLIF($7, ''), NULLIF($8, ''), $9, NULLIF($10, ''), '[]'::jsonb, NULLIF($11, ''), NULLIF($11, ''), NULLIF(UPPER($12), ''))
		ON CONFLICT DO NOTHING`,
		head.ID, scope.TenantID, scope.CompanyID, head.PurchaseOrderID, head.PurchaseOrderNumber, head.WarehouseID,
		head.SupplierID, head.SupplierName, head.ReceivedAt, head.Notes, scope.UserID, head.Currency,
	)
	if err != nil {
		return false, "", nil, fmt.Errorf("record goods receipt: %w", err)
	}
	if tag.RowsAffected() == 1 {
		number, err := docnumber.NextFormatted(ctx, q, scope.TenantID, scope.CompanyID, "goods_receipt", "GRN")
		if err != nil {
			return false, "", nil, err
		}
		if _, err := q.Exec(ctx, `UPDATE goods_receipts SET grn_number = $2, receipt_number = $2 WHERE id = $1`, head.ID, number); err != nil {
			return false, "", nil, fmt.Errorf("number goods receipt: %w", err)
		}
	}
	var status, purchaseOrderID, warehouseID, supplierID, notes, number string
	var storedDate *time.Time
	var storedItems []byte
	err = q.QueryRow(ctx, `SELECT LOWER(COALESCE(status, '')), COALESCE(purchase_order_id, ''),
		COALESCE(warehouse_id, ''), COALESCE(supplier_id, ''), COALESCE(notes, ''), receipt_date,
		COALESCE(items, '[]'::jsonb), COALESCE(receipt_number, '')
		FROM goods_receipts
		WHERE id = $1 AND tenant_id::text = $2 AND company_id = $3 AND deleted_at IS NULL
		FOR UPDATE`,
		head.ID, scope.TenantID, scope.CompanyID).Scan(&status, &purchaseOrderID, &warehouseID, &supplierID, &notes, &storedDate, &storedItems, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", nil, apperr.Conflict("receipt_id " + head.ID + " is already used by another receipt")
	}
	if err != nil {
		return false, "", nil, fmt.Errorf("lock goods receipt: %w", err)
	}
	if purchaseOrderID != head.PurchaseOrderID || warehouseID != head.WarehouseID || supplierID != head.SupplierID ||
		notes != head.Notes || (head.ReceivedDateExplicit && (storedDate == nil || !storedDate.UTC().Equal(head.ReceivedAt.UTC()))) {
		return false, "", nil, apperr.Conflict("receipt_id " + head.ID + " is already used by another receipt")
	}
	switch status {
	case "received":
		var lines []receiptLine
		if err := json.Unmarshal(storedItems, &lines); err != nil {
			return false, "", nil, fmt.Errorf("decode posted goods receipt lines: %w", err)
		}
		return true, number, lines, nil
	case "", "draft":
		return false, number, nil, nil
	default:
		return false, "", nil, apperr.Conflict("goods receipt " + head.ID + " is " + status + " and cannot be posted")
	}
}

// PostedReceiptBillID asks finance, which owns the bills, for the posted
// receipt's draft bill. Without finance no bill was left.
func (s *postgresGoodsReceiptStore) PostedReceiptBillID(ctx context.Context, scope receiptScope, receiptID string) (string, error) {
	if s.financeDocs == nil {
		return "", nil
	}
	finance, err := s.financeDocs(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return finance.ReceiptBillID(ctx, scope.TenantID, scope.CompanyID, receiptBillID(receiptID), receiptID)
}

// registerWarehouse asks POS, which owns the registers, for the register's
// warehouse; without POS the register is not found.
func (s *postgresGoodsReceiptStore) registerWarehouse(ctx context.Context, scope receiptScope, registerID string) (string, bool, error) {
	if s.registers == nil {
		return "", false, nil
	}
	registers, err := s.registers(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return registers.RegisterWarehouse(ctx, scope.TenantID, scope.CompanyID, registerID)
}

func (s *postgresGoodsReceiptStore) ApplyPurchaseOrderReceipt(ctx context.Context, scope receiptScope, purchaseOrderID string, received map[string]float64, overReceiptPct float64) (string, error) {
	if s.purchasing == nil {
		return "", apperr.ServiceUnavailable("purchasing receive is unavailable")
	}
	return s.purchasing.ApplyPurchaseOrderReceipt(ctx, scope.TenantID, scope.CompanyID, purchaseOrderID, received, overReceiptPct)
}

// Read the amounts derived from the order, separate from supplier price corrections entered on bills.
func (s *postgresGoodsReceiptStore) PurchaseBillHistory(ctx context.Context, scope receiptScope, purchaseOrderID string, decimals int) (map[string]receiptBillHistory, error) {
	rows, err := s.q(ctx).Query(ctx, `
		WITH lines AS (
			SELECT item->>'po_line_id' AS po_line_id,
				(item->>'quantity')::numeric AS qty,
				GREATEST((item->>'quantity')::numeric - CASE WHEN jsonb_typeof(item->'returned_quantity') = 'number'
					THEN (item->>'returned_quantity')::numeric ELSE 0 END, 0) AS rem,
				CASE WHEN jsonb_typeof(item->'bill_amount') = 'number' THEN (item->>'bill_amount')::numeric
					ELSE ROUND((item->>'quantity')::numeric * GREATEST((item->>'unit_cost')::numeric,
						CASE WHEN jsonb_typeof(item->'bill_unit_price') = 'number' THEN (item->>'bill_unit_price')::numeric END), $4) END AS billed
			FROM goods_receipts r
			CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(r.items) = 'array' THEN r.items ELSE '[]'::jsonb END) item
			WHERE r.purchase_order_id = $1 AND r.tenant_id = $2::uuid AND r.company_id = $3
				AND LOWER(r.status) = 'received' AND r.deleted_at IS NULL AND item->>'po_line_id' <> ''
				AND jsonb_typeof(item->'quantity') = 'number' AND jsonb_typeof(item->'unit_cost') = 'number'
		)
		SELECT po_line_id, SUM(rem)::float8,
			SUM(CASE WHEN rem = 0 THEN 0 WHEN rem = qty THEN billed ELSE ROUND(billed * rem / NULLIF(qty, 0), $4) END)::float8
		FROM lines
		GROUP BY po_line_id`, purchaseOrderID, scope.TenantID, scope.CompanyID, decimals)
	if err != nil {
		return nil, fmt.Errorf("read prior purchase receipt billing amounts: %w", err)
	}
	defer rows.Close()
	history := make(map[string]receiptBillHistory)
	for rows.Next() {
		var lineID string
		var line receiptBillHistory
		if err := rows.Scan(&lineID, &line.Quantity, &line.Amount); err != nil {
			return nil, fmt.Errorf("read prior purchase receipt line billing amount: %w", err)
		}
		history[lineID] = line
	}
	return history, rows.Err()
}

func (s *postgresGoodsReceiptStore) MarkReceived(ctx context.Context, scope receiptScope, receiptID string, lines []receiptLine) error {
	items, err := json.Marshal(lines)
	if err != nil {
		return fmt.Errorf("encode goods receipt lines: %w", err)
	}
	tag, err := s.q(ctx).Exec(ctx, `UPDATE goods_receipts
		SET status = 'received', received_at = NOW(), items = $4::jsonb,
			received_by = COALESCE(NULLIF($5, ''), received_by),
			updated_at = NOW(), version = COALESCE(version, 0) + 1
		WHERE id = $1 AND tenant_id::text = $2 AND company_id = $3 AND deleted_at IS NULL`,
		receiptID, scope.TenantID, scope.CompanyID, items, scope.UserID)
	if err != nil {
		return fmt.Errorf("mark goods receipt received: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperr.Conflict("goods receipt changed while posting")
	}
	return nil
}

func (s *postgresGoodsReceiptStore) SaveReceiptPolicy(ctx context.Context, scope receiptScope, receiptID string, rawPayload map[string]any) error {
	if len(rawPayload) == 0 {
		return nil
	}
	patch, err := json.Marshal(rawPayload)
	if err != nil {
		return fmt.Errorf("encode goods receipt policy payload: %w", err)
	}
	_, err = s.q(ctx).Exec(ctx, `UPDATE goods_receipts
		SET raw_payload = COALESCE(raw_payload, '{}'::jsonb) || $4::jsonb
		WHERE id = $1 AND tenant_id::text = $2 AND company_id = $3 AND deleted_at IS NULL`,
		receiptID, scope.TenantID, scope.CompanyID, patch)
	if err != nil {
		return fmt.Errorf("save goods receipt policy payload: %w", err)
	}
	return nil
}

func (s *postgresGoodsReceiptStore) ProductTracking(ctx context.Context, scope receiptScope, keys []productKey) (map[productKey]lineTracking, error) {
	out := make(map[productKey]lineTracking, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	if s.tracking == nil {
		return nil, apperr.ServiceUnavailable("inventory tracking is unavailable")
	}
	capKeys := make([]plugincaps.TrackingKey, 0, len(keys))
	for _, k := range keys {
		capKeys = append(capKeys, plugincaps.TrackingKey{ProductID: k.ProductID, VariantID: k.VariantID})
	}
	flags, err := s.tracking.ProductTracking(ctx, scope.TenantID, scope.CompanyID, capKeys)
	if err != nil {
		return nil, err
	}
	for k, t := range flags {
		out[productKey{ProductID: k.ProductID, VariantID: k.VariantID}] = lineTracking{Serial: t.Serial, Batch: t.Batch, Name: t.Name}
	}
	return out, nil
}

func (s *postgresGoodsReceiptStore) ExistingSerials(ctx context.Context, scope receiptScope, serials []string) ([]string, error) {
	if s.tracking == nil {
		return nil, apperr.ServiceUnavailable("inventory tracking is unavailable")
	}
	return s.tracking.ExistingSerials(ctx, scope.TenantID, scope.CompanyID, serials)
}

func (s *postgresGoodsReceiptStore) RecordTracking(ctx context.Context, scope receiptScope, head receiptHead, lines []receiptLine) error {
	if s.tracking == nil {
		return apperr.ServiceUnavailable("inventory tracking is unavailable")
	}
	capLines := make([]plugincaps.InventoryTrackingLine, 0, len(lines))
	for _, l := range lines {
		capLines = append(capLines, plugincaps.InventoryTrackingLine{
			ProductID: l.ProductID, VariantID: l.VariantID, WarehouseID: l.WarehouseID, SerialNumbers: l.SerialNumbers,
		})
	}
	return s.tracking.RecordTracking(ctx, scope.TenantID, scope.CompanyID, scope.UserID, plugincaps.InventoryTrackingHead{
		ID: head.ID, Number: head.Number, PurchaseOrderID: head.PurchaseOrderID, WarehouseID: head.WarehouseID,
	}, capLines)
}

// PrepareQuickReceipt resolves the receiving warehouse (the request's, else
// the register's) and the supplier, both in the caller's company.
func (s *postgresGoodsReceiptStore) PrepareQuickReceipt(ctx context.Context, scope receiptScope, req receivingtypes.QuickReceiveRequest, receivedAt time.Time, defaultWarehouse func(context.Context) (string, error)) (quickReceipt, error) {
	q := s.q(ctx)
	out := quickReceipt{receiptHead: receiptHead{
		ID: req.ReceiptID, WarehouseID: req.WarehouseID, SupplierID: req.SupplierID,
		ReceivedAt: receivedAt, ReceivedDateExplicit: strings.TrimSpace(req.ReceivedDate) != "",
		Notes: strings.TrimSpace(req.Notes),
	}}
	if ref := strings.TrimSpace(req.Reference); ref != "" {
		out.Notes = strings.TrimSpace("Supplier reference: " + ref + "\n" + out.Notes)
	}
	posted, found, err := s.PostedReceipt(ctx, scope, req.ReceiptID, "")
	if err != nil {
		return out, err
	}
	if found {
		if out.WarehouseID == "" {
			out.WarehouseID = posted.WarehouseID
		}
		out.SupplierName = posted.SupplierName
		out.Currency = posted.Currency
		out.PostedTotal = posted.Total
		return out, nil
	}
	if out.WarehouseID == "" && req.RegisterID == "" && defaultWarehouse != nil {
		if out.WarehouseID, err = defaultWarehouse(ctx); err != nil {
			return out, err
		}
	}
	if out.WarehouseID == "" {
		if req.RegisterID == "" {
			return out, apperr.Validation("warehouse_id or register_id is required")
		}
		warehouseID, found, err := s.registerWarehouse(ctx, scope, req.RegisterID)
		if err != nil {
			return out, fmt.Errorf("load register warehouse: %w", err)
		}
		if !found {
			return out, apperr.Validation("register " + req.RegisterID + " was not found")
		}
		out.WarehouseID = warehouseID
		if out.WarehouseID == "" {
			return out, apperr.Validation("the register has no warehouse; set one in the register settings")
		}
	}
	if err := s.CheckWarehouse(ctx, scope, out.WarehouseID); err != nil {
		return out, err
	}
	var status string
	err = q.QueryRow(ctx, `SELECT COALESCE(name, ''), LOWER(COALESCE(status, '')) FROM vendors
		WHERE id = $1 AND tenant_id::text = $2 AND company_id = $3
		  AND NOT COALESCE(archived, false) AND NOT COALESCE(voided, false)`,
		req.SupplierID, scope.TenantID, scope.CompanyID).Scan(&out.SupplierName, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, apperr.Validation("supplier " + req.SupplierID + " was not found")
	}
	if err != nil {
		return out, fmt.Errorf("load supplier: %w", err)
	}
	if status != "active" {
		return out, apperr.Validation("supplier " + out.SupplierName + " is not active")
	}
	if err := q.QueryRow(ctx, `SELECT COALESCE(currency, '') FROM companies WHERE id = $1 AND tenant_id::text = $2`,
		scope.CompanyID, scope.TenantID).Scan(&out.Currency); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, fmt.Errorf("load company currency: %w", err)
	}
	return out, nil
}

func (s *postgresGoodsReceiptStore) PostedReceipt(ctx context.Context, scope receiptScope, receiptID, purchaseOrderID string) (postedReceiptSnapshot, bool, error) {
	var posted postedReceiptSnapshot
	var total sql.NullFloat64
	err := s.q(ctx).QueryRow(ctx, `
		SELECT COALESCE(warehouse_id, ''), COALESCE(supplier_name, ''), COALESCE(currency, ''), invoice_amount::float8
		FROM goods_receipts
		WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3
			AND COALESCE(purchase_order_id, '') = $4 AND LOWER(status) = 'received' AND deleted_at IS NULL`,
		receiptID, scope.TenantID, scope.CompanyID, purchaseOrderID,
	).Scan(&posted.WarehouseID, &posted.SupplierName, &posted.Currency, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		return postedReceiptSnapshot{}, false, nil
	}
	if err != nil {
		return postedReceiptSnapshot{}, false, fmt.Errorf("load posted goods receipt: %w", err)
	}
	if total.Valid {
		posted.Total = &total.Float64
	}
	return posted, true, nil
}

// CreateDraftBill records the receipt's supplier bill and its amount and date
// on the receipt. The bill goes through finance's Invoice service, so it is
// priced (tax per line from the catalog, payment terms) like any bill; finance
// numbers it when it is issued.
func (s *postgresGoodsReceiptStore) CreateDraftBill(ctx context.Context, scope receiptScope, bill draftBill) error {
	invoices := s.invoices
	if invoices == nil {
		if svc := crud.Get("Invoice"); svc != nil {
			invoices = svc
		}
	}
	if invoices == nil {
		return apperr.ServiceUnavailable("invoice create is unavailable")
	}
	payload := map[string]any{
		"id":               bill.ID,
		"tenant_id":        scope.TenantID,
		"company_id":       scope.CompanyID,
		"supplier_id":      bill.SupplierID,
		"supplier_name":    bill.SupplierName,
		"invoice_type":     "purchase",
		"status":           "draft",
		"goods_receipt_id": bill.ReceiptID,
		"items":            bill.Items,
		"subtotal":         bill.Total,
		"tax":              0,
		"discount":         0,
		"total":            bill.Total,
		"amount_paid":      0,
		"balance_due":      bill.Total,
		"payment_status":   "unpaid",
		"invoice_date":     bill.Date,
		"receipt_date":     bill.Date,
	}
	if bill.SupplierRef != "" {
		payload["supplier_invoice_ref"] = bill.SupplierRef
	}
	if bill.PricesExcludeTax {
		payload["raw_payload"] = map[string]any{"prices_include_tax": false}
	}
	if bill.Reference != "" {
		payload["reference"] = bill.Reference
	}
	if bill.PaymentTerms != "" {
		payload["payment_terms"] = bill.PaymentTerms
	}
	if bill.Currency != "" {
		payload["currency"] = bill.Currency
	}
	if bill.Notes != "" {
		payload["notes"] = bill.Notes
	}
	if scope.UserID != "" {
		payload["created_by_id"] = scope.UserID
		payload["created_by"] = scope.UserID
	}
	if _, err := invoices.Create(ctx, payload); err != nil {
		return fmt.Errorf("create draft supplier bill: %w", err)
	}
	if _, err := s.q(ctx).Exec(ctx, `UPDATE goods_receipts SET invoice_amount = $4, invoice_date = $5, updated_at = NOW()
		WHERE id = $1 AND tenant_id::text = $2 AND company_id = $3 AND deleted_at IS NULL`,
		bill.ReceiptID, scope.TenantID, scope.CompanyID, bill.Total, bill.Date,
	); err != nil {
		return fmt.Errorf("link bill to goods receipt: %w", err)
	}
	return nil
}

var _ goodsReceiptStore = (*postgresGoodsReceiptStore)(nil)
