import { defineEntitySurface, type ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { COUNTRY_OPTIONS } from '@erp/kit/formDefaults';
import { openInventoryPage, PRODUCT_REF, VARIANT_REF, WAREHOUSE_REF } from './fields';

/** An action that opens an inventory page with the record's id in its address. */
const openPage = (page: string, param: string) =>
  openInventoryPage((id) => `${page}?${param}=${id}`);

const setBatchHold =
  (hold: boolean) => (record: ErpRecord, input: { readonly reason?: string | undefined }) =>
    callErpFunction('setBatchHold', {
      batch_id: String(record.id ?? ''),
      hold,
      ...(input.reason ? { reason: input.reason } : {}),
    });

export const warehousesSurface = defineEntitySurface({
  id: 'warehouses',
  entity: 'Warehouse',
  title: 'Warehouses',
  noun: 'Warehouse',
  description: 'Where stock is kept: warehouses, branches, shops, and transit points.',
  resource: 'warehouse',
  titleField: 'name',
  defaultSort: 'name',
  searchFields: ['name', 'code', 'city'],
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  loadStarterTemplates: () => import('./warehousePresets').then((m) => m.WAREHOUSE_STARTERS),
  loadPresets: () => import('./warehousePresets').then((m) => m.WAREHOUSE_PRESETS),
  fields: [
    {
      key: 'name',
      label: 'Name',
      type: 'text',
      required: true,
      column: true,
      placeholder: 'Main warehouse',
    },
    { key: 'code', label: 'Code', type: 'text', required: true, column: true, placeholder: 'MAIN' },
    {
      key: 'warehouse_type',
      label: 'Kind',
      type: 'enum',
      column: true,
      defaultValue: 'main',
      options: [
        { value: 'main', label: 'Main warehouse' },
        { value: 'branch', label: 'Branch warehouse' },
        { value: 'outlet', label: 'Retail outlet' },
        { value: 'transit', label: 'Transit point' },
        { value: 'virtual', label: 'Virtual / dropship' },
      ],
    },
    { key: 'city', label: 'City', type: 'text', column: true, placeholder: 'Springfield' },
    {
      key: 'country',
      label: 'Country',
      type: 'text',
      column: true,
      suggestions: COUNTRY_OPTIONS,
      defaultFrom: 'companyCountry',
    },
    { key: 'is_active', label: 'Active', type: 'boolean', column: true, defaultValue: true },
    {
      key: 'address',
      label: 'Address',
      type: 'longtext',
      column: false,
      placeholder: '4 Harbor Road, gate 2',
    },
    { key: 'state', label: 'State / region', type: 'text', column: false, placeholder: 'Central' },
    { key: 'postal_code', label: 'Postal code', type: 'text', column: false, placeholder: '10001' },
    { key: 'phone', label: 'Phone', type: 'phone', column: false, placeholder: '+1 555 010 0110' },
    {
      key: 'email',
      label: 'Email',
      type: 'email',
      column: false,
      placeholder: 'warehouse@example.com',
    },
  ],
});

/** What each warehouse wants of each item: one product at a time on its Stock tab, many at once by import here. */
export const levelsSurface = defineEntitySurface({
  id: 'levels',
  entity: 'ProductWarehouseSetting',
  title: 'Levels and bins',
  noun: 'Level',
  description:
    'When each warehouse is low on an item, how much it wants at most, and the shelf it keeps it on. An item not listed follows its own reorder level.',
  resource: 'stocklevel',
  titleField: 'product_id',
  defaultSort: '-updated_at',
  searchFields: ['bin_location'],
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  fields: [
    { ...PRODUCT_REF, required: true, column: true },
    { ...VARIANT_REF, column: true, hint: 'Leave empty for every variant of the product.' },
    { ...WAREHOUSE_REF, required: true, column: true },
    { key: 'reorder_level', label: 'Reorder at', type: 'number', column: true, placeholder: '10' },
    {
      key: 'max_stock_level',
      label: 'Fill up to',
      type: 'number',
      column: true,
      hint: 'How much to have after a transfer or an order. Empty: twice the reorder level.',
      placeholder: '40',
    },
    {
      key: 'bin_location',
      label: 'Shelf or bin',
      type: 'text',
      column: true,
      placeholder: 'A-03-2',
    },
    { key: 'updated_at', label: 'Changed', type: 'datetime', column: false, readOnly: true },
  ],
});

export const receiptsSurface = defineEntitySurface({
  id: 'receipts',
  entity: 'GoodsReceipt',
  title: 'Goods receipts',
  noun: 'Goods receipt',
  description:
    'Deliveries received against purchase orders. Receiving an order writes its receipt and posts the stock.',
  resource: 'goodsreceipt',
  titleField: 'receipt_number',
  defaultSort: '-received_at',
  searchFields: ['receipt_number', 'po_number', 'supplier_name', 'invoice_number'],
  statusTabs: ['draft', 'received'],
  fields: [
    { key: 'receipt_number', label: 'Receipt', type: 'text', column: true },
    { key: 'supplier_name', label: 'Supplier', type: 'text', column: true },
    { key: 'warehouse_name', label: 'Warehouse', type: 'text', column: true },
    { key: 'received_at', label: 'Received', type: 'datetime', column: true },
    { key: 'invoice_amount', label: 'Bill amount', type: 'money', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: [
        { value: 'draft', label: 'Draft', tone: 'neutral' },
        { value: 'received', label: 'Received', tone: 'good' },
      ],
    },
    { key: 'po_number', label: 'Purchase order', type: 'text', column: false },
    { key: 'invoice_number', label: 'Supplier invoice', type: 'text', column: false },
    { key: 'invoice_date', label: 'Invoice date', type: 'date', column: false },
    { key: 'quality_check_passed', label: 'Passed inspection', type: 'boolean', column: false },
    { key: 'discrepancy_noted', label: 'Discrepancy noted', type: 'boolean', column: false },
    { key: 'discrepancy_details', label: 'Discrepancy', type: 'longtext', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
  actions: [
    {
      id: 'return-to-supplier',
      label: 'Return to supplier',
      from: ['received'],
      permission: 'purchaseorder:receive',
      run: openPage('return-to-supplier', 'receipt'),
      done: 'Opening the return',
    },
  ],
});

export const batchesSurface = defineEntitySurface({
  id: 'batches',
  entity: 'Batch',
  title: 'Batches',
  noun: 'Batch',
  description:
    'Lots recorded by goods receipts, with what is left and when they expire. Trace one to see who sent it and who received it.',
  resource: 'batch',
  titleField: 'batch_number',
  defaultSort: '-created_at',
  searchFields: ['batch_number'],
  statusTabs: ['active', 'on_hold', 'depleted'],
  allowEdit: true,
  fields: [
    { key: 'batch_number', label: 'Batch', type: 'text', column: true, readOnly: true },
    { ...PRODUCT_REF, column: true, readOnly: true },
    { key: 'quantity', label: 'On hand', type: 'number', column: true, readOnly: true },
    { key: 'expiry_date', label: 'Expires', type: 'date', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      readOnly: true,
      options: [
        { value: 'active', label: 'In stock', tone: 'good' },
        { value: 'depleted', label: 'Used up', tone: 'neutral' },
        { value: 'on_hold', label: 'On hold', tone: 'bad' },
      ],
    },
    { key: 'created_at', label: 'Received', type: 'datetime', column: true, readOnly: true },
  ],
  actions: [
    {
      id: 'trace',
      label: 'Trace',
      permission: 'batch:view',
      run: openPage('batch-trace', 'id'),
      done: 'Opening the trace',
    },
    {
      id: 'hold',
      label: 'Hold',
      from: ['active', 'depleted'],
      danger: true,
      permission: 'batch:edit',
      confirm: 'A held batch cannot be sold. It can still be moved, written off or sent back.',
      reason: { label: 'Why is this batch held?', required: true },
      run: setBatchHold(true),
      done: 'Batch on hold',
    },
    {
      id: 'release',
      label: 'Release',
      from: ['on_hold'],
      permission: 'batch:edit',
      confirm: 'The batch can be sold again.',
      run: setBatchHold(false),
      done: 'Batch released',
    },
  ],
});

export const serialsSurface = defineEntitySurface({
  id: 'serials',
  entity: 'SerialNumber',
  title: 'Serial numbers',
  noun: 'Serial number',
  description:
    'Individual units recorded by receipts and followed through sales and returns. Notes and warranty dates are editable.',
  resource: 'serialnumber',
  titleField: 'serial',
  defaultSort: '-created_at',
  searchFields: ['serial', 'notes'],
  allowEdit: true,
  fields: [
    { key: 'serial', label: 'Serial', type: 'text', column: true, readOnly: true },
    { ...PRODUCT_REF, column: true, readOnly: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      readOnly: true,
      options: [
        { value: 'available', label: 'Available', tone: 'good' },
        { value: 'reserved', label: 'Reserved', tone: 'warn' },
        { value: 'sold', label: 'Sold', tone: 'accent' },
        { value: 'returned', label: 'Returned', tone: 'neutral' },
        { value: 'in_repair', label: 'In repair', tone: 'warn' },
        { value: 'retired', label: 'Retired', tone: 'neutral' },
        { value: 'in_transit', label: 'In transit', tone: 'accent' },
        { value: 'written_off', label: 'Written off', tone: 'bad' },
      ],
    },
    { ...WAREHOUSE_REF, column: true, readOnly: true },
    { key: 'warranty_end', label: 'Warranty ends', type: 'date', column: true },
    { key: 'created_at', label: 'Received', type: 'datetime', column: true, readOnly: true },
    { key: 'warranty_start', label: 'Warranty starts', type: 'date', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
});
