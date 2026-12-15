/**
 * Reads a list up to the requested page count times the requested page size, for the
 * calendar and board screens that bucket records client-side when the server
 * cannot filter by the column they need. `truncated` says the cap cut it short,
 * so the screen can say it shows a sample.
 */
export interface CollectedPages<T> {
  readonly items: readonly T[];
  /** The largest observed total for the query (at least `items.length`). */
  readonly total: number;
  readonly truncated: boolean;
}

export async function collectPages<T>(
  fetchPage: (
    page: number,
    size: number,
  ) => Promise<{ readonly items: readonly T[]; readonly total: number }>,
  options: {
    readonly size?: number;
    readonly maxPages?: number;
    readonly maxRequests?: number;
  } = {},
): Promise<CollectedPages<T>> {
  let size = Math.max(1, Math.min(options.size ?? 200, 200));
  const budget = Math.max(1, options.maxPages ?? 5) * size;
  const items: T[] = [];
  let total = 0;
  const maxRequests = Math.max(1, options.maxRequests ?? Infinity);
  for (let page = 1; items.length < budget && page <= maxRequests; page++) {
    const result = await fetchPage(page, size);
    items.push(...result.items);
    total = Math.max(total, result.total, items.length);
    if (items.length > budget) items.length = budget;
    if (items.length >= total) {
      return { items, total, truncated: false };
    }
    if (result.items.length === 0) return { items, total, truncated: true };
    if (result.items.length < size) {
      // A first page shorter than asked, with more to come, is the server's
      // own page cap (audit logs serve 100): read on at that size. A short
      // page later on means the list changed while it was read.
      if (page > 1) return { items, total, truncated: true };
      size = result.items.length;
    }
  }
  return { items, total, truncated: items.length < total };
}
