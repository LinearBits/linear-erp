import type { ErpFormPreset, ErpStarterTemplate } from '@erp/kit/entity';

export const PRODUCT_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'retail-stocked',
    label: 'Retail Stocked Item',
    description: 'Standard countable unit tracked in inventory and sold at the till.',
    values: {
      product_type: 'standard',
      unit_of_measure: 'unit',
      track_inventory: true,
      available_in_pos: true,
      is_active: true,
      reorder_level: 10,
    },
  },
  {
    id: 'weighed-bulk',
    label: 'Weighed / Bulk Good (kg)',
    description: 'Stocked item priced and measured by kilogram.',
    values: {
      product_type: 'standard',
      unit_of_measure: 'kg',
      track_inventory: true,
      available_in_pos: true,
      is_active: true,
      reorder_level: 5,
    },
  },
  {
    id: 'bundle-recipe',
    label: 'Bundle or Recipe',
    description:
      'One price for several items, such as a gift box, a combo or a dish. Its parts leave stock.',
    values: {
      product_type: 'bundle',
      unit_of_measure: 'unit',
      track_inventory: false,
      available_in_pos: true,
      is_active: true,
    },
  },
  {
    id: 'billable-service',
    label: 'Billable Service (hr)',
    description: 'Non-stocked labor or service billed by the hour.',
    values: {
      product_type: 'service',
      unit_of_measure: 'hr',
      track_inventory: false,
      available_in_pos: true,
      is_active: true,
    },
  },
  {
    id: 'digital-product',
    label: 'Digital Product',
    description: 'Downloadable or license product with no physical stock.',
    values: {
      product_type: 'digital',
      unit_of_measure: 'unit',
      track_inventory: false,
      available_in_pos: false,
      is_active: true,
    },
  },
];

export const CATEGORY_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'general-merchandise',
    label: 'General Merchandise',
    description: 'Everyday retail goods and core store inventory.',
    payload: {
      name: 'General Merchandise',
      code: 'GEN',
      is_active: true,
      description: 'Everyday retail goods and core store inventory.',
    },
  },
  {
    id: 'food-beverage',
    label: 'Food & Beverage',
    description: 'Groceries, prepared items, drinks, and perishables.',
    payload: {
      name: 'Food & Beverage',
      code: 'FNB',
      is_active: true,
      description: 'Groceries, prepared items, drinks, and perishables.',
    },
  },
  {
    id: 'apparel-accessories',
    label: 'Apparel & Accessories',
    description: 'Clothing, footwear, and fashion accessories.',
    payload: {
      name: 'Apparel & Accessories',
      code: 'APP',
      is_active: true,
      description: 'Clothing, footwear, and fashion accessories.',
    },
  },
  {
    id: 'electronics',
    label: 'Electronics',
    description: 'Consumer electronics, devices, cables, and peripherals.',
    payload: {
      name: 'Electronics',
      code: 'ELEC',
      is_active: true,
      description: 'Consumer electronics, devices, cables, and peripherals.',
    },
  },
  {
    id: 'services',
    label: 'Services',
    description: 'Consultations, repairs, delivery fees, and billable labor.',
    payload: {
      name: 'Services',
      code: 'SVC',
      is_active: true,
      description: 'Consultations, repairs, delivery fees, and billable labor.',
    },
  },
];

export const PACKAGE_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'single-pack',
    label: 'Single Pack (1)',
    description: 'Individual single-unit retail pack.',
    payload: {
      name: 'Single Pack (1)',
      units_per_package: 1,
      is_active: true,
      description: 'Individual single-unit retail pack.',
    },
  },
  {
    id: 'six-pack',
    label: 'Six-Pack (6)',
    description: 'Bundle of 6 individual units.',
    payload: {
      name: 'Six-Pack (6)',
      units_per_package: 6,
      is_active: true,
      description: 'Bundle of 6 individual units.',
    },
  },
  {
    id: 'dozen-box',
    label: 'Dozen Box (12)',
    description: 'Standard box containing 12 units.',
    payload: {
      name: 'Dozen Box (12)',
      units_per_package: 12,
      is_active: true,
      description: 'Standard box containing 12 units.',
    },
  },
  {
    id: 'case-24',
    label: 'Case of 24',
    description: 'Wholesale carton containing 24 units.',
    payload: {
      name: 'Case of 24',
      units_per_package: 24,
      is_active: true,
      description: 'Wholesale carton containing 24 units.',
    },
  },
  {
    id: 'euro-pallet',
    label: 'Euro Pallet (100)',
    description: 'Bulk shipping pallet holding 100 base units.',
    payload: {
      name: 'Euro Pallet (100)',
      units_per_package: 100,
      is_active: true,
      description: 'Bulk shipping pallet holding 100 base units.',
    },
  },
];
