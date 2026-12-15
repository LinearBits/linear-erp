import { describe, expect, it } from 'vitest';
import { draftChanges, draftOf, EMPTY_DRAFT, newArticle } from './draft';
import { articlesPath, editorPath } from './paths';
import { recordText } from './record';

describe('article drafts', () => {
  it('reads a draft from the record, public unless it says otherwise', () => {
    expect(draftOf({ id: 'a', title: 'Till', content: 7, is_public: null })).toEqual({
      title: 'Till',
      category: '',
      content: '',
      isPublic: true,
    });
    expect(draftOf({ id: 'a', is_public: false }).isPublic).toBe(false);
    expect(recordText(undefined, 'title')).toBe('');
    expect(recordText({ id: 'a', title: ' x ' }, 'title')).toBe(' x ');
  });

  it('sends only the fields that changed', () => {
    const saved = { title: 'Till', category: 'Store', content: 'Body', isPublic: true };
    expect(draftChanges(saved, saved)).toEqual({});
    expect(
      draftChanges({ ...saved, title: ' Close the till ', category: '  ', isPublic: false }, saved),
    ).toEqual({ title: 'Close the till', category: null, is_public: false });
    expect(draftChanges({ ...saved, content: 'Body\n' }, saved)).toEqual({ content: 'Body\n' });
  });

  it('starts a new article as an unreviewed draft', () => {
    expect(newArticle({ ...EMPTY_DRAFT, title: ' New ', content: 'x' })).toEqual({
      title: 'New',
      category: null,
      content: 'x',
      is_public: true,
      status: 'draft',
      approval_status: 'draft',
    });
  });

  it('links to the editor and the review list', () => {
    expect(editorPath()).toBe('/erp/knowledge/write');
    expect(editorPath('a b')).toBe('/erp/knowledge/write?id=a%20b');
    expect(editorPath('a', true)).toBe('/erp/knowledge/write?id=a&history=1');
    expect(articlesPath()).toBe('/erp/knowledge/articles');
    expect(articlesPath('a/b')).toBe('/erp/knowledge/articles?record=a%2Fb');
  });
});
