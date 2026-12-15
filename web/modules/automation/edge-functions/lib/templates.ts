export const DEFAULT_BODY = `function handle(input) {\n  return {\n    ok: true,\n    received: input,\n    timestamp: new Date().toISOString(),\n  };\n}`;

export const DEFAULT_PAYLOAD = '{\n  "hello": "world"\n}';

export interface StarterTemplate {
  readonly label: string;
  readonly name: string;
  readonly description: string;
  readonly body: string;
  readonly sample: string;
}

export const STARTER_TEMPLATES: readonly StarterTemplate[] = [
  {
    label: 'Price modifier',
    name: 'custom-tier-pricing',
    description: 'Applies a tiered percentage discount to line items.',
    body: `function handle(input) {\n  const amount = Number(input.amount || 0);\n  const discount = amount >= 1000 ? 0.12 : amount >= 250 ? 0.05 : 0;\n  return { amount, discountRate: discount, netAmount: Number((amount * (1 - discount)).toFixed(2)) };\n}`,
    sample: '{\n  "amount": 1250\n}',
  },
  {
    label: 'Webhook transformer',
    name: 'format-order-webhook',
    description: 'Normalizes an order event payload for external integrations.',
    body: `function handle(input) {\n  return {\n    event: "order.synced",\n    reference: String(input.order_number || "UNKNOWN"),\n    total: Number(input.total || 0),\n    itemCount: Array.isArray(input.items) ? input.items.length : 0,\n  };\n}`,
    sample: '{\n  "order_number": "SO-1042",\n  "total": 420,\n  "items": [{ "sku": "A1" }]\n}',
  },
  {
    label: 'Validator',
    name: 'validate-po-budget',
    description: 'Validates purchase order amounts against a department threshold.',
    body: `function handle(input) {\n  const total = Number(input.total || 0);\n  const limit = Number(input.limit || 5000);\n  return { approved: total <= limit, overBy: Math.max(0, total - limit) };\n}`,
    sample: '{\n  "total": 6200,\n  "limit": 5000\n}',
  },
];
