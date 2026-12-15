import { listPlatformEntities } from './client';

export async function fetchRegistry(
  entity: 'PlatformWorkflowTemplate' | 'PlatformLogicTemplate' | 'SystemSetting',
  signal?: AbortSignal,
): Promise<readonly Record<string, unknown>[]> {
  const rows: Record<string, unknown>[] = [];
  const loaded = new Set<string>();
  for (let page = 1; ; page += 1) {
    signal?.throwIfAborted();
    const result = await listPlatformEntities(entity, { page, size: 100, signal });
    const before = rows.length;
    for (const item of result.items) {
      const id = String(item['id'] ?? JSON.stringify(item));
      if (loaded.has(id)) continue;
      loaded.add(id);
      rows.push(item);
    }
    if (!result.hasMore && rows.length >= result.total) return rows;
    if (rows.length === before)
      throw new Error('Could not load the remaining records. Refresh to try again.');
  }
}
