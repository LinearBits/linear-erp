import { describe, expect, it } from 'vitest';
import {
  ancestorKeys,
  categoryLabel,
  flattenTree,
  neighbours,
  sectionTree,
  type DocEntry,
} from './tree';

const entries: DocEntry[] = [
  { id: 'erp/backend/modules/zeta', title: 'Zeta', position: 1 },
  { id: 'erp/backend/modules/alpha', title: 'Alpha', position: 1 },
  { id: 'erp/backend/architecture', title: 'Architecture', position: 2 },
  { id: 'erp/backend/intro', title: 'Intro', position: 1 },
  { id: 'erp/frontend/intro', title: 'Front', position: 1 },
  { id: 'erp/overview', title: 'Overview', position: undefined },
  { id: 'erp/start', title: 'Start', position: 3 },
  { id: 'other/intro', title: 'Other', position: 1 },
];

describe('sectionTree', () => {
  it('orders docs by position, then unpositioned items and folders by name', () => {
    const tree = sectionTree('erp', entries);
    expect(tree.map((node) => (node.kind === 'doc' ? node.id : node.key))).toEqual([
      'erp/start',
      'erp/backend',
      'erp/frontend',
      'erp/overview',
    ]);
    expect(flattenTree(tree)).toEqual([
      'erp/start',
      'erp/backend/intro',
      'erp/backend/architecture',
      'erp/backend/modules/alpha',
      'erp/backend/modules/zeta',
      'erp/frontend/intro',
      'erp/overview',
    ]);
  });

  it('labels folders and keeps other sections out', () => {
    const tree = sectionTree('erp', entries);
    const backend = tree[1];
    expect(backend?.kind === 'category' && backend.label).toBe('Backend');
    expect(flattenTree(sectionTree('other', entries))).toEqual(['other/intro']);
    expect(categoryLabel('edge_functions')).toBe('Edge functions');
  });
});

describe('navigation helpers', () => {
  it('finds neighbours and ancestor folders', () => {
    const order = ['a', 'b', 'c'];
    expect(neighbours(order, 'b')).toEqual({ previous: 'a', next: 'c' });
    expect(neighbours(order, 'a')).toEqual({ previous: undefined, next: 'b' });
    expect(neighbours(order, 'x')).toEqual({ previous: undefined, next: undefined });
    expect(ancestorKeys('erp/backend/modules/ai')).toEqual(['erp/backend', 'erp/backend/modules']);
    expect(ancestorKeys('erp/intro')).toEqual([]);
  });
});
