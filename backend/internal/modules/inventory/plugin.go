package inventory

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var inventoryManifest = pluginkit.New("inventory").
	Title("Inventory").
	Description("Warehouses, stock levels, movements, goods receipts and transactional stock updates.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	// Invoice stock finance deferred while inventory was unreachable.
	Subscribes("inventory.invoice_stock_requested").
	Provides(
		pluginkit.Capability(plugincaps.CapInventoryStock),
		pluginkit.Capability(plugincaps.CapInventoryLookup),
		pluginkit.Capability(plugincaps.CapInvoiceStock),
		// The stock a confirmed sales order sets aside.
		pluginkit.Capability(plugincaps.CapSalesOrderStock),
		pluginkit.Capability(plugincaps.CapInventoryTracking),
		// A new company's main warehouse (system provisioning).
		pluginkit.Capability(plugincaps.CapInventoryProvisioning),
		pluginkit.Capability(plugincaps.CapInventoryLowStock),
		pluginkit.Capability(plugincaps.CapInventoryReorder),
	).
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
		pluginkit.Capability(plugincaps.CapPurchasingLookup),
	).
	Uses(
		pluginkit.Capability(plugincaps.CapWorkflow),
		pluginkit.Capability(plugincaps.CapCatalogLookup),
		pluginkit.Capability(plugincaps.CapCatalogProductSnapshot),
		// Product facts for stock rules and reports (tracking flags, styles,
		// product census, labels, the stocked items low stock is checked on).
		pluginkit.Capability(plugincaps.CapCatalogStockFacts),
		pluginkit.Capability(plugincaps.CapFinanceLookup),
		pluginkit.Capability(plugincaps.CapFinancePost),
		// Units named for an invoice whose stock was refused go on its lines.
		pluginkit.Capability(plugincaps.CapInvoiceUnits),
	).
	PermSet("inventory").
	PermSet("warehouse").
	Perm("sale", "create").
	Perm("purchaseorder", "view").
	Perm("stockadjustment", "view").
	Perm("stockcount", "view", "create", "edit", "approve").
	Perm("stocktransfer", "create", "edit").
	// A warehouse is active through is_active. The page can archive it.
	// On-hand quantity stays on stock levels.
	EntityWithListPolicy("warehouse", "warehouses", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable, []string{"is_active"}, []string{"warehouse_id"}).
	WithEntityLifecycle(nil, "", []string{"name", "code"}).
	// Sorted by product, a capped read of many products' rows knows which products it read whole.
	// A transfer lists the source warehouse's rows most available first.
	EntityWithListPolicy("stocklevel", "stock_levels", pluginkit.FlagStandardIsolation, []string{"product_id", "product_variant_id", "warehouse_id"}, []string{"warehouse_id", "product_id", "quantity_available"}).
	WithEntityLifecycle(nil, "", []string{"product_id", "warehouse_id", "quantity_on_hand"}).
	WithEntityReadOnly().
	EntityWithListPolicy("stockmovement", "stock_movements", pluginkit.FlagStandardIsolation, []string{"product_id", "warehouse_id", "moved_at"}, []string{"moved_at"}).
	WithEntityLifecycle(nil, "", []string{"warehouse_id", "quantity"}).
	WithEntityReadOnly().
	EntityWithListPolicy("stocktransfer", "stock_transfers", pluginkit.FlagStandardIsolation, nil, []string{"transferred_at"}).
	WithEntityLifecycle([]string{"draft", "in_transit", "received", "cancelled"}, "draft", []string{"from_warehouse_id", "to_warehouse_id"},
		pluginkit.StatusTransition{From: "draft", To: "in_transit"},
		pluginkit.StatusTransition{From: "in_transit", To: "received"},
		pluginkit.StatusTransition{From: "draft", To: "cancelled"},
		pluginkit.StatusTransition{From: "in_transit", To: "cancelled"},
	).
	EntityWithListPolicy("stockcount", "stock_counts", pluginkit.FlagStandardIsolation, nil, []string{"counted_at"}).
	WithEntityLifecycle([]string{"draft", "in_progress", "completed", "approved", "cancelled"}, "draft", []string{"warehouse_id"},
		pluginkit.StatusTransition{From: "draft", To: "in_progress"},
		pluginkit.StatusTransition{From: "in_progress", To: "completed"},
		pluginkit.StatusTransition{From: "completed", To: "approved"},
		pluginkit.StatusTransition{From: "draft", To: "cancelled"},
		pluginkit.StatusTransition{From: "in_progress", To: "cancelled"},
		pluginkit.StatusTransition{From: "completed", To: "cancelled"},
	).
	// Receipts and sales move a batch. Quantity zero becomes depleted; receiving
	// more of a depleted batch makes it active again. setBatchHold holds one
	// back from sale. A generic write may only change the expiry date. Expiry
	// is the date, not a status.
	EntityWithListPolicy("batch", "batches", pluginkit.FlagStandardIsolation, []string{
		"expiry_date", "product_id", "quantity", "batch_number", "status",
	}, []string{"expiry_date"}).
	WithEntityLifecycle([]string{"active", "depleted", "on_hold"}, "active", []string{"product_id"}).
	// What a warehouse wants of an item: its reorder level, its maximum and
	// the bin. A person's rows of one warehouse are sorted by bin.
	EntityWithListPolicy("productwarehousesetting", "product_warehouse_settings", pluginkit.FlagStandardIsolation, []string{
		"product_id", "product_variant_id", "warehouse_id",
	}, []string{"bin_location", "warehouse_id", "product_id"}).
	WithEntityLifecycle(nil, "", []string{"product_id", "warehouse_id"}).
	// allocateLandedCosts writes an allocation per bill of a received goods receipt.
	// The entity is read-only. A generic write cannot change the amount.
	EntityWithListPolicy("landedcost", "landed_costs", pluginkit.FlagStandardIsolation, []string{"goods_receipt_id"}, nil).
	WithEntityReadOnly().
	// reserveStock creates a hold and releaseStockReservation frees it.
	// A generic save cannot change the quantity or the status. Expiry
	// marks an overdue hold through SQL.
	EntityWithListPolicy("stockreservation", "stock_reservations", pluginkit.FlagStandardIsolation, []string{
		"expires_at", "transaction_id",
	}, nil).
	WithEntityLifecycle([]string{"active", "released", "fulfilled", "expired"}, "active", []string{"product_id", "warehouse_id"}).
	// Creating an adjustment posts it, or above the user's limit leaves it
	// pending_approval until its approval request is decided (posted or
	// cancelled). A generic write cannot change the status.
	Entity("stockadjustment", "stock_adjustments").
	WithEntityLifecycle([]string{"posted", "pending_approval", "cancelled"}, "posted", []string{"adjustment_number", "warehouse_id"}).
	// Ship and receive write the lines. A generic write cannot change the quantity.
	// The lines are listed by their parent (indexed).
	EntityWithListPolicy("stocktransferitem", "stock_transfer_items", pluginkit.FlagStandardIsolation, []string{"stock_transfer_id"}, nil).
	WithEntityReadOnly().
	// The count saves its lines. A generic write cannot change a counted quantity.
	EntityWithListPolicy("stockcountitem", "stock_count_items", pluginkit.FlagStandardIsolation, []string{"stock_count_id"}, nil).
	WithEntityReadOnly().
	EntityWithListPolicy("goodsreceipt", "goods_receipts", pluginkit.FlagStandardIsolation, []string{
		"is_active", "purchase_order_id", "warehouse_id",
	}, []string{"received_at", "receipt_date"}).
	// Goods receipts are written only by receiving (receivePurchaseOrder,
	// quickReceive), which records and posts one in a single transaction:
	// received = stock and receipt journal posted.
	WithEntityLifecycle([]string{"draft", "received"}, "draft", []string{"receipt_number", "warehouse_id"},
		pluginkit.StatusTransition{From: "draft", To: "received"},
	).
	WithEntityReadOnly().
	// Receipts, sales, returns, transfers and write-offs move a serial.
	// A generic write may only change notes and warranty dates.
	// serial: a scanned serial is looked up by its value (indexed), not only
	// found in the first page of the product's serials. warehouse_id (indexed):
	// a stock form lists the serials one warehouse holds.
	EntityWithListPolicy("serialnumber", "serial_numbers", pluginkit.FlagStandardIsolation, []string{"product_id", "serial", "warehouse_id"}, []string{"received_date"}).
	WithEntityLifecycle([]string{"available", "reserved", "sold", "returned", "in_repair", "retired", "in_transit", "written_off"}, "available", []string{"product_id"}).
	// Declared after the read-only entities, which strip write actions from
	// their resource: stocklevel:edit is the stock-adjustment permission.
	Perm("stocklevel", "view", "edit").
	Perm("stockmovement", "view").
	Perm("batch", "view", "edit").
	// allocateLandedCosts capitalises costs into product cost and posts their
	// journal; reverseLandedCost takes one back.
	Perm("landedcost", "view", "create", "void").
	// The cost reports (stock valuation, cost of goods sold): the grant of
	// their pages, kept apart from stock viewing so a clerk does not read cost.
	Perm("inventory_reports", "view", "export").
	Functions(
		"adjustStock",
		"getInventoryHubStats",
		"getLowStockItems",
		"saveWarehouseLevels",
		"reserveStock",
		"releaseStockReservation",
		"createStockTransfer",
		"shipStockTransfer",
		"receiveStockTransfer",
		"cancelStockTransfer",
		"createStockCount",
		"startStockCount",
		"saveStockCountLines",
		"completeStockCount",
		"reopenStockCount",
		"getStockCountSheet",
		"getStockCountUnits",
		"approveStockCount",
		"cancelStockCount",
		"getWarehouseStock",
		"getSellableTracking",
		"getProductSupply",
		"listMakeableItems",
		"previewMakeItems",
		"listMadeItems",
		"makeItems",
		"undoMadeItems",
		"listBatchStock",
		"getBatchTrace",
		"setBatchHold",
		"getCOGSReport",
		"getStockValueAsOf",
		"allocateLandedCosts",
		"reverseLandedCost",
		"listRefusedStockPostings",
		"retryRefusedStockPosting",
		"dismissRefusedStockPosting",
	).
	Build()

func (m *InventoryModule) Manifest() pluginkit.Manifest { return inventoryManifest }

var _ pluginkit.Plugin = (*InventoryModule)(nil)
