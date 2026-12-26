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
