import { useMemo } from 'react';

/**
 * The products this browser rings up most on a register, so the till can put
 * them one tap away. Only a convenience: it is kept in local storage, and a
 * full or blocked store loses nothing but the shortcut.
 */
const KEPT = 200;

const storageKey = (registerId: string) => `pos:often:${registerId}`;

function read(registerId: string): Map<string, number> {
  const counts = new Map<string, number>();
  try {
    const raw: unknown = JSON.parse(window.localStorage.getItem(storageKey(registerId)) ?? '[]');
    if (!Array.isArray(raw)) return counts;
    for (const row of raw) {
      if (!Array.isArray(row)) continue;
      const [id, count] = row as unknown[];
      if (typeof id === 'string' && id && typeof count === 'number' && count > 0) {
        counts.set(id, count);
      }
    }
  } catch {
    return new Map();
  }
  return counts;
}

const ranked = (counts: ReadonlyMap<string, number>) =>
  [...counts.entries()].sort((a, b) => b[1] - a[1]);

export function recordSold(registerId: string, productIds: readonly string[]): void {
  if (!registerId || productIds.length === 0) return;
  const counts = read(registerId);
  for (const id of new Set(productIds)) counts.set(id, (counts.get(id) ?? 0) + 1);
  try {
    window.localStorage.setItem(
      storageKey(registerId),
      JSON.stringify(ranked(counts).slice(0, KEPT)),
    );
  } catch {
    /* The shortcut just does not learn from this sale. */
  }
}

/** Product ids by how many sales they were in, most first. */
export function oftenSold(registerId: string, limit = 24): readonly string[] {
  if (!registerId) return [];
  return ranked(read(registerId))
    .slice(0, limit)
    .map(([id]) => id);
}

/** The usual products, read once per sale, so the tiles do not move while one is rung up. */
export function useOftenSold(registerId: string, sale: number): readonly string[] {
  return useMemo(() => (sale >= 0 ? oftenSold(registerId) : []), [registerId, sale]);
}
