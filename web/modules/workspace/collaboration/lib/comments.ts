import type { ErpRecord } from '@erp/kit/entity';
import { text } from './records';

/** Cache key of one record's discussion, so a write re-reads just that thread. */
export function commentsResourceKey(entityType: string, entityId: string): string {
  return `entity:Comment:${entityType}:${entityId}`;
}

/** Pinned comments first, then newest first. */
export function orderComments(comments: readonly ErpRecord[]): ErpRecord[] {
  return [...comments].sort((a, b) => {
    const aPinned = a['is_pinned'] === true ? 1 : 0;
    const bPinned = b['is_pinned'] === true ? 1 : 0;
    if (aPinned !== bPinned) return bPinned - aPinned;
    return text(b, 'created_at').localeCompare(text(a, 'created_at'));
  });
}
