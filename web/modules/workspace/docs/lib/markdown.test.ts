import { describe, expect, it } from 'vitest';
import { splitFrontMatter } from './frontMatter';
import { parseMarkdown, tocOf, type Block } from './markdown';
import { inlineText, parseInline, skipCode, slugify } from './markdownInline';
import { interruptsParagraph, isTableStart, splitRow } from './markdownLines';
import { blocksText } from './markdownText';

function only<T extends Block['t']>(blocks: readonly Block[], t: T): Extract<Block, { t: T }>[] {
  return blocks.filter((block): block is Extract<Block, { t: T }> => block.t === t);
}

describe('front matter', () => {
  it('reads flat keys, numbers, and inline lists', () => {
    const { data, body } = splitFrontMatter(
      '---\nslug: first-steps\ntitle: "First Steps"\ntags: [setup, deploy]\nsidebar_position: 2\n---\n\nHello',
    );
    expect(data).toEqual({
      slug: 'first-steps',
      title: 'First Steps',
      tags: ['setup', 'deploy'],
      sidebar_position: 2,
    });
    expect(body.trim()).toBe('Hello');
  });

  it('leaves a document without front matter alone', () => {
    expect(splitFrontMatter('# Title\n---\n').data).toEqual({});
  });
});

describe('inline', () => {
  it('parses emphasis, code, links, and images', () => {
    expect(
      parseInline(
        '**Note on `linear-erp`:** see [the map](./ecosystem-map.md) ![logo](/erp-apps/docs/x.png)',
      ),
    ).toEqual([
      {
        t: 'strong',
        c: [
          { t: 'text', v: 'Note on ' },
          { t: 'code', v: 'linear-erp' },
          { t: 'text', v: ':' },
        ],
      },
      { t: 'text', v: ' see ' },
      { t: 'link', href: './ecosystem-map.md', c: [{ t: 'text', v: 'the map' }] },
      { t: 'text', v: ' ' },
      { t: 'img', src: '/erp-apps/docs/x.png', alt: 'logo' },
    ]);
  });

  it('keeps intraword underscores and lone asterisks literal', () => {
    expect(inlineText(parseInline('Edge_functions Module and pos_session'))).toBe(
      'Edge_functions Module and pos_session',
    );
    expect(inlineText(parseInline('2 * 3 = 6'))).toBe('2 * 3 = 6');
    expect(parseInline('_em_ and *em*')).toEqual([
      { t: 'em', c: [{ t: 'text', v: 'em' }] },
      { t: 'text', v: ' and ' },
      { t: 'em', c: [{ t: 'text', v: 'em' }] },
    ]);
  });

  it('nests emphasis and strikethrough', () => {
    expect(parseInline('***both*** ~~gone~~')).toEqual([
      { t: 'strong', c: [{ t: 'em', c: [{ t: 'text', v: 'both' }] }] },
      { t: 'text', v: ' ' },
      { t: 'del', c: [{ t: 'text', v: 'gone' }] },
    ]);
  });

  it('turns trailing double spaces and <br/> into line breaks, soft breaks into spaces', () => {
    expect(parseInline('one  \ntwo\nthree<br/>four')).toEqual([
      { t: 'text', v: 'one' },
      { t: 'br' },
      { t: 'text', v: 'two three' },
      { t: 'br' },
      { t: 'text', v: 'four' },
    ]);
  });

  it('keeps URLs inside link text as plain text so links never nest', () => {
    expect(parseInline('[see https://example.com/guide](/docs/x) and <https://a.dev>')).toEqual([
      {
        t: 'link',
        href: '/docs/x',
        c: [{ t: 'text', v: 'see https://example.com/guide' }],
      },
      { t: 'text', v: ' and ' },
      { t: 'link', href: 'https://a.dev', c: [{ t: 'text', v: 'https://a.dev' }] },
    ]);
    expect(parseInline('[**<https://b.dev>** docs](/docs/y)')).toEqual([
      {
        t: 'link',
        href: '/docs/y',
        c: [
          { t: 'strong', c: [{ t: 'text', v: 'https://b.dev' }] },
          { t: 'text', v: ' docs' },
        ],
      },
    ]);
  });

  it('autolinks bare URLs without trailing punctuation and decodes entities', () => {
    expect(parseInline('See https://epoch.linearbits.com. &amp; more')).toEqual([
      { t: 'text', v: 'See ' },
      {
        t: 'link',
        href: 'https://epoch.linearbits.com',
        c: [{ t: 'text', v: 'https://epoch.linearbits.com' }],
      },
      { t: 'text', v: '. & more' },
    ]);
  });

  it('drops inline HTML/JSX tags and MDX comments but keeps their text', () => {
    expect(inlineText(parseInline('a <kbd>Ctrl</kbd> b {/* hidden */} c'))).toBe('a Ctrl b  c');
  });

  it('honours backslash escapes', () => {
    expect(inlineText(parseInline('\\*not em\\* and \\`tick'))).toBe('*not em* and `tick');
  });
});

