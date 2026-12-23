import { notAwaitingApproval } from '@erp/kit/actionRules';
import { defineEntitySurface } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import {
  openInventoryPage,
  PRODUCT_REF,
  refreshStock,
  stockCommand,
  VARIANT_REF,
  WAREHOUSE_REF,
} from './fields';

/** Stock transfers (linear-erp `StockTransfers`): created on the New transfer page, then shipped and received here. */
export const transfersSurface = defineEntitySurface({
  id: 'transfers',
  entity: 'StockTransfer',
  title: 'Stock transfers',
  noun: 'Transfer',
  description: 'Stock moving between warehouses: shipped out of one, received into the other.',
  resource: 'stocktransfer',
  titleField: 'transfer_number',
  createPage: 'new-transfer',
  defaultSort: '-created_at',
  searchFields: ['transfer_number'],
  statusTabs: ['draft', 'in_transit', 'received', 'cancelled'],
  fields: [
    { key: 'transfer_number', label: 'Transfer', type: 'text', column: true },
    { key: 'from_warehouse_id', label: 'From', type: 'ref', refEntity: 'Warehouse', column: true },
    { key: 'to_warehouse_id', label: 'To', type: 'ref', refEntity: 'Warehouse', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: [
        { value: 'draft', label: 'Draft', tone: 'neutral' },
        { value: 'in_transit', label: 'In transit', tone: 'accent' },
        { value: 'received', label: 'Received', tone: 'good' },
        { value: 'cancelled', label: 'Cancelled', tone: 'bad' },
      ],
    },
    { key: 'transferred_at', label: 'Transfer date', type: 'datetime', column: true },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
    { key: 'created_at', label: 'Created', type: 'datetime', column: false },
  ],
  actions: [
    {
      id: 'ship',
      label: 'Ship',
      from: ['draft'],
      run: stockCommand('shipStockTransfer', 'transfer_id'),
      done: 'Transfer shipped',
    },
    {
      id: 'receive',
      label: 'Receive',
      from: ['in_transit'],
      confirm: 'Every line is received in full at the destination warehouse.',
      run: stockCommand('receiveStockTransfer', 'transfer_id'),
      done: 'Transfer received',
    },
    {
      id: 'cancel',
      label: 'Cancel',
      from: ['draft', 'in_transit'],
      danger: true,
      confirm: 'A shipped transfer returns its stock to the source warehouse.',
      run: stockCommand('cancelStockTransfer', 'transfer_id'),
      done: 'Transfer cancelled',
    },
  ],
});

