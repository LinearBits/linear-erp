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
 * have lines in words alone.
 */
const STARTING_DOCUMENTS: readonly StartingDocument[] = [
  {
    id: 'service-quote',
    title: 'Service quote',
    description: 'Work at an agreed price, with a third asked for before it starts.',
    category: QUOTES,
    kinds: ['Quotation'],
    values: {
      valid_until: '@today+30d',
      deposit_percent: 30,
      terms:
        'The price covers the work listed above. Anything extra is agreed in writing before we start it.\nWork is booked once the deposit is paid. The balance is due when the work is finished.',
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
      terms:
        'Prices are held until the date above. Items are set aside once you confirm the order.\nDelivery is not included unless it is listed above.',
    },
  },
  {
    id: 'project-quote',
    title: 'Project quote in stages',
    description: 'A longer job paid in three parts as it moves along.',
    category: QUOTES,
    kinds: ['Quotation'],
    values: {
      valid_until: '@today+30d',
      deposit_percent: 40,
      terms:
        'Payment in three parts: 40% to start, 30% halfway, and 30% when the work is handed over.\nThe timeline starts when we have the deposit and everything we need from you.',
      notes: 'Each stage is shown to you for approval before the next one begins.',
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
      terms:
        'We start making your order once you approve the final details and pay the deposit.\nColors and sizes can vary slightly from samples and pictures.',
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
      terms:
        'This is an estimate. If we find more work than expected, we call you with a new price before going on.\nParts we replace are kept for you to see until you collect the item.',
    },
  },
  {
    id: 'event-quote',
    title: 'Event quote',
    description: 'A date held for a week, confirmed with a deposit.',
    category: QUOTES,
    kinds: ['Quotation'],
    values: {
      valid_until: '@today+7d',
      deposit_percent: 50,
      terms:
        'Your date is held until this quotation ends and is booked when the deposit is paid.\nPlease confirm the final number of guests 7 days before the event.',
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
      deposit_percent: 25,
      terms:
        'These prices are for the full quantities above. A smaller order is priced again.\nLarge orders can arrive in more than one delivery.',
    },
  },
  {
    id: 'wholesale-order',
    title: 'Wholesale order',
    description: 'A trade customer paying in 30 days, delivered in two weeks.',
    category: ORDERS,
    kinds: ['SalesOrder'],
    values: {
      delivery_date: '@today+14d',
      payment_terms: 'net_30',
      terms_and_conditions:
        'Please check the cartons against the delivery note on arrival and tell us about shortages within 3 days.',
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
      payment_terms: 'immediate',
      notes: 'Rush order. Pick and pack this one first and call the customer when it leaves.',
    },
  },
  {
    id: 'preorder',
    title: 'Preorder',
    description: 'Goods that have not arrived yet, with a part paid now.',
    category: ORDERS,
    kinds: ['SalesOrder'],
    values: {
      deposit_percent: 25,
      payment_terms: 'immediate',
      notes: 'Preorder. Delivery is arranged when the goods arrive.',
      terms_and_conditions:
        'The balance is due when the goods arrive. We write to you with the delivery day as soon as we have it.',
    },
  },
  {
    id: 'pay-first-order',
    title: 'Pay before shipping',
    description: 'A first order, or a customer without credit: paid in full, then sent.',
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
      payment_terms: 'immediate',
      notes: 'The customer collects this order. Keep it at the counter and check the name.',
    },
  },
  {
    id: 'weekly-order',
    title: 'Weekly standing order',
    description: 'The usual goods for next Monday, billed by the week.',
    category: ORDERS,
    kinds: ['SalesOrder'],
    values: {
      delivery_date: '@next:monday',
      payment_terms: 'net_7',
      notes: 'Weekly order. Changes for the next week are due by Thursday noon.',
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
      payment_terms: 'immediate',
      notes: 'Made to order. Attach the approved drawing or sample before work starts.',
    },
  },
  {
    id: 'deposit-invoice',
    title: 'Deposit invoice',
    description: 'The first payment of a job, due straight away.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      payment_terms: 'immediate',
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
      payment_terms: 'net_7',
      lines: [line('Balance on completion')],
      notes: 'Thank you for your business. The deposit has already been taken off.',
    },
  },
  {
    id: 'retainer-invoice',
    title: 'Monthly retainer',
    description: 'A fixed fee for the month, named on the line.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      payment_terms: 'net_15',
      lines: [line('Retainer for {{@month}}')],
      notes: 'Hours that are not used do not carry over unless we agreed otherwise.',
    },
  },
  {
    id: 'hours-invoice',
    title: 'Hours and materials',
    description: 'Labor by the hour, with materials and travel on their own lines.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      payment_terms: 'net_15',
      lines: [line('Labor, hours'), line('Materials'), line('Travel')],
      notes: 'A copy of the time sheet is available on request.',
    },
  },
  {
    id: 'consulting-invoice',
    title: 'Consulting days',
    description: 'Days worked in the month, with travel at cost.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      payment_terms: 'net_30',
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
      payment_terms: 'net_7',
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
      payment_terms: 'net_30',
      lines: [line('Maintenance plan for {{@quarter}}')],
      notes: 'Includes planned visits. Repairs and parts are billed separately.',
    },
  },
  {
    id: 'installation-invoice',
    title: 'Delivery and installation',
    description: 'Goods from the catalog plus the work of fitting them.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      payment_terms: 'immediate',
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
      payment_terms: 'net_15',
      lines: [line('Training session, places', 10), line('Printed course material', 10)],
    },
  },
  {
    id: 'costs-invoice',
    title: 'Costs to pass on',
    description: 'What you paid for the customer, billed at cost.',
    category: INVOICES,
    kinds: ['Invoice'],
    values: {
      payment_terms: 'net_15',
      lines: [line('Materials bought for you, at cost'), line('Shipping and customs, at cost')],
      notes: 'Copies of the receipts are attached.',
    },
  },
];

export const ORDER_TEMPLATES: readonly DraftTemplate[] = STARTING_DOCUMENTS.map(
  ({ kinds, values, ...template }) => ({ ...template, payload: { kinds, ...values } }),
);
