import type { ErpRecord } from '@erp/kit/entity';
import { listEntities, type EntityListParams } from '@erp-platform/api/client';

// 100 is the smallest per-entity list cap the backend applies (Sale, audit
// log, notification), so every page comes back full until the last one.
export const READ_PAGE = 100;
export const READ_PAGES = 10;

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
  const rows: ErpRecord[] = [];
  let total = 0;
  for (let page = 1; page <= READ_PAGES; page += 1) {
    const batch = await listEntities(entity, { ...params, page, size: READ_PAGE, signal });
    rows.push(...batch.items);
    total = batch.total;
    if (batch.items.length < READ_PAGE || rows.length >= batch.total) {
      return { rows, capped: false, total };
    }
  }
  return { rows, capped: rows.length < total, total };
}
