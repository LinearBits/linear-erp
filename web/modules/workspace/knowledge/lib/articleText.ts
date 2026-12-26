/**
 * A knowledge article's body as plain-text blocks. linear-erp stores the body
 * as editor blocks (a JSON array whose `content` is an HTML fragment), as
 * HTML, or as plain text / Markdown. Everything is reduced to text here and
 * rendered as React text nodes, so no stored markup ever reaches the DOM.
 */
export type ArticleBlock =
  | { readonly kind: 'heading'; readonly level: 1 | 2 | 3; readonly text: string }
  | { readonly kind: 'paragraph'; readonly text: string }
  | { readonly kind: 'bullet'; readonly text: string }
  | { readonly kind: 'number'; readonly text: string }
  | { readonly kind: 'check'; readonly text: string; readonly checked: boolean }
  | { readonly kind: 'quote'; readonly text: string }
  | { readonly kind: 'code'; readonly text: string }
  | { readonly kind: 'divider' };

const NAMED_ENTITIES: Readonly<Record<string, string>> = {
  amp: '&',
  lt: '<',
  gt: '>',
  quot: '"',
  apos: "'",
  nbsp: ' ',
};

function decodeEntities(text: string): string {
  return text.replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (match, body: string) => {
    if (body[0] === '#') {
      const code =
        body[1] === 'x' || body[1] === 'X'
          ? Number.parseInt(body.slice(2), 16)
          : Number.parseInt(body.slice(1), 10);
      return Number.isFinite(code) && code > 0 && code <= 0x10ffff
        ? String.fromCodePoint(code)
        : match;
    }
    return NAMED_ENTITIES[body.toLowerCase()] ?? match;
  });
}

function dropScripts(html: string): string {
  return html.replace(/<(script|style|template|iframe|object)\b[\s\S]*?<\/\1\s*>/gi, '');
}

/** Text of an inline HTML fragment: line breaks kept, tags dropped, entities decoded. */
export function htmlToText(html: string): string {
  return decodeEntities(
    dropScripts(html)
      .replace(/<br\s*\/?>/gi, '\n')
      .replace(/<[^>]*>/g, ''),
  ).trim();
}

/** A whole HTML body as Markdown-shaped text, so the Markdown reader can split it into blocks. */
function htmlToMarkdown(html: string): string {
  const marked = dropScripts(html)
    .replace(/<br\s*\/?>/gi, '\n')
    .replace(/<hr\b[^>]*>/gi, '\n\n---\n\n')
    .replace(
      /<h([1-6])\b[^>]*>/gi,
      (_m, level: string) => `\n\n${'#'.repeat(Math.min(3, Number(level)))} `,
    )
    .replace(/<li\b[^>]*>/gi, '\n- ')
    .replace(/<blockquote\b[^>]*>/gi, '\n\n> ')
    .replace(/<pre\b[^>]*>/gi, '\n\n```\n')
    .replace(/<\/pre\s*>/gi, '\n```\n\n')
    .replace(/<\/(p|div|h[1-6]|ul|ol|blockquote|table|tr|section|article)\s*>/gi, '\n\n')
    .replace(/<\/(td|th)\s*>/gi, ' | ');
  return decodeEntities(marked.replace(/<[^>]*>/g, ''));
}

