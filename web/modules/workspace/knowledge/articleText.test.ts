import { describe, expect, it } from 'vitest';
import { articleBlocks, htmlToText } from './articleText';

describe('articleBlocks', () => {
  it('reads linear-erp editor blocks, stored as a JSON string', () => {
    const content = JSON.stringify([
      { type: 'heading-1', content: 'R&amp;D <b>setup</b>' },
      { type: 'paragraph', content: 'Line one<br>line two' },
      { type: 'bullet-list', content: 'First' },
      { type: 'check-list', content: 'Done', props: { checked: true } },
      { type: 'divider' },
      { type: 'image', props: { url: 'https://example.com/a.png' } },
      {
        type: 'table',
        props: {
          rows: [
            ['A', 'B'],
            ['1', '2'],
          ],
        },
      },
    ]);
    expect(articleBlocks(content)).toEqual([
      { kind: 'heading', level: 1, text: 'R&D setup' },
      { kind: 'paragraph', text: 'Line one\nline two' },
      { kind: 'bullet', text: 'First' },
      { kind: 'check', text: 'Done', checked: true },
      { kind: 'divider' },
      { kind: 'code', text: 'A | B\n1 | 2' },
    ]);
  });

  it('reads Markdown and plain text', () => {
    const md =
      '# Opening\n\nCount the **float**.\nThen sign.\n\n- Till\n- Safe\n\n1. One\n> Note\n\n```\ncode()\n```\n---';
    expect(articleBlocks(md)).toEqual([
      { kind: 'heading', level: 1, text: 'Opening' },
      { kind: 'paragraph', text: 'Count the float.\nThen sign.' },
      { kind: 'bullet', text: 'Till' },
      { kind: 'bullet', text: 'Safe' },
      { kind: 'number', text: 'One' },
      { kind: 'quote', text: 'Note' },
      { kind: 'code', text: 'code()' },
      { kind: 'divider' },
    ]);
  });

  it('reduces HTML to text and drops scripts', () => {
    const html =
      '<h2>Close</h2><p>Lock &lt;the&gt; door</p><script>alert(1)</script><ul><li>Lights</li></ul><img src=x onerror="alert(2)">';
    expect(articleBlocks(html)).toEqual([
      { kind: 'heading', level: 2, text: 'Close' },
      { kind: 'paragraph', text: 'Lock <the> door' },
      { kind: 'bullet', text: 'Lights' },
    ]);
  });

  it('treats empty or unknown content as no blocks', () => {
    expect(articleBlocks(null)).toEqual([]);
    expect(articleBlocks('   ')).toEqual([]);
    expect(articleBlocks({ html: '<p>x</p>' })).toEqual([]);
  });
});

describe('htmlToText', () => {
  it('decodes numeric entities and keeps line breaks', () => {
    expect(htmlToText('a&#39;b&#x2014;c<br/>d')).toBe("a'b—c\nd");
  });
});
