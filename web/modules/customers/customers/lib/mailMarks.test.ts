import { describe, expect, it } from 'vitest';
import { mailBlocks, mailSpans } from './mailMarks';

describe('mailMarks', () => {
  it('reads headings, lists and paragraphs', () => {
    const blocks = mailBlocks('# News\n\nHello\nyou\n\n- one\n- two\n\n1. first');
    expect(blocks.map((block) => block.kind)).toEqual([
      'heading',
      'paragraph',
      'bullets',
      'numbers',
    ]);
    expect(blocks[1]).toMatchObject({ lines: [[{ text: 'Hello' }], [{ text: 'you' }]] });
    expect(blocks[2]).toMatchObject({ items: [[{ text: 'one' }], [{ text: 'two' }]] });
  });

  it('reads bold, italic and web links, and leaves any other address as words', () => {
    expect(mailSpans('Get **20%** off *now* [here](https://example.com/a)')).toEqual([
      { text: 'Get ' },
      { text: '20%', bold: true },
      { text: ' off ' },
      { text: 'now', italic: true },
      { text: ' ' },
      { text: 'here', href: 'https://example.com/a' },
    ]);
    expect(mailSpans('[x](javascript:alert(1))')).toEqual([{ text: '[x](javascript:alert(1))' }]);
  });
});
