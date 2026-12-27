import { defineEntitySurface } from '@erp/kit/entity';
import { ISO_CURRENCY_OPTIONS } from '@erp/kit/formDefaults';
import { LEAD_TIME_OPTIONS } from '../lib/formChoices';

const PACK_NAMES = ['Case', 'Box', 'Carton', 'Pack', 'Dozen', 'Pallet'].map((name) => ({
  value: name,
  label: name,
}));

/** What each supplier charges for each product: `VendorItem`. */
export const supplierPricesSurface = defineEntitySurface({
  id: 'supplier-prices',
  entity: 'VendorItem',
  title: 'Supplier prices',
  noun: 'Supplier price',
  description:
    'What each supplier charges. New order lines take the price for their quantity and day.',
  resource: 'purchaseorder',
  titleField: 'product_id',
  defaultSort: '-created_at',
  searchFields: ['supplier_sku', 'notes'],
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  loadPresets: () => import('../lib/supplierPresets').then((m) => m.SUPPLIER_PRICE_PRESETS),
  fields: [
    {
      key: 'product_id',
      label: 'Product',
      type: 'ref',
      refEntity: 'Product',
      required: true,
      column: true,
    },
    {
      key: 'product_variant_id',
      label: 'Variant',
      type: 'ref',
      refEntity: 'ProductVariant',
      column: false,
      hint: 'Leave empty when every variant costs the same.',
    },
    {
      key: 'vendor_id',
      label: 'Supplier',
      type: 'ref',
      refEntity: 'Vendor',
      required: true,
      column: true,
    },
    {
      key: 'unit_price',
      label: 'Price for one',
      type: 'money',
      required: true,
      column: true,
      hint: 'For one pack when a pack is named below, else for one of the product.',
      placeholder: '12.40',
    },
    {
      key: 'unit_of_measure',
      label: 'Pack',
      type: 'text',
      column: true,
      suggestions: PACK_NAMES,
      hint: 'Name it when the supplier sells by the case or box. Leave it empty for single units.',
    },
    {
      key: 'units_per_pack',
      label: 'One pack holds',
      type: 'number',
      column: true,
      hint: 'Empty uses the size of that pack on the product.',
      placeholder: '24',
    },
    {
      key: 'currency',
      label: 'Currency',
      type: 'text',
      column: true,
      suggestions: ISO_CURRENCY_OPTIONS,
      hint: 'Empty uses the supplier’s currency. Orders in another currency do not use this price.',
    },
    {
      key: 'min_quantity',
      label: 'From quantity',
      type: 'number',
      column: true,
      defaultValue: 0,
      hint: 'The least you must order to get this price, in packs when it is for a pack. 0 for any quantity.',
      placeholder: '10',
    },
    {
      key: 'valid_from',
      label: 'Starts',
      type: 'date',
      column: true,
      hint: 'A price that starts later replaces the one before it.',
      defaultFrom: 'today',
    },
    { key: 'valid_to', label: 'Ends', type: 'date', column: true },
    {
      key: 'supplier_sku',
      label: 'Supplier’s code',
      type: 'text',
      column: true,
      placeholder: 'NV-2210',
    },
    {
      key: 'lead_time_days',
      label: 'Days to deliver',
      type: 'number',
      column: false,
      suggestions: LEAD_TIME_OPTIONS,
    },
    {
      key: 'notes',
      label: 'Notes',
      type: 'longtext',
      column: false,
      placeholder: 'Price agreed by email. Valid while stock lasts.',
    },
  ],
});
