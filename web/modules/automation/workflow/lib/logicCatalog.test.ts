import { describe, expect, it } from 'vitest';
import {
  catalogStats,
  filterRules,
  groupByModule,
  readLogicCatalog,
  readLogicTemplates,
  sortByTitle,
  templatesByKey,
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

  it('counts, filters and groups rules', () => {
    expect(catalogStats(catalog)).toEqual({
      total: 4,
      company: 1,
      tenant: 1,
      platform: 2,
      unpublished: 2,
    });
    expect(filterRules(catalog, 'platform', '').map((r) => r.key)).toEqual([
      'promotions.stack_policy',
      'hr.leave',
    ]);
    expect(filterRules(catalog, '', 'CHECKOUT').map((r) => r.key)).toEqual([
      'pos.checkout.validate',
    ]);
    expect(groupByModule(catalog).map((g) => [g.module, g.rules.map((r) => r.title)])).toEqual([
      ['hr', ['Leave']],
      ['pos', ['Checkout']],
      ['sales', ['Pricing resolution', 'Promotion stack policy']],
    ]);
  });

  it('lists rules in title order without touching the catalog', () => {
    expect(sortByTitle(catalog).map((r) => r.title)).toEqual([
      'Checkout',
      'Leave',
      'Pricing resolution',
      'Promotion stack policy',
    ]);
    expect(catalog[0]?.title).toBe('Pricing resolution');
  });

  it('reads starter templates and indexes them by rule', () => {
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
    expect(templatesByKey(templates).get('pricing.resolve')).toHaveLength(2);
  });
});
