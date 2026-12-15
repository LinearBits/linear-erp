import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';

const CHUNK = 200;

/** Records of `entity` by id with `fields`, in chunks a filter accepts; missing ids are left out. */
export async function recordsById(
  entity: string,
  ids: readonly string[],
  fields: readonly string[],
  signal?: AbortSignal,
): Promise<Map<string, ErpRecord>> {
  const unique = [...new Set(ids.filter(Boolean))];
  const out = new Map<string, ErpRecord>();
  for (let start = 0; start < unique.length; start += CHUNK) {
    const chunk = unique.slice(start, start + CHUNK);
    const page = await listEntities(entity, {
      size: chunk.length,
      filter: { id: { $in: chunk } },
      fields,
      signal,
    });
    for (const row of page.items) out.set(String(row.id), row);
  }
  return out;
}
