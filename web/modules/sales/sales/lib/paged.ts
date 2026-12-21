import { collectPages as collect } from '@erp/kit/collectPages';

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

export async function collectPages<T>(
  fetchPage: (page: number, size: number) => Promise<Paged<T>>,
  pageSize: number,
  maxPages: number,
): Promise<Collected<T>> {
  const result = await collect((page, size) => fetchPage(page, size), {
    size: pageSize,
    maxPages,
    maxRequests: maxPages,
  });
  return { rows: result.items, total: result.total, capped: result.truncated };
}
