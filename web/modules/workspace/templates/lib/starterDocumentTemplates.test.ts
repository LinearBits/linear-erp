import { describe, expect, it } from 'vitest';
import { DOCUMENT_KINDS } from './catalog';
import { templateProblems } from './sampleData';
import {
  filterStarters,
  STARTER_DOCUMENT_TEMPLATES,
  STARTER_STYLES,
} from './starterDocumentTemplates';

const PARTIALS = [
  'company_footer',
  'company_header',
  'delivery_address',
  'document_styles',
  'document_totals',
  'line_items_table',
  'party_address',
];

describe('starter documents', () => {
  it('use only fields and partials the server fills in', () => {
    for (const { id, content } of STARTER_DOCUMENT_TEMPLATES) {
      expect(templateProblems(content, PARTIALS), id).toEqual([]);
    }
  });

  it('have their own id and name, one default for each kind, and every style in use', () => {
    const all = STARTER_DOCUMENT_TEMPLATES;
    expect(new Set(all.map((item) => item.id)).size).toBe(all.length);
    expect(new Set(all.map((item) => item.name)).size).toBe(all.length);
    for (const { value } of DOCUMENT_KINDS) {
      const kind = all.filter((item) => item.category === value);
      expect(kind.length, value).toBeGreaterThanOrEqual(3);
      expect(kind.filter((item) => item.defaultForKind)).toHaveLength(1);
    }
    for (const { id } of STARTER_STYLES) {
      expect(
        all.some((item) => item.style === id),
        id,
      ).toBe(true);
    }
  });

  it('are found by kind, style and words', () => {
    const find = (kind: 'invoice' | '', style: 'services' | '', query: string) =>
      filterStarters({ kind, style, query }).map((item) => item.id);
    expect(find('invoice', 'services', '')).toEqual([
      'starter-invoice-hours',
      'starter-invoice-stages',
    ]);
    expect(find('', '', 'barcode packing')).toEqual(['starter-sales-order-packing']);
    expect(find('', '', 'nothing like this')).toEqual([]);
  });
});
