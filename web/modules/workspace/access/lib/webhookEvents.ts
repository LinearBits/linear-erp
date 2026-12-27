/** Events a webhook can subscribe to, grouped as the picker shows them. */
export const WEBHOOK_EVENT_GROUPS: readonly {
  readonly title: string;
  readonly events: readonly { readonly value: string; readonly label: string }[];
}[] = [
  {
    title: 'Sales',
    events: [
      { value: 'sale.created', label: 'Sale made' },
      { value: 'sale.voided', label: 'Sale voided' },
      { value: 'order.created', label: 'Order placed' },
      { value: 'payment.received', label: 'Payment received' },
      { value: 'invoice.created', label: 'Invoice created' },
      { value: 'invoice.paid', label: 'Invoice paid' },
    ],
  },
  {
    title: 'Customers and products',
    events: [
      { value: 'customer.created', label: 'Customer added' },
      { value: 'customer.updated', label: 'Customer changed' },
      { value: 'product.created', label: 'Product added' },
      { value: 'product.updated', label: 'Product changed' },
      { value: 'stock.updated', label: 'Stock changed' },
      { value: 'stock.low', label: 'Stock low' },
    ],
  },
  {
    title: 'People and payroll',
    events: [
      { value: 'user.created', label: 'Person added' },
      { value: 'payroll_run.calculated', label: 'Payroll calculated' },
      { value: 'payroll_run.approved', label: 'Payroll approved' },
      { value: 'payroll_run.paid', label: 'Payroll paid' },
      { value: 'payslip.paid', label: 'Payslip paid' },
    ],
  },
];

const LABELS = new Map(
  WEBHOOK_EVENT_GROUPS.flatMap((g) => g.events.map((e) => [e.value, e.label] as const)),
);

export function webhookEventLabel(event: string): string {
  const known = LABELS.get(event);
  if (known) return known;
  const words = event.replace(/[._]+/g, ' ').trim();
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : event;
}

export interface WebhookPreset {
  readonly id: string;
  readonly title: string;
  /** Who usually wants these events. */
  readonly hint: string;
  readonly events: readonly string[];
  /** An example address for a system of this kind. */
  readonly address: string;
}

/** Sets of events that systems of one kind usually ask for. */
export const WEBHOOK_PRESETS: readonly WebhookPreset[] = [
  {
    id: 'orders',
    title: 'Orders and sales',
    hint: 'For a fulfillment or reporting system.',
    events: ['order.created', 'sale.created', 'sale.voided'],
    address: 'https://orders.example.com/hooks/new-order',
  },
  {
    id: 'money',
    title: 'Invoices and payments',
    hint: 'For an accounting system.',
    events: ['invoice.created', 'invoice.paid', 'payment.received'],
    address: 'https://accounting.example.com/hooks/invoices',
  },
  {
    id: 'stock',
    title: 'Low stock',
    hint: 'For a supplier or a team alert.',
    events: ['stock.low'],
    address: 'https://alerts.example.com/hooks/low-stock',
  },
  {
    id: 'catalog',
    title: 'Products and stock levels',
    hint: 'For an online store that shows what you have.',
    events: ['product.created', 'product.updated', 'stock.updated'],
    address: 'https://store.example.com/hooks/catalog',
  },
  {
    id: 'customers',
    title: 'Customers',
    hint: 'For a mailing list or customer database.',
    events: ['customer.created', 'customer.updated'],
    address: 'https://crm.example.com/hooks/customers',
  },
  {
    id: 'people',
    title: 'New people',
    hint: 'For setting up accounts and equipment.',
    events: ['user.created'],
    address: 'https://it.example.com/hooks/new-person',
  },
  {
    id: 'payroll',
    title: 'Payroll',
    hint: 'For a payroll or bank file system. Holds pay details.',
    events: ['payroll_run.approved', 'payroll_run.paid', 'payslip.paid'],
    address: 'https://payroll.example.com/hooks/runs',
  },
];

export const holdsPreset = (events: readonly string[], preset: WebhookPreset): boolean =>
  preset.events.every((event) => events.includes(event));

/**
 * Turns a preset on or off in a selection. Turning one on keeps what was
 * chosen, unless that is only `untouched`, what the form opened with. No event
 * is in two presets, so turning one off never breaks another.
 */
export function togglePreset(
  events: readonly string[],
  preset: WebhookPreset,
  untouched: boolean,
): readonly string[] {
  if (untouched) return preset.events;
  if (!holdsPreset(events, preset)) return [...new Set([...events, ...preset.events])];
  return events.filter((event) => !preset.events.includes(event));
}

/** The server signs every delivery and refuses a secret outside these sizes. */
const SECRET_MIN = 16;
const SECRET_MAX = 150;

export function secretProblem(secret: string): string | null {
  const size = new TextEncoder().encode(secret).length;
  if (size === 0) return 'Enter a signing secret. Every delivery is signed with it.';
  if (size < SECRET_MIN) return `Use at least ${SECRET_MIN} characters.`;
  if (size > SECRET_MAX) return `Use ${SECRET_MAX} characters or fewer.`;
  return null;
}
