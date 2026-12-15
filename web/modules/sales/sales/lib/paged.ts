interface Paged<T> {
  readonly items: readonly T[];
  readonly total: number;
}

interface Collected<T> {
  readonly rows: readonly T[];
  readonly total: number;
  /** Fewer rows were read than the server holds. */
  readonly capped: boolean;
}

/**
 * Reads pages one after another until the last page, the server's total, or
 * `maxPages` — whichever comes first.
 */
export async function collectPages<T>(
  fetchPage: (page: number) => Promise<Paged<T>>,
  pageSize: number,
  maxPages: number,
): Promise<Collected<T>> {
  const rows: T[] = [];
  let total = 0;
  for (let page = 1; page <= maxPages; page += 1) {
    const batch = await fetchPage(page);
    rows.push(...batch.items);
    total = batch.total;
    if (batch.items.length < pageSize || rows.length >= batch.total) break;
  }
  return { rows, total, capped: rows.length < total };
}