describe('blocks', () => {
  it('builds GitHub-style heading ids, de-duplicated, with {#custom} ids', () => {
    const parsed = parseMarkdown(
      '# Title\n\n## 1. `httputil` — Standardized REST Responses\n\n## Setup\n\n## Setup\n\n### Custom {#my-id}\n',
    );
    expect(parsed.title).toBe('Title');
    expect(parsed.headings.map((h) => h.id)).toEqual([
      'title',
      '1-httputil--standardized-rest-responses',
      'setup',
      'setup-1',
      'my-id',
    ]);
    expect(tocOf(parsed).map((h) => h.level)).toEqual([2, 2, 2, 3]);
  });

  it('reads fenced code with language and title, keeping its content verbatim', () => {
    const [code] = only(
      parseMarkdown('```go title="main.go"\nfunc main() {\n    **x**\n}\n```\n').blocks,
      'code',
    );
    expect(code).toEqual({
      t: 'code',
      lang: 'go',
      title: 'main.go',
      code: 'func main() {\n    **x**\n}',
    });
  });

  it('separates `---` rules from setext headings', () => {
    const blocks = parseMarkdown('Intro text\n\n---\n\nHeading\n---\n').blocks;
    expect(blocks.map((b) => b.t)).toEqual(['paragraph', 'hr', 'heading']);
  });

  it('parses GFM tables with alignment and code cells', () => {
    const [table] = only(
      parseMarkdown(
        '| Port | Service |\n|:---|---:|\n| **3000** | `linear-docs` |\n| 4321 | Learn \\| Hub |\n',
      ).blocks,
      'table',
    );
    expect(table?.align).toEqual(['left', 'right']);
    expect(table?.head.map(inlineText)).toEqual(['Port', 'Service']);
    expect(table?.rows.map((row) => row.map(inlineText))).toEqual([
      ['3000', 'linear-docs'],
      ['4321', 'Learn | Hub'],
    ]);
  });

  it('nests lists by indentation and reads task items', () => {
    const [list] = only(
      parseMarkdown(
        '- **Ops**:\n  - **Tracking**: MLflow\n  - **Versioning**: DVC\n- [x] done\n- [ ] open\n',
      ).blocks,
      'list',
    );
    expect(list?.items).toHaveLength(3);
    const nested = only(list?.items[0]?.blocks ?? [], 'list')[0];
    expect(nested?.items.map((item) => blocksText(item.blocks))).toEqual([
      'Tracking: MLflow',
      'Versioning: DVC',
    ]);
    expect(list?.items.slice(1).map((item) => item.checked)).toEqual([true, false]);
  });

  it('keeps ordered list numbering and loose items', () => {
    const [list] = only(parseMarkdown('3. one\n\n4. two\n\n   more\n').blocks, 'list');
    expect(list?.ordered).toBe(true);
    expect(list?.start).toBe(3);
    expect(list?.items.map((item) => blocksText(item.blocks))).toEqual(['one', 'two\nmore']);
  });

  it('reads Docusaurus admonitions with titles and nested content', () => {
    const [note] = only(
      parseMarkdown(':::caution Heads up\n\nUse **care**.\n\n:::\n').blocks,
      'admonition',
    );
    expect(note?.kind).toBe('warning');
    expect(note?.title).toBe('Heads up');
    expect(note && blocksText(note.blocks)).toBe('Use care.');
  });

  it('reads blockquotes with hard breaks', () => {
    const [quote] = only(parseMarkdown('> **Note:**  \n> second line\n').blocks, 'quote');
    const [para] = only(quote?.blocks ?? [], 'paragraph');
    expect(para?.c.map((n) => n.t)).toEqual(['strong', 'br', 'text']);
  });

  it('drops MDX comments and turns JSX blocks into source', () => {
    const parsed = parseMarkdown(
      "Summary\n\n{/* truncate */}\n\nMore\n\n<button onClick={() => alert('hi')}>Click me!</button>\n",
    );
    expect(parsed.blocks.map((b) => b.t)).toEqual(['paragraph', 'paragraph', 'jsx']);
    expect(parsed.blocks[2]).toEqual({
      t: 'jsx',
      source: "<button onClick={() => alert('hi')}>Click me!</button>",
    });
  });

  it('skips MDX import/export lines', () => {
    expect(
      parseMarkdown("import Tabs from '@theme/Tabs';\n\nText\n").blocks.map((b) => b.t),
    ).toEqual(['paragraph']);
  });
});

describe('slugify', () => {
  it('lower-cases, drops punctuation, and hyphenates spaces', () => {
    expect(slugify('Surface & Port Directory')).toBe('surface--port-directory');
    expect(slugify('Infrastructure & Production Topology')).toBe(
      'infrastructure--production-topology',
    );
  });
});

describe('skipCode', () => {
  it('steps past a whole code span, or only its opening run when it never closes', () => {
    expect(skipCode('`a|b` c', 0)).toBe(5);
    expect(skipCode('``a ` b`` c', 0)).toBe(9);
    expect(skipCode('``open', 0)).toBe(2);
    expect(skipCode('plain', 0)).toBe(0);
  });
});

describe('line grammar', () => {
  it('splits table rows on unescaped pipes outside code spans', () => {
    expect(splitRow('| a | `b|c` | d\\|e |')).toEqual(['a', '`b|c`', 'd|e']);
    expect(isTableStart(['a | b', '--- | :-:'], 0)).toBe(true);
    expect(isTableStart(['a | b', 'plain'], 0)).toBe(false);
  });

  it('lets bullets and lists starting at 1 interrupt a paragraph, but not other numbers', () => {
    expect(interruptsParagraph(['- item'], 0)).toBe(true);
    expect(interruptsParagraph(['1. first'], 0)).toBe(true);
    expect(interruptsParagraph(['2. second'], 0)).toBe(false);
    expect(interruptsParagraph(['::: tip'], 0)).toBe(true);
    expect(interruptsParagraph(['plain text'], 0)).toBe(false);
  });
});
