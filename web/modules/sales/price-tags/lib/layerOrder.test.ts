import { describe, expect, it } from 'vitest';
import { moveToIndex, sameOrder, stepInStack } from './layerOrder';

const stack = (...ids: string[]) => ids.map((id) => ({ id }));
const ids = (items: ReadonlyArray<{ id: string }>) => items.map((item) => item.id);

describe('moveToIndex', () => {
  it('inserts the moving items among the rest in their stack order', () => {
    const items = stack('a', 'b', 'c', 'd', 'e');
    expect(ids(moveToIndex(items, ['d', 'b'], 3))).toEqual(['a', 'c', 'e', 'b', 'd']);
    expect(ids(moveToIndex(items, ['e'], 0))).toEqual(['e', 'a', 'b', 'c', 'd']);
  });

  it('clamps and rounds the index to the remaining stack', () => {
    const items = stack('a', 'b', 'c');
    expect(ids(moveToIndex(items, ['a'], 99))).toEqual(['b', 'c', 'a']);
    expect(ids(moveToIndex(items, ['c'], -4))).toEqual(['c', 'a', 'b']);
    expect(ids(moveToIndex(items, ['a'], 0.6))).toEqual(['b', 'a', 'c']);
    expect(ids(moveToIndex(items, ['a'], Number.NaN))).toEqual(['b', 'c', 'a']);
  });

  it('returns an unchanged copy when nothing matches', () => {
    const items = stack('a', 'b');
    const result = moveToIndex(items, ['missing'], 0);
    expect(result).not.toBe(items);
    expect(sameOrder(result, items)).toBe(true);
  });
});

describe('stepInStack', () => {
  it('steps one item a single place either way', () => {
    const items = stack('a', 'b', 'c');
    expect(ids(stepInStack(items, ['a'], 'up'))).toEqual(['b', 'a', 'c']);
    expect(ids(stepInStack(items, ['c'], 'down'))).toEqual(['a', 'c', 'b']);
  });

  it('keeps items that already sit at the matching end', () => {
    const items = stack('a', 'b', 'c');
    expect(sameOrder(stepInStack(items, ['c'], 'up'), items)).toBe(true);
    expect(sameOrder(stepInStack(items, ['a'], 'down'), items)).toBe(true);
  });

  it('moves a contiguous block together and stops it at the end', () => {
    const items = stack('a', 'b', 'c', 'd');
    const once = stepInStack(items, ['a', 'b'], 'up');
    expect(ids(once)).toEqual(['c', 'a', 'b', 'd']);
    const twice = stepInStack(once, ['a', 'b'], 'up');
    expect(ids(twice)).toEqual(['c', 'd', 'a', 'b']);
    expect(sameOrder(stepInStack(twice, ['a', 'b'], 'up'), twice)).toBe(true);
  });

  it('preserves gaps between scattered items', () => {
    const items = stack('a', 'b', 'c', 'd', 'e');
    expect(ids(stepInStack(items, ['a', 'c'], 'up'))).toEqual(['b', 'a', 'd', 'c', 'e']);
    expect(ids(stepInStack(items, ['b', 'e'], 'down'))).toEqual(['b', 'a', 'c', 'e', 'd']);
    expect(ids(stepInStack(items, ['d', 'e'], 'up'))).toEqual(ids(items));
  });

  const hidden = (id: string) => ({ id, hidden: true });

  it('steps past hidden neighbours to the next visible one', () => {
    // Back to front: …, was, price, footer (hidden), footer-copy, terms.
    const items = [
      { id: 'was' },
      { id: 'price' },
      hidden('footer'),
      { id: 'copy' },
      { id: 'terms' },
    ];
    expect(ids(stepInStack(items, ['price'], 'up'))).toEqual([
      'was',
      'footer',
      'copy',
      'price',
      'terms',
    ]);
    expect(ids(stepInStack(items, ['copy'], 'down'))).toEqual([
      'was',
      'copy',
      'price',
      'footer',
      'terms',
    ]);
  });

  it('stays put when only hidden items lie that way', () => {
    const items = [{ id: 'a' }, hidden('b'), hidden('c')];
    expect(sameOrder(stepInStack(items, ['a'], 'up'), items)).toBe(true);
    const below = [hidden('a'), { id: 'b' }, { id: 'c' }];
    expect(sameOrder(stepInStack(below, ['b'], 'down'), below)).toBe(true);
    expect(ids(stepInStack(below, ['b'], 'up'))).toEqual(['a', 'c', 'b']);
  });

  it('keeps a block together across hidden items', () => {
    const items = [{ id: 'a' }, hidden('h'), { id: 'b' }, { id: 'v' }];
    expect(ids(stepInStack(items, ['a', 'b'], 'up'))).toEqual(['h', 'v', 'a', 'b']);
    // Blocked by a chosen item that cannot move, a hidden gap stays a gap.
    const top = [{ id: 'a' }, hidden('h'), { id: 'b' }];
    expect(sameOrder(stepInStack(top, ['a', 'b'], 'up'), top)).toBe(true);
  });

  it('moves a hidden chosen item past a visible neighbour', () => {
    const items = [hidden('a'), { id: 'b' }];
    expect(ids(stepInStack(items, ['a'], 'up'))).toEqual(['b', 'a']);
  });
});
