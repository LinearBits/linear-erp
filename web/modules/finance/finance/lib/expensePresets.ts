import type { ErpFormPreset } from '@erp/kit/entity';

export const EXPENSE_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'office-supplies',
    label: 'Store / Office Supplies',
    description: 'Stationery, packaging materials, and everyday shop consumables.',
    values: {
      category: 'supplies',
      description: 'Store and office supplies',
    },
  },
  {
    id: 'monthly-rent',
    label: 'Monthly Rent',
    description: 'Recurring premises or warehouse lease expense.',
    values: {
      category: 'rent',
      description: 'Monthly premises rent',
    },
  },
  {
    id: 'utilities-internet',
    label: 'Utilities & Internet',
    description: 'Electricity, water, gas, phone, and internet bills.',
    values: {
      category: 'utilities',
      description: 'Utilities and internet service',
    },
  },
  {
    id: 'transport-delivery',
    label: 'Transport & Delivery',
    description: 'Local courier charges, fuel, and delivery expenses.',
    values: {
      category: 'transport',
      description: 'Local transport and delivery',
    },
  },
];
