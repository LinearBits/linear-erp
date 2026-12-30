import { describe, expect, it } from 'vitest';
import { bookmarksKey, MAX_BOOKMARKS, parseBookmarks, toggleBookmark } from './bookmarks';
import {
  applyBlock,
  lineDiff,
  outline,
  readingMinutes,
  versionPayload,
  versionText,
  wordCount,
} from './editor';

describe('article editor blocks', () => {
  it('leaves the next line alone when a selection ends at its start', () => {
    expect(applyBlock('one\ntwo', 0, 4, 'bullet').text).toBe('- one\ntwo');
    expect(applyBlock('\nsecond', 0, 0, 'h2').text).toBe('## \nsecond');
  });

  it('turns the selected lines into a list, replacing an earlier prefix', () => {
    const text = 'Intro\n## Open\nclose';
    const result = applyBlock(text, 6, text.length, 'bullet');
    expect(result.text).toBe('Intro\n- Open\n- close');
    expect(result.cursor).toBe(result.text.length);
    expect(applyBlock('a\nb', 0, 3, 'number').text).toBe('1. a\n2. b');
    expect(applyBlock('- [x] done', 0, 0, 'h2').text).toBe('## done');
    expect(applyBlock('task', 2, 2, 'check').text).toBe('- [ ] task');
  });

  it('wraps code and inserts a divider', () => {
    expect(applyBlock('x = 1', 0, 5, 'code').text).toBe('```\nx = 1\n```');
    expect(applyBlock('', 0, 0, 'code')).toEqual({ text: '```\n\n```', cursor: 4 });
    expect(applyBlock('Para', 2, 2, 'divider').text).toBe('Para\n\n---\n');
  });

  it('outlines headings outside code, with their offsets', () => {
    const text = '# Title\ntext\n```\n# not a heading\n```\n### Sub';
    expect(outline(text)).toEqual([
      { level: 1, text: 'Title', at: 0 },
      { level: 3, text: 'Sub', at: text.indexOf('### Sub') },
    ]);
  });

  it('counts words and reading time', () => {
    expect(wordCount('## Close the till\n- Count the cash')).toBe(6);
    expect(wordCount('')).toBe(0);
    expect(readingMinutes('word '.repeat(660))).toBe(3);
    expect(readingMinutes('')).toBe(1);
  });
});

describe('article versions', () => {
  it('compares two texts by lines', () => {
    expect(lineDiff('a\nb\nb', 'b\nc\n\n')).toEqual({ added: 1, removed: 2 });
    expect(lineDiff('same', 'same')).toEqual({ added: 0, removed: 0 });
  });

  it('reads a saved version back from blocks, JSON text, or plain text', () => {
    expect(versionText([{ type: 'paragraph', content: 'One' }, { content: 'Two' }, {}])).toBe(
      'One\n\nTwo',
    );
    expect(versionText('[{"type":"paragraph","content":"Hi"}]')).toBe('Hi');
    expect(versionText('[not json')).toBe('[not json');
    expect(versionText('plain')).toBe('plain');
    expect(versionText(null)).toBe('');
  });

  it('keeps the replaced text as a version the server numbers', () => {
    expect(
      versionPayload({ id: 'd1', title: 'Old', content: 'Body' }, '  Fixed typo ', 'Amira'),
    ).toEqual({
      document_id: 'd1',
      version_number: '0',
      title: 'Old',
      content: [{ type: 'paragraph', content: 'Body' }],
      change_summary: 'Fixed typo',
      created_by_name: 'Amira',
      is_auto_save: false,
    });
    const bare = versionPayload({ id: 'd1', title: '', content: '' }, '', ' ');
    expect(bare['change_summary']).toBe('Saved before an edit');
    expect(bare).not.toHaveProperty('created_by_name');
  });
});

describe('saved articles', () => {
  it('keys by workspace and company, and reads only clean ids', () => {
    expect(bookmarksKey('t', 'c')).not.toBe(bookmarksKey('t', 'd'));
    expect(parseBookmarks('["a"," b ","a",3,""]')).toEqual(['a', 'b']);
    expect(parseBookmarks('{}')).toEqual([]);
    expect(parseBookmarks('oops')).toEqual([]);
  });

  it('saves to the top and forgets on a second press', () => {
    expect(toggleBookmark(['a'], 'b')).toEqual(['b', 'a']);
    expect(toggleBookmark(['b', 'a'], 'b')).toEqual(['a']);
    expect(toggleBookmark(['a'], '')).toEqual(['a']);
    const full = Array.from({ length: MAX_BOOKMARKS }, (_, i) => `d${i}`);
    expect(toggleBookmark(full, 'new')).toHaveLength(MAX_BOOKMARKS);
  });
});
