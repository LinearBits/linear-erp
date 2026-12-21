/**
 * Reads a list up to the requested page count times the requested page size, for the
 * calendar and board screens that bucket records client-side when the server
 * cannot filter by the column they need. `truncated` says the cap cut it short,
 * so the screen can say it shows a sample.
 *
 * With `inFlight`, the pages after the first are read that many at a time.
 * `counted` tells `fetchPage` whether this page's total is needed: then only
 * the first page's is, and the others may skip the count.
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
    counted: boolean,
  ) => Promise<{ readonly items: readonly T[]; readonly total: number }>,
  options: {
    readonly size?: number;
    readonly maxPages?: number;
    readonly maxRequests?: number;
    readonly inFlight?: number;
  } = {},
): Promise<CollectedPages<T>> {
  let size = Math.max(1, Math.min(options.size ?? 200, 200));
  const budget = Math.max(1, options.maxPages ?? 5) * size;
  const items: T[] = [];
  let total = 0;
  const maxRequests = Math.max(1, options.maxRequests ?? Infinity);
  const inFlight = Math.max(1, options.inFlight ?? 1);
  let page = 1;
  while (items.length < budget && page <= maxRequests) {
    const first = page === 1;
    const wanted = first ? 1 : Math.ceil((Math.min(total, budget) - items.length) / size);
    const width = Math.min(wanted, inFlight, maxRequests - page + 1);
    const asked = Array.from({ length: width }, (_, i) =>
      fetchPage(page + i, size, first || inFlight === 1),
    );
    page += width;
    for (const result of await Promise.all(asked)) {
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
        if (!first) return { items, total, truncated: true };
        size = result.items.length;
      }
    }
  }
  return { items, total, truncated: items.length < total };
}
