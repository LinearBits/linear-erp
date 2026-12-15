/**
 * Saved articles (linear-erp KnowledgeSidebar bookmarks): the articles a
 * reader keeps to hand, newest first, in this browser per workspace. Only
 * ids are kept; titles are read fresh, so a renamed article shows its name.
 */

export const BOOKMARKS_PREFIX = 'erp.knowledge.bookmarks.v1';
export const MAX_BOOKMARKS = 100;

export function bookmarksKey(tenantId: string, companyId: string): string {
  return `${BOOKMARKS_PREFIX}:${tenantId || '-'}:${companyId || '-'}`;
}

export function parseBookmarks(raw: string | null): string[] {
  if (!raw) return [];
  try {
    const value = JSON.parse(raw) as unknown;
    if (!Array.isArray(value)) return [];
    const out: string[] = [];
    for (const id of value) {
      if (typeof id !== 'string') continue;
      const clean = id.trim().slice(0, 64);
      if (clean && !out.includes(clean)) out.push(clean);
    }
    return out.slice(0, MAX_BOOKMARKS);
  } catch {
    return [];
  }
}

/** Saves an article to the top of the list, or forgets it when it is there. */
export function toggleBookmark(list: readonly string[], id: string): string[] {
  if (!id) return [...list];
  return list.includes(id) ? list.filter((b) => b !== id) : [id, ...list].slice(0, MAX_BOOKMARKS);
}
