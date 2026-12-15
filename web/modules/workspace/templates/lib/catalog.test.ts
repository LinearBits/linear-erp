import { describe, expect, it } from 'vitest';
import { sortRowsBy } from '@erp/kit/sort';
import {
  BUNDLE_KINDS,
  countPackResult,
  filterTemplates,
  isDocumentKind,
  kindLabel,
  partialsUsed,
  readIndustryPacks,
  readPackApplyResult,
  readPartials,
  readTemplateRows,
  summarizeKinds,
  TEMPLATE_SORT,
} from './catalog';

describe('template catalog', () => {
  it('summarizes each document kind with the template that prints', () => {
    const rows = readTemplateRows([
      { id: 't1', name: 'Plain', category: 'invoice', is_default: false, updated_at: '2026-01-02' },
      {
        id: 't2',
        name: 'Branded',
        category: 'invoice',
        is_default: true,
        updated_at: '2026-01-05',
      },
      { id: 't3', name: 'Old', category: 'quotation', is_default: true, is_active: false },
      { name: 'no id', category: 'invoice' },
    ]);
    const kinds = summarizeKinds(rows);
    const invoice = kinds.find((k) => k.kind === 'invoice')!;
    expect(invoice.total).toBe(2);
    expect(invoice.defaultTemplate?.name).toBe('Branded');
    expect(invoice.templates[0]?.id).toBe('t2');
    const quotation = kinds.find((k) => k.kind === 'quotation')!;
    expect(quotation.defaultTemplate).toBeNull();
    expect(quotation.active).toBe(0);
    expect(kinds.find((k) => k.kind === 'purchase_order')?.total).toBe(0);
  });

  it('names document kinds and filters the templates to list', () => {
    expect(isDocumentKind('sales_order')).toBe(true);
    expect(isDocumentKind('receipt')).toBe(false);
    expect(isDocumentKind(null)).toBe(false);
    expect(kindLabel('purchase_order')).toBe('Purchase order');
    expect(kindLabel('receipt')).toBe('receipt');

    const rows = readTemplateRows([
      { id: 'a', category: 'invoice' },
      { id: 'b', category: 'invoice', is_active: false },
      { id: 'c', category: 'quotation' },
    ]);
    expect(filterTemplates(rows, '', true).map((r) => r.id)).toEqual(['a', 'b', 'c']);
    expect(filterTemplates(rows, '', false).map((r) => r.id)).toEqual(['a', 'c']);
    expect(filterTemplates(rows, 'invoice', true).map((r) => r.id)).toEqual(['a', 'b']);
    expect(filterTemplates(rows, 'invoice', false).map((r) => r.id)).toEqual(['a']);
  });

  it('sorts the templates by name, document or last change', () => {
    const rows = readTemplateRows([
      { id: 'a', name: 'Receipt 10', category: 'quotation', updated_at: '2026-11-02T09:00:00Z' },
      { id: 'b', name: 'Receipt 9', category: 'invoice', updated_at: '2026-11-20T09:00:00Z' },
      { id: 'c', name: 'Annual', category: 'purchase_order', updated_at: '2026-10-01T09:00:00Z' },
    ]);
    const ids = (sort: string | undefined) =>
      sortRowsBy(rows, sort, TEMPLATE_SORT).map((r) => r.id);
    expect(ids(undefined)).toEqual(['a', 'b', 'c']);
    expect(ids('name')).toEqual(['c', 'b', 'a']);
    expect(ids('-name')).toEqual(['a', 'b', 'c']);
    expect(ids('category')).toEqual(['b', 'c', 'a']);
    expect(ids('-updated')).toEqual(['b', 'a', 'c']);
    expect(rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);

    const stamps = readTemplateRows([
      { id: 'x', name: 'X', updated_at: '2026-11-02T09:00:00.250000+00:00' },
      { id: 'y', name: 'Y', updated_at: '2026-11-02T09:00:00+00:00' },
      { id: 'z', name: 'Z', updated_at: '2026-11-02T10:30:00+02:00' },
    ]);
    expect(sortRowsBy(stamps, 'updated', TEMPLATE_SORT).map((r) => r.id)).toEqual(['z', 'y', 'x']);
  });

  it('reads partials and the partials a template calls', () => {
    expect(
      readPartials([{ name: 'footer', content: 'a\nb' }, { name: 'header' }, {}]).map(
        (p) => p.name,
      ),
    ).toEqual(['footer', 'header']);
    expect(readPartials({ items: [{ name: 'x' }] })).toHaveLength(1);
    expect(partialsUsed('{{> header}} body {{~> footer }} {{> header}}')).toEqual([
      'footer',
      'header',
    ]);
  });
});

describe('industry packs', () => {
  const payload = {
    version: '1.0.0',
    packs: [
      {
        id: 'pack.retail',
        name: 'Retail starter pack',
        description: 'A shop with a till.',
        industries: ['retail'],
        apps: [
          { id: 'pos', title: 'Point of Sale', enabled: true },
          { id: 'loyalty', title: 'Loyalty', enabled: false },
          { title: 'no id' },
        ],
        bundles: [
          { id: 'doc.receipt.thermal', kind: 'receipt_template', name: 'Thermal receipt' },
          { id: 'wf.low.stock.reorder', kind: 'workflow', name: '', description: 'Reorder.' },
        ],
      },
      { name: 'no id' },
    ],
  };

  it('reads the packs the server serves', () => {
    const [retail, ...rest] = readIndustryPacks(payload);
    expect(rest).toEqual([]);
    expect(retail?.apps).toEqual([
      { id: 'pos', title: 'Point of Sale', enabled: true },
      { id: 'loyalty', title: 'Loyalty', enabled: false },
    ]);
    expect(retail?.bundles.map((b) => [b.id, b.name, BUNDLE_KINDS[b.kind]])).toEqual([
      ['doc.receipt.thermal', 'Thermal receipt', 'Receipt template'],
      ['wf.low.stock.reorder', 'wf.low.stock.reorder', 'Workflow'],
    ]);
    expect(readIndustryPacks(null)).toEqual([]);
  });

  it('reads and counts what applying a pack did', () => {
    const result = readPackApplyResult({
      pack: 'pack.retail',
      apps: [
        { id: 'pos', name: 'Point of Sale', status: 'already_present' },
        { id: 'loyalty', name: 'Loyalty', status: 'applied' },
      ],
      bundles: [
        {
          id: 'doc.receipt.thermal',
          kind: 'receipt_template',
          name: 'Thermal receipt',
          status: 'applied',
          reason: 'now the default',
        },
        { id: 'logic.x', kind: 'logic', name: 'Rule', status: 'weird' },
        {
          id: 'wf.y',
          kind: 'workflow',
          name: 'Flow',
          status: 'failed',
          reason: 'could not be applied; apply the pack again to retry',
        },
      ],
    });
    expect(result.bundles.map((b) => [b.status, b.reason])).toEqual([
      ['applied', 'now the default'],
      ['skipped', ''],
      ['failed', 'could not be applied; apply the pack again to retry'],
    ]);
    expect(countPackResult(result)).toEqual({
      applied: 2,
      already_present: 1,
      skipped: 1,
      failed: 1,
    });
    expect(readPackApplyResult(undefined)).toEqual({ pack: '', apps: [], bundles: [] });
  });
});
