import { describe, expect, it } from 'vitest';
import type { LabelNodeShape, Product, ProjectDoc } from '../lib/types';
import { emptyDoc } from './defaults';
import { applyMergeChoices, defaultMergeChoices, diffProjectDocs } from './mergeDocs';

function makeNode(id: string, name: string, x = 0): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x, y: 0 },
    data: {
      name,
      templateId: null,
      size: { widthMm: 50, heightMm: 30, sizeId: null },
      productId: null,
      background: { kind: 'solid', color: '#ffffff' },
      elements: [],
    },
  };
}

function makeProduct(id: string, name: string, price: number): Product {
  return {
    id,
    name,
    sku: `SKU-${id}`,
    barcode: '',
    price,
  };
}

describe('price-tags object-level merge', () => {
  it('detects modified, local-only, and remote-only nodes and products', () => {
    const base = emptyDoc();
    const local: ProjectDoc = {
      ...base,
      nodes: [makeNode('n1', 'Front (mine)', 10), makeNode('n-local', 'Draft tag')],
      products: {
        p1: makeProduct('p1', 'Tea', 450),
        'p-local': makeProduct('p-local', 'Cake', 600),
      },
      productOrder: ['p1', 'p-local'],
    };
    const remote: ProjectDoc = {
      ...base,
      nodes: [makeNode('n1', 'Front (server)', 0), makeNode('n-remote', 'Promo tag')],
      products: {
        p1: makeProduct('p1', 'Tea', 500),
        'p-remote': makeProduct('p-remote', 'Coffee', 350),
      },
      productOrder: ['p1', 'p-remote'],
    };

    const diff = diffProjectDocs(local, remote);
    expect(diff.hasChanges).toBe(true);
    expect(diff.items.map((i) => `${i.key}:${i.status}`)).toEqual([
      'node:n1:modified',
      'node:n-remote:remote-only',
      'node:n-local:local-only',
      'product:p1:modified',
      'product:p-remote:remote-only',
      'product:p-local:local-only',
    ]);
  });

  it('keeps copied labels bound to their own product and source design', () => {
    const base = emptyDoc();
    const label = makeNode('n1', 'Label');
    const local: ProjectDoc = {
      ...base,
      nodes: [
        makeNode('n1', 'Local'),
        { ...label, id: 'n2', data: { ...label.data, generatedFrom: 'n1', productId: 'p1' } },
      ],
      products: { p1: makeProduct('p1', 'Tea', 450) },
      productOrder: ['p1'],
    };
    const remote: ProjectDoc = {
      ...local,
      nodes: [label, local.nodes[1]!],
      products: { p1: makeProduct('p1', 'Tea', 500) },
    };
    let id = 0;
    const merged = applyMergeChoices(
      local,
      remote,
      {
        'node:n1': 'both',
        'node:n2': 'both',
        'product:p1': 'both',
      },
      () => `copy-${++id}`,
    );
    expect(merged.nodes[2]?.data.productId).toBe('p1');
    expect(merged.nodes[3]?.data).toMatchObject({ productId: 'copy-3', generatedFrom: 'copy-1' });
    expect(merged.products['copy-3']?.price).toBe(450);
    expect(merged.meta.updatedAt > base.meta.updatedAt).toBe(true);
  });

  it('merges with local, remote, and keep-both choices', () => {
    const base = emptyDoc();
    const local: ProjectDoc = {
      ...base,
      meta: { ...base.meta, updatedAt: '2026-12-29T01:00:00.000Z' },
      nodes: [makeNode('n1', 'Front (mine)', 10), makeNode('n-local', 'Local only')],
      products: { p1: makeProduct('p1', 'Tea', 450) },
      productOrder: ['p1'],
    };
    const remote: ProjectDoc = {
      ...base,
      meta: { ...base.meta, updatedAt: '2026-12-29T02:00:00.000Z' },
      nodes: [makeNode('n1', 'Front (server)', 0), makeNode('n-remote', 'Remote only')],
      products: { p1: makeProduct('p1', 'Tea', 500) },
      productOrder: ['p1'],
    };

    const diff = diffProjectDocs(local, remote);
    const choices = {
      ...defaultMergeChoices(diff),
      'node:n1': 'both' as const,
      'product:p1': 'local' as const,
    };
    let seq = 0;
    const merged = applyMergeChoices(local, remote, choices, () => `dup-${++seq}`);

    expect(merged.nodes.map((n) => n.data.name)).toEqual([
      'Front (server)',
      'Front (mine) (mine)',
      'Remote only',
      'Local only',
    ]);
    expect(merged.nodes[1]?.id).toBe('dup-1');
    expect(merged.products.p1?.price).toBe(450);
  });
});
