import type { ErpFormPreset } from '@erp/kit/entity';

export const FISCAL_PERIOD_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'this-month',
    label: 'This month',
    category: 'Months',
    description: 'The first to the last day.',
    values: {
      name: '{{@month}}',
      fiscal_year: '@year',
      start_date: '@monthStart',
      end_date: '@monthEnd',
    },
  },
  {
    id: 'next-month',
    label: 'Next month',
    category: 'Months',
    description: 'Ready before the month starts.',
    values: {
      name: '{{@month+1m}}',
      fiscal_year: '{{@year+1m}}',
      start_date: '@monthStart+1m',
      end_date: '@monthEnd+1m',
    },
  },
  {
    id: 'this-quarter',
    label: 'This quarter',
    category: 'Longer',
    description: 'Three months in one period.',
    values: {
      name: '{{@quarter}}',
      fiscal_year: '@year',
      start_date: '@quarterStart',
      end_date: '@quarterEnd',
    },
  },
  {
    id: 'this-year',
    label: 'This year',
    category: 'Longer',
    description: 'January to December.',
    values: {
      name: 'Year {{@year}}',
      fiscal_year: '@year',
      start_date: '@yearStart',
      end_date: '@yearEnd',
    },
  },
  {
    id: 'next-year',
    label: 'Next year',
    category: 'Longer',
    description: 'January to December.',
    values: {
      name: 'Year {{@year+1y}}',
      fiscal_year: '@year+1y',
      start_date: '@yearStart+1y',
      end_date: '@yearEnd+1y',
    },
  },
];

export const WITHHOLDING_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'professional',
    label: 'Professional services',
    category: 'When you pay suppliers',
    description: 'Lawyers, consultants and designers. Enter the rate your tax authority sets.',
    values: {
      code: 'PROF',
      name: 'Professional services',
      applies_to: 'supplier',
      is_active: true,
    },
  },
  {
    id: 'contractors',
    label: 'Contractors',
    category: 'When you pay suppliers',
    description: 'Building and repair work. Enter the rate your tax authority sets.',
    values: { code: 'CONTRACT', name: 'Contractors', applies_to: 'supplier', is_active: true },
  },
  {
    id: 'goods',
    label: 'Goods and supplies',
    category: 'When you pay suppliers',
    description: 'Enter the rate and the smallest bill it applies to.',
    values: { code: 'GOODS', name: 'Goods and supplies', applies_to: 'supplier', is_active: true },
  },
  {
    id: 'rent',
    label: 'Rent',
    category: 'When you pay suppliers',
    description: 'Rent paid to a landlord. Enter the rate your tax authority sets.',
    values: { code: 'RENT', name: 'Rent', applies_to: 'supplier', is_active: true },
  },
  {
    id: 'commission',
    label: 'Commissions',
    category: 'When you pay suppliers',
    description: 'Agents and brokers. Enter the rate your tax authority sets.',
    values: { code: 'COMM', name: 'Commissions', applies_to: 'supplier', is_active: true },
  },
  {
    id: 'by-customer',
    label: 'Kept back by a customer',
    category: 'When customers pay you',
    description: 'They pay you less and give you a certificate. Enter the rate they use.',
    values: {
      code: 'CUST',
      name: 'Kept back by customers',
      applies_to: 'customer',
      is_active: true,
    },
  },
];
