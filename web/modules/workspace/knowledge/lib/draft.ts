import type { ErpRecord } from '@erp/kit/entity';
import { recordText } from './record';

/** What the article editor holds, compared with the saved article on each save. */
export interface Draft {
  readonly title: string;
  readonly category: string;
  readonly content: string;
  readonly isPublic: boolean;
}

export const EMPTY_DRAFT: Draft = { title: '', category: '', content: '', isPublic: true };

export function draftOf(record: ErpRecord): Draft {
  return {
    title: recordText(record, 'title'),
    category: recordText(record, 'category'),
    content: recordText(record, 'content'),
    isPublic: record['is_public'] !== false,
  };
}

/** The fields a save sends: only those that changed, trimmed where the server keeps them trimmed. */
export function draftChanges(draft: Draft, saved: Draft): Record<string, unknown> {
  const patch: Record<string, unknown> = {};
  if (draft.title !== saved.title) patch['title'] = draft.title.trim();
  if (draft.category !== saved.category) patch['category'] = draft.category.trim() || null;
  if (draft.content !== saved.content) patch['content'] = draft.content;
  if (draft.isPublic !== saved.isPublic) patch['is_public'] = draft.isPublic;
  return patch;
}

/** A new article starts as an unreviewed, unpublished draft. */
export function newArticle(draft: Draft): Record<string, unknown> {
  return {
    title: draft.title.trim(),
    category: draft.category.trim() || null,
    content: draft.content,
    is_public: draft.isPublic,
    status: 'draft',
    approval_status: 'draft',
  };
}
