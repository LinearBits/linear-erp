import { describe, expect, it, vi } from 'vitest';
import { emptyDoc } from '../store/defaults';
import type { ProjectDoc } from '../lib/types';
import { createDocCache } from './projectDocs';

function loader() {
  const docs = new Map<string, ProjectDoc>([
    ['a', emptyDoc('A')],
    ['b', emptyDoc('B')],
    ['c', emptyDoc('C')],
  ]);
  return vi.fn((id: string) => docs.get(id) ?? null);
}

describe('createDocCache', () => {
  it('loads once per stamp', () => {
    const load = loader();
    const cache = createDocCache(load);
    const first = cache.get('a', 't1');
    expect(first?.meta.name).toBe('A');
    expect(cache.get('a', 't1')).toBe(first);
    expect(load).toHaveBeenCalledTimes(1);
    cache.get('a', 't2');
    expect(load).toHaveBeenCalledTimes(2);
  });

  it('caches misses too, until the stamp changes', () => {
    const load = loader();
    const cache = createDocCache(load);
    expect(cache.get('zzz', 't1')).toBeNull();
    expect(cache.get('zzz', 't1')).toBeNull();
    expect(load).toHaveBeenCalledTimes(1);
  });

  it('evicts the least recently used entry past the limit', () => {
    const load = loader();
    const cache = createDocCache(load, 2);
    cache.get('a', '1');
    cache.get('b', '1');
    cache.get('a', '1');
    cache.get('c', '1');
    expect(load).toHaveBeenCalledTimes(3);
    cache.get('a', '1');
    expect(load).toHaveBeenCalledTimes(3);
    cache.get('b', '1');
    expect(load).toHaveBeenCalledTimes(4);
  });

  it('forgets one entry or everything', () => {
    const load = loader();
    const cache = createDocCache(load);
    cache.get('a', '1');
    cache.get('b', '1');
    cache.forget('a');
    cache.get('a', '1');
    cache.get('b', '1');
    expect(load).toHaveBeenCalledTimes(3);
    cache.clear();
    cache.get('b', '1');
    expect(load).toHaveBeenCalledTimes(4);
  });
});
