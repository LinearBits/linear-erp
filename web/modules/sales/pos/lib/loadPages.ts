import { collectPages as collect } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities, type EntityListParams } from '@erp-platform/api/client';

// 100 is the smallest per-entity list cap the backend applies (Sale, audit
// log, notification), so every page comes back full until the last one.
export const READ_PAGE = 100;
export const READ_PAGES = 10;
/** Pages read at once after the first, which alone counts the matches. */
const READS_IN_FLIGHT = 4;

/**
 * Reads an entity list a page at a time, up to `READ_PAGES` pages, for screens
 * that sum a window themselves. `capped` says the window holds more than was
 * read, so the screen can say its figures cover the latest rows only.
 */
export async function loadPages(
  entity: string,
  params: Omit<EntityListParams, 'page' | 'size' | 'signal'>,
  signal: AbortSignal,
): Promise<{
  readonly rows: readonly ErpRecord[];
  readonly capped: boolean;
  readonly total: number;
}> {
  const result = await collect(
    (page, size, counted) =>
      listEntities(entity, {
        ...params,
        page,
        size,
        countMode: counted ? 'exact' : 'pending',
        signal,
      }),
    {
      size: READ_PAGE,
      maxPages: READ_PAGES,
      maxRequests: READ_PAGES,
      inFlight: READS_IN_FLIGHT,
    },
  );
  return { rows: result.items, total: result.total, capped: result.truncated };
}