/** Stock counts (linear-erp `StockCounts`): started on `count`, counted on the shared sheet `count/:id`, reviewed line by line on `counts/:id`, approved here or there. */
export const countsSurface = defineEntitySurface({
  id: 'counts',
  entity: 'StockCount',
  title: 'Stock counts',
  noun: 'Stock count',
  description:
    'Physical counts of a warehouse, counted by one person or several. Approving a finished count posts its differences to stock.',
  resource: 'stockcount',
  titleField: 'count_number',
  createPage: 'count',
  defaultSort: '-created_at',
  searchFields: ['count_number'],
  statusTabs: ['completed', 'in_progress', 'draft', 'approved', 'cancelled'],
  fields: [
    { key: 'count_number', label: 'Count', type: 'text', column: true },
    { ...WAREHOUSE_REF, column: true },
    {
      key: 'count_type',
      label: 'Kind',
      type: 'enum',
      column: true,
      options: [
        { value: 'full_count', label: 'Full count' },
        { value: 'cycle_count', label: 'Cycle count' },
        { value: 'spot_check', label: 'Spot check' },
      ],
    },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: [
        { value: 'draft', label: 'Draft', tone: 'neutral' },
        { value: 'in_progress', label: 'Counting', tone: 'accent' },
        { value: 'completed', label: 'Awaiting approval', tone: 'warn' },
        { value: 'approved', label: 'Approved', tone: 'good' },
        { value: 'cancelled', label: 'Cancelled', tone: 'bad' },
      ],
    },
    { key: 'counted_at', label: 'Counted', type: 'datetime', column: true },
    { key: 'approved_at', label: 'Approved', type: 'datetime', column: true },
    { key: 'counted_by', label: 'Counted by', type: 'text', column: false },
    { key: 'approved_by', label: 'Approved by', type: 'text', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
  actions: [
    {
      id: 'continue-counting',
      label: 'Continue counting',
      from: ['in_progress'],
      permission: 'stockcount:create',
      run: openInventoryPage((id) => `count/${id}`),
      done: 'Opening the count sheet',
    },
    {
      id: 'review-lines',
      label: 'See the lines',
      permission: 'stockcount:view',
      run: openInventoryPage((id) => `counts/${id}`),
      done: 'Opening the count',
    },
    {
      id: 'approve',
      label: 'Approve',
      from: ['completed'],
      permission: 'stockcount:approve',
      confirm: 'The counted quantities replace the stock on hand, and the differences are posted.',
      run: stockCommand('approveStockCount', 'stock_count_id'),
      done: 'Count approved',
      ...notAwaitingApproval(),
    },
    {
      id: 'cancel',
      label: 'Cancel',
      from: ['draft', 'in_progress', 'completed'],
      danger: true,
      confirm: 'The count is closed without changing any stock.',
      run: stockCommand('cancelStockCount', 'stock_count_id'),
      done: 'Count cancelled',
    },
  ],
});

/** Active and historical stock holds created by POS carts, transfers, or manual holds. */
export const reservationsSurface = defineEntitySurface({
  id: 'reservations',
  entity: 'StockReservation',
  title: 'Stock reservations',
  noun: 'Reservation',
  description: 'Soft stock holds placed by open carts, draft transfers, or manual reservations.',
  resource: 'stockreservation',
  titleField: 'reference_id',
  defaultSort: '-created_at',
  searchFields: ['reference_id', 'reference_type', 'reason'],
  statusTabs: ['active', 'released', 'fulfilled', 'expired'],
  fields: [
    { ...PRODUCT_REF, column: true },
    { ...VARIANT_REF, column: true },
    { ...WAREHOUSE_REF, column: true },
    { key: 'quantity', label: 'Quantity', type: 'number', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: [
        { value: 'active', label: 'Active hold', tone: 'warn' },
        { value: 'fulfilled', label: 'Fulfilled', tone: 'good' },
        { value: 'released', label: 'Released', tone: 'neutral' },
        { value: 'expired', label: 'Expired', tone: 'neutral' },
      ],
    },
    { key: 'reference_type', label: 'Source', type: 'text', column: true },
    { key: 'reference_id', label: 'Reference', type: 'text', column: true },
    { key: 'reason', label: 'Reason', type: 'text', column: false },
    { key: 'expires_at', label: 'Expires', type: 'datetime', column: true },
    { key: 'released_at', label: 'Released', type: 'datetime', column: false },
  ],
  actions: [
    {
      id: 'release',
      label: 'Release hold',
      from: ['active'],
      permission: 'sale:create',
      danger: true,
      // A hold without an expiry is a draft transfer's: the server refuses to
      // release it; shipping, cancelling or deleting the transfer frees it.
      when: (record) => Boolean(record['expires_at']),
      whenFields: ['expires_at'],
      unavailableReason: 'Held by a stock transfer: ship or cancel the transfer instead',
      confirm: 'Release this stock hold back to available inventory?',
      run: async (record) => {
        await callErpFunction('releaseStockReservation', {
          product_id: String(record['product_id'] ?? ''),
          variant_id: record['product_variant_id']
            ? String(record['product_variant_id'])
            : undefined,
          warehouse_id: String(record['warehouse_id'] ?? ''),
          quantity: Number(record['quantity'] ?? 0),
          reservation_id: String(record['reference_id'] || record.id),
          reason: 'manual_release',
        });
        refreshStock();
      },
      done: 'Reservation released',
    },
  ],
});

/** Individual line items carried on stock transfers between warehouses. */
export const transferItemsSurface = defineEntitySurface({
  id: 'transfer-items',
  entity: 'StockTransferItem',
  title: 'Transfer lines',
  noun: 'Transfer line',
  description: 'Line-by-line quantities shipped and received across stock transfers.',
  resource: 'stocktransferitem',
  titleField: 'stock_transfer_id',
  defaultSort: '-created_at',
  searchFields: ['stock_transfer_id', 'notes'],
  allowCreate: false,
  allowEdit: false,
  allowDelete: false,
  fields: [
    {
      key: 'stock_transfer_id',
      label: 'Transfer',
      type: 'ref',
      refEntity: 'StockTransfer',
      column: true,
    },
    { ...PRODUCT_REF, column: true },
    { ...VARIANT_REF, column: false },
    { key: 'quantity', label: 'Shipped', type: 'number', column: true },
    { key: 'received_quantity', label: 'Received', type: 'number', column: true },
    { key: 'batch_id', label: 'Batch', type: 'ref', refEntity: 'Batch', column: false },
    { key: 'serial_numbers', label: 'Serials', type: 'text', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
});
