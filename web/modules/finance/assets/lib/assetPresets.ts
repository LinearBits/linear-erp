import type { ErpFormPreset, ErpStarterTemplate } from '@erp/kit/entity';

export const FIXED_ASSET_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'laptop-computer',
    label: 'Laptop / Computer (36m)',
    description: '3-year straight-line IT equipment depreciation.',
    values: {
      category: 'computers',
      useful_life_months: 36,
      depreciation_method: 'straight_line',
    },
  },
  {
    id: 'furniture-fixtures',
    label: 'Furniture & Fixtures (60m)',
    description: '5-year straight-line depreciation for desks, shelving, and fittings.',
    values: {
      category: 'furniture',
      useful_life_months: 60,
      depreciation_method: 'straight_line',
    },
  },
  {
    id: 'delivery-vehicle',
    label: 'Delivery Vehicle (60m)',
    description: '5-year declining-balance depreciation for vans and fleet vehicles.',
    values: {
      category: 'vehicles',
      useful_life_months: 60,
      depreciation_method: 'declining_balance',
    },
  },
  {
    id: 'store-equipment',
    label: 'Store Equipment (84m)',
    description: '7-year straight-line depreciation for commercial machinery and store fixtures.',
    values: {
      category: 'equipment',
      useful_life_months: 84,
      depreciation_method: 'straight_line',
    },
  },
];

export const ASSET_CATEGORY_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'computers-it',
    label: 'Computers & IT Equipment',
    description: '36-month straight-line schedule for laptops, servers, and POS hardware.',
    payload: {
      name: 'Computers & IT Equipment',
      category_code: 'IT',
      depreciation_method: 'straight_line',
      useful_life_months: 36,
      status: 'active',
      description: 'Laptops, POS terminals, servers, and networking hardware.',
    },
  },
  {
    id: 'furniture-fixtures',
    label: 'Furniture & Fixtures',
    description: '60-month straight-line schedule for desks, shelving, and store fittings.',
    payload: {
      name: 'Furniture & Fixtures',
      category_code: 'FURN',
      depreciation_method: 'straight_line',
      useful_life_months: 60,
      status: 'active',
      description: 'Shelving, counters, desks, and store fittings.',
    },
  },
  {
    id: 'store-equipment',
    label: 'Store & Warehouse Equipment',
    description: '84-month straight-line schedule for commercial appliances and machinery.',
    payload: {
      name: 'Store & Warehouse Equipment',
      category_code: 'EQUIP',
      depreciation_method: 'straight_line',
      useful_life_months: 84,
      status: 'active',
      description: 'Refrigeration, kitchen appliances, and warehouse machinery.',
    },
  },
  {
    id: 'vehicles',
    label: 'Vehicles & Delivery Fleet',
    description: '60-month declining-balance schedule for vans and delivery vehicles.',
    payload: {
      name: 'Vehicles & Delivery Fleet',
      category_code: 'VEH',
      depreciation_method: 'declining_balance',
      useful_life_months: 60,
      status: 'active',
      description: 'Delivery vans, trucks, and company vehicles.',
    },
  },
  {
    id: 'buildings-leasehold',
    label: 'Buildings & Leasehold Improvements',
    description: '240-month straight-line schedule for premises and structural renovations.',
    payload: {
      name: 'Buildings & Leasehold Improvements',
      category_code: 'BLDG',
      depreciation_method: 'straight_line',
      useful_life_months: 240,
      status: 'active',
      description: 'Owned premises and long-term structural renovations.',
    },
  },
];