const FENCE = /^\s*```/;
const HEADING = /^(#{1,6})\s+(.*)$/;
const CHECK = /^\s*[-*+]\s+\[( |x|X)\]\s+(.*)$/;
const BULLET = /^\s*[-*+•]\s+(.*)$/;
const NUMBER = /^\s*\d+[.)]\s+(.*)$/;
const QUOTE = /^\s*>\s?(.*)$/;
const DIVIDER = /^\s*(-{3,}|\*{3,}|_{3,})\s*$/;

function stripEmphasis(text: string): string {
  return text.replace(/(\*\*|__)(.+?)\1/g, '$2').trim();
}

/** Plain text or Markdown (headings, lists, quotes, fences, rules) as blocks. */
function markdownBlocks(source: string): ArticleBlock[] {
  const blocks: ArticleBlock[] = [];
  const lines = source.replace(/\r\n?/g, '\n').split('\n');
  let paragraph: string[] = [];
  let quote: string[] = [];
  const flush = () => {
    const text = stripEmphasis(paragraph.join('\n'));
    if (text) blocks.push({ kind: 'paragraph', text });
    paragraph = [];
    const quoted = stripEmphasis(quote.join('\n'));
    if (quoted) blocks.push({ kind: 'quote', text: quoted });
    quote = [];
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i] ?? '';
    if (FENCE.test(line)) {
      flush();
      const code: string[] = [];
      for (i += 1; i < lines.length && !FENCE.test(lines[i] ?? ''); i++) code.push(lines[i] ?? '');
      const text = code.join('\n').replace(/^\n+|\s+$/g, '');
      if (text) blocks.push({ kind: 'code', text });
      continue;
    }
    if (!line.trim()) {
      flush();
      continue;
    }
    const quoted = QUOTE.exec(line);
    if (quoted) {
      if (paragraph.length) flush();
      quote.push(quoted[1] ?? '');
      continue;
    }
    if (quote.length) flush();
    let match: RegExpExecArray | null;
    if (DIVIDER.test(line)) {
      flush();
      blocks.push({ kind: 'divider' });
    } else if ((match = HEADING.exec(line))) {
      flush();
      const level = Math.min(3, match[1]?.length ?? 1) as 1 | 2 | 3;
      const text = stripEmphasis(match[2] ?? '');
      if (text) blocks.push({ kind: 'heading', level, text });
    } else if ((match = CHECK.exec(line))) {
      flush();
      blocks.push({
        kind: 'check',
        checked: match[1] !== ' ',
        text: stripEmphasis(match[2] ?? ''),
      });
    } else if ((match = BULLET.exec(line))) {
      flush();
      const text = stripEmphasis(match[1] ?? '');
      if (text) blocks.push({ kind: 'bullet', text });
    } else if ((match = NUMBER.exec(line))) {
      flush();
      const text = stripEmphasis(match[1] ?? '');
      if (text) blocks.push({ kind: 'number', text });
    } else {
      paragraph.push(line.trim());
    }
  }
  flush();
  return blocks;
}

function record(value: unknown): Readonly<Record<string, unknown>> {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function editorBlock(raw: unknown): ArticleBlock | null {
  const block = record(raw);
  const props = record(block['props']);
  const content = typeof block['content'] === 'string' ? block['content'] : '';
  const text = htmlToText(content);
  switch (block['type']) {
    case 'heading-1':
      return text ? { kind: 'heading', level: 1, text } : null;
    case 'heading-2':
      return text ? { kind: 'heading', level: 2, text } : null;
    case 'heading-3':
      return text ? { kind: 'heading', level: 3, text } : null;
    case 'bullet-list':
      return text ? { kind: 'bullet', text } : null;
    case 'numbered-list':
      return text ? { kind: 'number', text } : null;
    case 'check-list':
      return text ? { kind: 'check', text, checked: props['checked'] === true } : null;
    case 'quote':
      return text ? { kind: 'quote', text } : null;
    case 'code':
    case 'math':
    case 'mermaid':
      return text ? { kind: 'code', text } : null;
    case 'divider':
      return { kind: 'divider' };
    case 'table': {
      const rows = Array.isArray(props['rows']) ? (props['rows'] as unknown[]) : [];
      const lines = rows
        .map((row) =>
          Array.isArray(row) ? row.map((cell) => htmlToText(String(cell ?? ''))).join(' | ') : '',
        )
        .filter(Boolean);
      return lines.length ? { kind: 'code', text: lines.join('\n') } : null;
    }
    default:
      return text ? { kind: 'paragraph', text } : null;
  }
}

function looksLikeHtml(text: string): boolean {
  return /<\/?[a-z][a-z0-9-]*(\s[^>]*)?\/?>/i.test(text);
}

/** The article body (`Document.content`) as blocks to render. */
export function articleBlocks(content: unknown): ArticleBlock[] {
  let value = content;
  if (typeof value === 'string' && value.trim().startsWith('[')) {
    try {
      value = JSON.parse(value) as unknown;
    } catch {
      // Not JSON after all: read it as text.
    }
  }
  if (Array.isArray(value)) {
    return value.map(editorBlock).filter((b): b is ArticleBlock => b !== null);
  }
  if (typeof value !== 'string' || !value.trim()) return [];
  return markdownBlocks(looksLikeHtml(value) ? htmlToMarkdown(value) : value);
}
