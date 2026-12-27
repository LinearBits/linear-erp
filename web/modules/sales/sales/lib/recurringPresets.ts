import type { ErpFormPreset } from '@erp/kit/entity';

/** Payment terms are the customer's own: a preset would change them without saying so. */
export const RECURRING_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'monthly-retainer',
    label: 'Monthly retainer',
    category: 'Services',
    description: 'The same fee on the first of every month.',
    values: {
      name: 'Monthly retainer',
      frequency: 'monthly',
      next_date: '@monthStart+1m',
      auto_issue: true,
      auto_email: false,
      items: [{ description: 'Monthly retainer', quantity: 1 }],
    },
  },
  {
    id: 'support-plan',
    label: 'Support and maintenance',
    category: 'Services',
    description: 'A support plan billed every quarter.',
    values: {
      name: 'Support and maintenance',
      frequency: 'quarterly',
      next_date: '@quarterStart+3m',
      auto_issue: true,
      auto_email: false,
      items: [{ description: 'Support and maintenance for the quarter', quantity: 1 }],
    },
  },
  {
    id: 'annual-license',
    label: 'Yearly license renewal',
    category: 'Services',
    description: 'Waits as a draft each year, so you can check the price before it goes out.',
    values: {
      name: 'Yearly license renewal',
      frequency: 'yearly',
      next_date: '@today+1y',
      auto_issue: false,
      auto_email: false,
      items: [{ description: 'License for 12 months', quantity: 1 }],
    },
  },
  {
    id: 'service-visits',
    label: 'Weekly cleaning or service visit',
    category: 'Services',
    description: 'One visit a week, billed every Monday.',
    values: {
      name: 'Weekly service visit',
      frequency: 'weekly',
      next_date: '@next:monday',
      auto_issue: true,
      auto_email: false,
      items: [{ description: 'Service visit', quantity: 1 }],
    },
  },
  {
    id: 'rent',
    label: 'Rent for a unit or office',
    category: 'Rent and leases',
    description: 'Rent and a separate line for shared costs, on the first of the month.',
    values: {
      name: 'Rent',
      frequency: 'monthly',
      next_date: '@monthStart+1m',
      auto_issue: true,
      auto_email: false,
      items: [
        { description: 'Rent for the month', quantity: 1 },
        { description: 'Service charge', quantity: 1 },
      ],
    },
  },
  {
    id: 'equipment-lease',
    label: 'Equipment lease, 12 months',
    category: 'Rent and leases',
    description: 'Twelve monthly invoices, then it stops by itself.',
    values: {
      name: 'Equipment lease',
      frequency: 'monthly',
      next_date: '@monthStart+1m',
      end_date: '@monthStart+12m',
      auto_issue: true,
      auto_email: false,
      items: [{ description: 'Equipment lease for the month', quantity: 1 }],
    },
  },
  {
    id: 'standing-order',
    label: 'Weekly standing order',
    category: 'Goods',
    description:
      'Regular goods for one customer. Each draft waits for you, because issuing it takes stock.',
    values: {
      name: 'Weekly standing order',
      frequency: 'weekly',
      next_date: '@next:monday',
      auto_issue: false,
      auto_email: false,
      notes: 'Regular weekly delivery.',
    },
  },
];
