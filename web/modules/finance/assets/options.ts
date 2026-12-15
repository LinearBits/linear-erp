import type { ErpFieldOption } from '@erp/kit/entity';

/** `FixedAsset.category`: the asset types the register groups by. */
export const ASSET_CATEGORIES: readonly ErpFieldOption[] = [
  { value: 'land', label: 'Land' },
  { value: 'buildings', label: 'Buildings' },
  { value: 'machinery', label: 'Machinery' },
  { value: 'vehicles', label: 'Vehicles' },
  { value: 'furniture', label: 'Furniture' },
  { value: 'equipment', label: 'Equipment' },
  { value: 'computers', label: 'Computers' },
  { value: 'software', label: 'Software' },
  { value: 'other', label: 'Other' },
];

export const DEPRECIATION_METHODS: readonly ErpFieldOption[] = [
  { value: 'straight_line', label: 'Straight line' },
  { value: 'declining_balance', label: 'Declining balance' },
];
