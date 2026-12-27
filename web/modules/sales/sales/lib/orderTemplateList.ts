import type { DraftTemplate } from '@erp/components/templates/DraftTemplateBar';
import type { DocKind } from './orderComposer';

const QUOTES = 'Quotations';
const ORDERS = 'Orders';
const INVOICES = 'Invoices';

interface StartingDocument {
  readonly id: string;
  readonly title: string;
  readonly description: string;
  readonly category: string;
  readonly kinds: readonly DocKind[];
  readonly values: Readonly<Record<string, unknown>>;
}

const line = (description: string, quantity = 1) => ({ description, quantity });

/**
 * Documents to start from. They hold no price and no customer: quotations and
 * orders sell products, which are picked on their lines, and an invoice may
 * have lines in words alone. Payment terms come from the customer unless the
 * title is about them, and a text promises only what the description says.
 */
const STARTING_DOCUMENTS: readonly StartingDocument[] = [
  {
    id: 'service-quote',
    title: 'Service quote',
    description: 'Work at an agreed price: 30% before it starts, the rest when it is finished.',
    category: QUOTES,
    kinds: ['Quotation'],
    values: {
      valid_until: '@today+30d',
      deposit_percent: 30,
      terms:
        'The price covers the work listed above.\nWork is booked once the deposit is paid. The balance is due when the work is finished.',
    },
  },
  {
    id: 'product-quote',
    title: 'Product quote',
    description: 'Goods from stock at prices held for two weeks.',
    category: QUOTES,
    kinds: ['Quotation'],
    values: {
      valid_until: '@today+14d',
      terms: 'Prices are held until the date above.',
    },
  },
  {
    id: 'project-quote',
    title: 'Project quote in stages',
    description: 'A longer job paid in three parts: 40% to start, 30% halfway and 30% at the end.',
    category: QUOTES,
    kinds: ['Quotation'],
    values: {
      valid_until: '@today+30d',
      deposit_percent: 40,
      terms:
        'Payment in three parts: 40% to start, 30% halfway, and 30% when the work is handed over.',
    },
  },
  {
    id: 'made-to-order-quote',
    title: 'Made-to-order quote',
    description: 'Custom pieces, with half paid before they are made.',
    category: QUOTES,
    kinds: ['Quotation'],
    values: {
      valid_until: '@today+14d',
      deposit_percent: 50,
      terms: 'We start making your order once the deposit is paid.',
    },
  },
  {
    id: 'repair-estimate',
    title: 'Repair estimate',
    description: 'A first estimate that can change once the item is opened up.',
    category: QUOTES,
    kinds: ['Quotation'],
    values: {
      valid_until: '@today+14d',
      terms: 'This is an estimate. The price can change once we have opened the item.',
    },
  },
  {
    id: 'event-quote',
    title: 'Event quote',
    description: 'A date held for a week, confirmed with a 50% deposit.',
    category: QUOTES,
    kinds: ['Quotation'],
    values: {
      valid_until: '@today+7d',
      deposit_percent: 50,
      terms: 'Your date is held until this quotation ends and is booked when the deposit is paid.',
    },
  },
  {
    id: 'bulk-quote',
    title: 'Bulk order quote',
    description: 'A large quantity at a price that ends with the month.',
    category: QUOTES,
    kinds: ['Quotation'],
    values: {
      valid_until: '@monthEnd',
      terms: 'These prices are for the full quantities above.',
    },
  },
  {
    id: 'wholesale-order',
    title: 'Wholesale order',
    description: 'A trade customer, delivered in two weeks.',
    category: ORDERS,
    kinds: ['SalesOrder'],
    values: {
      delivery_date: '@today+14d',
      terms_and_conditions:
        'Please check the cartons against the delivery note on arrival and tell us about any shortage.',
    },
  },
  {
    id: 'rush-order',
    title: 'Rush order',
    description: 'Goes out in two days, ahead of the usual queue.',
    category: ORDERS,
    kinds: ['SalesOrder'],
    values: {
      delivery_date: '@today+2d',
      notes: 'Rush order. Pick and pack this one first and call the customer when it leaves.',
    },
  },
  {
    id: 'preorder',
    title: 'Preorder',
    description: 'Goods that have not arrived yet: 25% now, the rest when they arrive.',
    category: ORDERS,
    kinds: ['SalesOrder'],
    values: {
      deposit_percent: 25,
      notes: 'Preorder. Delivery is arranged when the goods arrive.',
      terms_and_conditions: 'The balance is due when the goods arrive.',
    },
  },
  {
    id: 'pay-first-order',
    title: 'Pay before shipping',
    description:
      'Payment terms become “Due on receipt” with 100% asked for up front. The order ships once it is paid.',
    category: ORDERS,
    kinds: ['SalesOrder'],
    values: {
      deposit_percent: 100,
      payment_terms: 'immediate',
      terms_and_conditions: 'The order ships after the full payment arrives.',
    },
  },
  {
    id: 'pickup-order',
    title: 'Customer pickup',
    description: 'Ready tomorrow for the customer to collect.',
    category: ORDERS,
    kinds: ['SalesOrder'],
    values: {
      delivery_date: '@tomorrow',
      notes: 'The customer collects this order. Keep it at the counter and check the name.',
    },
  },
  {
    id: 'weekly-order',
    title: 'Weekly standing order',
    description: 'The usual goods for next Monday.',
    category: ORDERS,
    kinds: ['SalesOrder'],
    values: {
      delivery_date: '@next:monday',
      notes: 'Weekly order.',
    },
  },
  {
    id: 'made-to-order',
    title: 'Made-to-order',
    description: 'Half paid now, ready in about six weeks.',
    category: ORDERS,
    kinds: ['SalesOrder'],
    values: {
      delivery_date: '@today+42d',
      deposit_percent: 50,
      notes: 'Made to order. Attach the approved drawing or sample before work starts.',
    },
  },
  {
    id: 'deposit-invoice',
    title: 'Deposit invoice',
    description: 'The first payment of a job. The note says it is taken off the final invoice.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      lines: [line('Deposit to book the work')],
      notes: 'This amount is taken off the final invoice.',
    },
  },
  {
    id: 'balance-invoice',
    title: 'Final balance',
    description: 'What is left to pay once the work is handed over.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      lines: [line('Balance on completion')],
      notes: 'Thank you for your business.',
    },
  },
  {
    id: 'retainer-invoice',
    title: 'Monthly retainer',
    description: 'A fixed fee for the month, named on the line.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      lines: [line('Retainer for {{@month}}')],
    },
  },
  {
    id: 'hours-invoice',
    title: 'Hours and materials',
    description: 'Labor by the hour, with materials and travel on their own lines.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      lines: [line('Labor, hours'), line('Materials'), line('Travel')],
    },
  },
  {
    id: 'consulting-invoice',
    title: 'Consulting days',
    description: 'Days worked in the month, with travel at cost.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      lines: [line('Consulting in {{@month}}, days'), line('Travel and lodging at cost')],
    },
  },
  {
    id: 'rent-invoice',
    title: 'Monthly rent',
    description: 'Rent and service charge for the month.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      lines: [line('Rent for {{@month}}'), line('Service charge for {{@month}}')],
    },
  },
  {
    id: 'maintenance-invoice',
    title: 'Maintenance plan',
    description: 'A service plan billed by the quarter.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      lines: [line('Maintenance plan for {{@quarter}}')],
    },
  },
  {
    id: 'installation-invoice',
    title: 'Delivery and installation',
    description: 'Goods from the catalog plus the work of fitting them.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      lines: [line('Delivery'), line('Installation on site')],
    },
  },
  {
    id: 'training-invoice',
    title: 'Training session',
    description: 'Places on a course, with the printed material.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      lines: [line('Training session, places'), line('Printed course material')],
    },
  },
  {
    id: 'costs-invoice',
    title: 'Costs to pass on',
    description: 'What you paid for the customer, billed at cost.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      lines: [line('Materials bought for you, at cost'), line('Shipping and customs, at cost')],
    },
  },
];

export const ORDER_TEMPLATES: readonly DraftTemplate[] = STARTING_DOCUMENTS.map(
  ({ kinds, values, ...template }) => ({ ...template, payload: { kinds, ...values } }),
);
