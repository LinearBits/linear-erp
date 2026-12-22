import type { ErpFieldOption } from './entity';

/** `FixedAsset.category`: the asset types the register groups by, and a supplier bill line buys. */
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
