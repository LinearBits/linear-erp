import type { ErpFormPreset, ErpStarterTemplate } from '@erp/kit/entity';

export const WAREHOUSE_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'main',
    label: 'Main warehouse',
    category: 'Buildings',
    description: 'Where most goods arrive and wait.',
    values: { name: 'Main warehouse', code: 'MAIN', warehouse_type: 'main', is_active: true },
  },
  {
    id: 'branch',
    label: 'Shop or branch',
    category: 'Buildings',
    description: 'Stock you sell from in one shop.',
    values: { warehouse_type: 'branch', is_active: true },
  },
  {
    id: 'outlet',
    label: 'Outlet',
    category: 'Buildings',
    description: 'Last season and items with small flaws.',
    values: { name: 'Outlet', code: 'OUT', warehouse_type: 'outlet', is_active: true },
  },
  {
    id: 'partner',
    label: 'Goods held by a partner',
    category: 'Buildings',
    description: 'Your stock in someone else’s shop or a storage company.',
    values: { name: 'Partner storage', code: 'PARTNER', warehouse_type: 'branch', is_active: true },
  },
  {
    id: 'van',
    label: 'Van or truck',
    category: 'On the move',
    description: 'What a driver carries for the day.',
    values: { name: 'Delivery van', code: 'VAN-1', warehouse_type: 'transit', is_active: true },
  },
  {
    id: 'damaged',
    label: 'Damaged goods',
    category: 'Not for sale',
    description: 'Kept apart, so nobody sells them by mistake.',
    values: { name: 'Damaged goods', code: 'DAMAGED', warehouse_type: 'virtual', is_active: true },
  },
];

export const WAREHOUSE_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'back-room',
    label: 'Back room',
    category: 'Buildings',
    description: 'Extra stock behind the shop.',
    matchField: 'code',
    payload: { name: 'Back room', code: 'BACK', warehouse_type: 'branch', is_active: true },
  },
  {
    id: 'cold-storage',
    label: 'Cold storage',
    category: 'Buildings',
    description: 'Fridge or freezer goods, counted apart.',
    matchField: 'code',
    payload: { name: 'Cold storage', code: 'COLD', warehouse_type: 'branch', is_active: true },
  },
  {
    id: 'on-the-way',
    label: 'On the way',
    category: 'On the move',
    description: 'Goods that left one place and have not reached the next.',
    matchField: 'code',
    payload: { name: 'On the way', code: 'TRANSIT', warehouse_type: 'transit', is_active: true },
  },
  {
    id: 'returns-check',
    label: 'Returns to check',
    category: 'Not for sale',
    description: 'Returned goods until someone looks at them.',
    matchField: 'code',
    payload: {
      name: 'Returns to check',
      code: 'RETURNS',
      warehouse_type: 'virtual',
      is_active: true,
    },
  },
  {
    id: 'damaged',
    label: 'Damaged goods',
    category: 'Not for sale',
    description: 'Kept apart, so nobody sells them by mistake.',
    matchField: 'code',
    payload: { name: 'Damaged goods', code: 'DAMAGED', warehouse_type: 'virtual', is_active: true },
  },
  {
    id: 'display',
    label: 'Display and samples',
    category: 'Not for sale',
    description: 'Pieces shown in the shop or lent for photos.',
    matchField: 'code',
    payload: {
      name: 'Display and samples',
      code: 'DISPLAY',
      warehouse_type: 'virtual',
      is_active: true,
    },
  },
];
