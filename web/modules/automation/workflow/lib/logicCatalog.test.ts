import { describe, expect, it } from 'vitest';
import {
  groupByApp,
  isHookRule,
  readLogicCatalog,
  readLogicTemplates,
  sampleInput,
} from './logicCatalog';

const catalog = readLogicCatalog({
  entries: [
    {
      key: 'pricing.resolve',
      title: 'Pricing resolution',
      module: 'sales',
      source: 'company_override',
      published: true,
      hasUnpublishedChanges: true,
      inputSchema: { properties: { product_id: {}, quantity: {} } },
    },
    {
      key: 'promotions.stack_policy',
      title: 'Promotion stack policy',
      module: 'sales',
      source: 'platform_default',
      published: true,
    },
    {
      key: 'pos.checkout.validate',
      title: 'Checkout',
      module: 'pos',
      source: 'tenant_override',
      published: true,
    },
    { key: 'hr.leave', title: 'Leave', module: 'hr', status: 'draft' },
    { title: 'no key' },
  ],
});

describe('logic catalog', () => {
  it('reads rules with their live source and schema fields', () => {
    expect(catalog).toHaveLength(4);
    expect(catalog[0]).toMatchObject({
      source: 'company',
      inputs: ['product_id', 'quantity'],
      outputs: [],
    });
    expect(catalog.map((r) => r.source)).toEqual(['company', 'platform', 'tenant', 'platform']);
  });

  it('puts rules under the name of their app, the company’s own tables last', () => {
    const [approval, table] = readLogicCatalog({
      entries: [
        { key: 'approval.route', title: 'Approval routing', module: 'system' },
        { key: 'custom.carrier', title: 'Carrier by weight', module: 'custom' },
      ],
    });
    const titles: Readonly<Record<string, string>> = {
      sales: 'Sales',
      pos: 'Point of sale',
      hr: 'People',
    };
    expect(
      groupByApp([table!, ...catalog, approval!], (code) => titles[code] ?? code).map((group) => [
        group.title,
        group.rules.map((rule) => rule.title),
      ]),
    ).toEqual([
      ['Every app', ['Approval routing']],
      ['People', ['Leave']],
      ['Point of sale', ['Checkout']],
      ['Sales', ['Pricing resolution', 'Promotion stack policy']],
      ['Tables of your own', ['Carrier by weight']],
    ]);
    expect(catalog[0]?.title).toBe('Pricing resolution');
  });

  it('reads where a rule of the company stands and tells it from the others', () => {
    const [rule] = readLogicCatalog({
      entries: [
        {
          key: 'record.salesorder.create',
          title: 'Large orders',
          module: 'sales',
          source: 'company_override',
          hook: { when: 'When a sales order is created', entity: 'SalesOrder', moment: 'create' },
        },
      ],
    });
    expect(rule?.hook).toEqual({
      when: 'When a sales order is created',
      entity: 'SalesOrder',
      moment: 'create',
      function: undefined,
    });
    expect(isHookRule(rule!)).toBe(true);
    expect(isHookRule('action.sellMembership')).toBe(true);
    expect(isHookRule('custom.shipping')).toBe(false);
    expect(catalog[0]?.hook).toBeUndefined();
  });

  it('starts a scenario from the first example a schema gives', () => {
    expect(
      sampleInput({
        required: ['entity_type'],
        properties: {
          entity_type: { type: 'string', examples: ['purchase_order', 'expense'] },
          amount: { type: 'number' },
        },
      }),
    ).toEqual({ entity_type: 'purchase_order', amount: 100 });
  });

  it('makes up no record and no role to start a scenario from', () => {
    expect(
      sampleInput({
        required: ['customer_id', 'points_balance', 'approver_role'],
        properties: {
          customer_id: { type: 'string' },
          points_balance: { type: 'number' },
          approver_role: { type: 'string' },
        },
      }),
    ).toEqual({ points_balance: 100 });
  });

  it('reads whether a rule comes only as an example, and the switch it has', () => {
    const [pricing, tax] = readLogicCatalog({
      entries: [
        {
          key: 'pricing.resolve',
          title: 'Pricing resolution',
          hook: { when: 'When an item is priced' },
          example: true,
          switch: { flag: 'pricing_rules', on: true, set: false },
        },
        { key: 'tax.determine_rate', title: 'Tax', switch: { on: true } },
      ],
    });
    expect(pricing).toMatchObject({
      hook: { when: 'When an item is priced' },
      example: true,
      switch: { flag: 'pricing_rules', on: true, set: false },
    });
    expect(tax?.example).toBe(false);
    expect(tax?.switch).toBeUndefined();
  });

  it('reads starter templates', () => {
    const templates = readLogicTemplates({
      templates: [
        {
          id: 'platform:pricing.resolve',
          logicKey: 'pricing.resolve',
          name: 'Default',
          hasTable: true,
          installable: true,
        },
        { id: 'tenant-tier:pricing.resolve', logicKey: 'pricing.resolve', installable: false },
        { id: 'x' },
      ],
    });
    expect(templates).toHaveLength(2);
    expect(templates[1]?.name).toBe('pricing.resolve');
  });
});
