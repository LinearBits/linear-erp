// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  flushAccountCloudHydrationsForTests,
  resetAccountCloudStorageForTests,
  setAccountCloudSyncTestMode,
} from '@/lib/persistence/accountCloudStorage';
import { publishAccountSession, resetAccountSessionForTests } from '@/lib/session/accountSession';
import {
  blocksToKnowledgeMarkdown,
  readDocBookmarks,
  subscribeDocBookmarksCloudHydration,
  toggleDocBookmark,
  toKnowledgeDocumentPayload,
} from './knowledgeBridge';
import { parseMarkdown } from './markdown';

const BOOKMARKS_KEY = 'lb.erp.docs.bookmarks.v1';
const signIn = (id: string) => publishAccountSession({ id, anonymous: false });

describe('docs knowledgeBridge', () => {
  beforeEach(() => {
    window.localStorage.clear();
    resetAccountSessionForTests();
    resetAccountCloudStorageForTests();
  });

  afterEach(() => {
    resetAccountCloudStorageForTests();
    resetAccountSessionForTests();
    vi.restoreAllMocks();
  });

  it("keeps each account's bookmarks apart on a shared browser", () => {
    signIn('account-a');
    toggleDocBookmark('a/private');
    signIn('account-b');
    expect([...readDocBookmarks()]).toEqual([]);
    toggleDocBookmark('b/private');
    expect([...readDocBookmarks()]).toEqual(['b/private']);
    signIn('account-a');
    expect([...readDocBookmarks()]).toEqual(['a/private']);
    expect(window.localStorage.getItem(BOOKMARKS_KEY)).toBeNull();
  });

  it('carries guest bookmarks into the first sign-in and stores them under the account', () => {
    toggleDocBookmark('guest/doc');
    signIn('account-a');
    expect([...readDocBookmarks()]).toEqual(['guest/doc']);
    toggleDocBookmark('a/doc');
    expect(JSON.parse(window.localStorage.getItem(`${BOOKMARKS_KEY}@account-a`)!)).toEqual([
      'guest/doc',
      'a/doc',
    ]);
    expect(JSON.parse(window.localStorage.getItem(BOOKMARKS_KEY)!)).toEqual(['guest/doc']);
  });

  it("hydrates the account's cloud bookmarks into its own key only", async () => {
    setAccountCloudSyncTestMode(true);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ value: ['cloud/doc'] }), { status: 200 }),
    );
    signIn('account-b');
    const stop = subscribeDocBookmarksCloudHydration();
    await flushAccountCloudHydrationsForTests();
    stop();
    expect([...readDocBookmarks()]).toEqual(['cloud/doc']);
    expect(window.localStorage.getItem(BOOKMARKS_KEY)).toBeNull();
  });

  it('toggles and persists personal doc bookmarks', () => {
    expect(readDocBookmarks().size).toBe(0);
    expect(toggleDocBookmark('architecture/overview')).toBe(true);
    expect(readDocBookmarks().has('architecture/overview')).toBe(true);
    expect(toggleDocBookmark('architecture/overview')).toBe(false);
    expect(readDocBookmarks().has('architecture/overview')).toBe(false);
  });

  it('converts parsed doc markdown blocks into an ERP Knowledge Document payload', () => {
    const parsed = parseMarkdown(
      '# Unified Database\n\nPad and ERP share **PostgreSQL 18**.\n\n- Zero drift\n- Fast queries',
    );
    const md = blocksToKnowledgeMarkdown(parsed.blocks);
    expect(md).toContain('## Unified Database');
    expect(md).toContain('Pad and ERP share **PostgreSQL 18**.');
    expect(md).toContain('- Zero drift');

    const payload = toKnowledgeDocumentPayload({
      docId: 'database/unified',
      title: 'Unified Database',
      category: 'Platform',
      blocks: parsed.blocks,
    });
    expect(payload).toMatchObject({
      title: 'Unified Database',
      category: 'Platform',
    });
    expect(payload).not.toHaveProperty('is_public');
    expect(String(payload['content'])).toContain('/erp/docs/read/database/unified');
  });

  it('drops the oldest bookmark, not the new one, past the limit', () => {
    signIn('account-a');
    for (let i = 0; i < 200; i += 1) toggleDocBookmark(`doc/${i}`);
    expect(toggleDocBookmark('doc/new')).toBe(true);
    const kept = readDocBookmarks();
    expect(kept.has('doc/new')).toBe(true);
    expect(kept.has('doc/0')).toBe(false);
    expect(kept.size).toBe(200);
  });
});
