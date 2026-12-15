/**
 * A Markdown reader for the docs library: CommonMark blocks, the GFM pieces
 * the docs use (tables, task lists, strikethrough, autolinks), and the
 * Docusaurus extras (front matter, `:::` admonitions, `{#id}` heading ids).
 * MDX/JSX has no runtime here, so a JSX block
 * becomes a `jsx` block the reader shows as source. Output is plain data; the
 * view turns it into React text nodes, so nothing is ever parsed as HTML.
 */

import { splitFrontMatter, type FrontMatter } from './frontMatter';
import { inlineText, parseInline, slugify, type Inline } from './markdownInline';
import {
  ADMONITION_CLOSE,
  ADMONITION_OPEN,
  dedent,
  FENCE,
  HEADING,
  HR,
  indentOf,
  interruptsParagraph,
  isBlank,
  isListStart,
  isTableStart,
  JSX_BLOCK,
  MDX_COMMENT,
  QUOTE,
  splitRow,
} from './markdownLines';

export type AdmonitionKind = 'note' | 'tip' | 'info' | 'warning' | 'danger';
export type TableAlign = 'left' | 'center' | 'right' | null;
type HeadingLevel = 1 | 2 | 3 | 4 | 5 | 6;

export interface ListItem {
  readonly checked: boolean | undefined;
  readonly blocks: readonly Block[];
}

export type Block =
  | {
      readonly t: 'heading';
      readonly level: HeadingLevel;
      readonly id: string;
      readonly text: string;
      readonly c: readonly Inline[];
    }
  | { readonly t: 'paragraph'; readonly c: readonly Inline[] }
  | {
      readonly t: 'code';
      readonly lang: string;
      readonly title: string | undefined;
      readonly code: string;
    }
  | {
      readonly t: 'list';
      readonly ordered: boolean;
      readonly start: number;
      readonly items: readonly ListItem[];
    }
  | { readonly t: 'quote'; readonly blocks: readonly Block[] }
  | {
      readonly t: 'table';
      readonly align: readonly TableAlign[];
      readonly head: readonly (readonly Inline[])[];
      readonly rows: readonly (readonly (readonly Inline[])[])[];
    }
  | { readonly t: 'hr' }
  | {
      readonly t: 'admonition';
      readonly kind: AdmonitionKind;
      readonly title: string | undefined;
      readonly blocks: readonly Block[];
    }
  | { readonly t: 'jsx'; readonly source: string };

export interface TocHeading {
  readonly id: string;
  readonly text: string;
  readonly level: HeadingLevel;
}

export interface ParsedMarkdown {
  readonly data: FrontMatter;
  readonly blocks: readonly Block[];
  readonly headings: readonly TocHeading[];
  /** The first `#` heading's text. */
  readonly title: string | undefined;
}

interface Ctx {
  readonly slugs: Map<string, number>;
  readonly headings: TocHeading[];
}

const ADMONITION_KINDS: Readonly<Record<string, AdmonitionKind>> = {
  note: 'note',
  secondary: 'note',
  tip: 'tip',
  success: 'tip',
  info: 'info',
  important: 'info',
  warning: 'warning',
  caution: 'warning',
  danger: 'danger',
};

function headingBlock(level: HeadingLevel, raw: string, ctx: Ctx): Block {
  let source = raw;
  let explicit: string | undefined;
  const custom = /\s*\{#([\w-]+)\}\s*$/.exec(source);
  if (custom?.[1]) {
    explicit = custom[1];
    source = source.slice(0, custom.index);
  }
  const c = parseInline(source);
  const text = inlineText(c).trim();
  const base = explicit ?? (slugify(text) || 'section');
  let id = base;
  if (ctx.slugs.has(base)) {
    let n = ctx.slugs.get(base) ?? 0;
    do {
      n++;
      id = `${base}-${n}`;
    } while (ctx.slugs.has(id));
    ctx.slugs.set(base, n);
  }
  ctx.slugs.set(id, ctx.slugs.get(id) ?? 0);
  ctx.headings.push({ id, text, level });
  return { t: 'heading', level, id, text, c };
}

function parseBlocks(lines: readonly string[], ctx: Ctx, top: boolean): Block[] {
  const blocks: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i] ?? '';
    if (isBlank(line)) {
      i++;
      continue;
    }

    if (MDX_COMMENT.test(line)) {
      i++;
      continue;
    }
    if (top && /^(?:import|export)\s.+(?:from\s+['"]|=)/.test(line)) {
      i++;
      continue;
    }

    const fence = FENCE.exec(line);
    if (fence && !(fence[2]?.startsWith('`') && fence[3]?.includes('`'))) {
      const indent = fence[1]?.length ?? 0;
      const marker = fence[2] ?? '```';
      const info = (fence[3] ?? '').trim();
      const body: string[] = [];
      i++;
      while (i < lines.length) {
        const inner = lines[i] ?? '';
        const close = /^ {0,3}(`{3,}|~{3,})[ \t]*$/.exec(inner);
        if (close?.[1] && close[1][0] === marker[0] && close[1].length >= marker.length) {
          i++;
          break;
        }
        body.push(dedent(inner, indent));
        i++;
      }
      const lang = (/^[^\s{]+/.exec(info)?.[0] ?? '').toLowerCase();
      const title = /title=(?:"([^"]*)"|'([^']*)'|(\S+))/.exec(info);
      blocks.push({
        t: 'code',
        lang,
        title: title ? (title[1] ?? title[2] ?? title[3]) : undefined,
        code: body.join('\n'),
      });
      continue;
    }

    const admonition = ADMONITION_OPEN.exec(line);
    if (admonition?.[1]) {
      const body: string[] = [];
      let depth = 1;
      i++;
      while (i < lines.length) {
        const inner = lines[i] ?? '';
        if (ADMONITION_OPEN.test(inner)) depth++;
        else if (ADMONITION_CLOSE.test(inner)) {
          depth--;
          if (depth === 0) {
            i++;
            break;
          }
        }
        body.push(inner);
        i++;
      }
      const title = (admonition[2] ?? '').replace(/^\[|\]$/g, '').trim();
      blocks.push({
        t: 'admonition',
        kind: ADMONITION_KINDS[admonition[1].toLowerCase()] ?? 'note',
        title: title || undefined,
        blocks: parseBlocks(body, ctx, false),
      });
      continue;
    }

    const heading = HEADING.exec(line);
    if (heading?.[1]) {
      blocks.push(headingBlock(heading[1].length as HeadingLevel, heading[2] ?? '', ctx));
      i++;
      continue;
    }

    if (HR.test(line)) {
      blocks.push({ t: 'hr' });
      i++;
      continue;
    }

    if (QUOTE.test(line)) {
      const body: string[] = [];
      while (i < lines.length && QUOTE.test(lines[i] ?? '')) {
        body.push((lines[i] ?? '').replace(/^ {0,3}> ?/, ''));
        i++;
      }
      blocks.push({ t: 'quote', blocks: parseBlocks(body, ctx, false) });
      continue;
    }

    if (isTableStart(lines, i)) {
      const head = splitRow(line);
      const align = splitRow(lines[i + 1] ?? '').map((cell): TableAlign => {
        const left = cell.startsWith(':');
        const right = cell.endsWith(':');
        return left && right ? 'center' : right ? 'right' : left ? 'left' : null;
      });
      i += 2;
      const rows: Inline[][][] = [];
      while (i < lines.length && !isBlank(lines[i]) && (lines[i] ?? '').includes('|')) {
        const cells = splitRow(lines[i] ?? '');
        rows.push(head.map((_, col) => parseInline(cells[col] ?? '')));
        i++;
      }
      blocks.push({
        t: 'table',
        align: head.map((_, col) => align[col] ?? null),
        head: head.map((cell) => parseInline(cell)),
        rows,
      });
      continue;
    }

    const list = isListStart(line);
    if (list) {
      const ordered = /\d/.test(list[2] ?? '');
      const bullet = (list[2] ?? '').slice(-1);
      const start = ordered ? Number.parseInt(list[2] ?? '1', 10) : 1;
      const items: ListItem[] = [];
      while (i < lines.length) {
        const itemMatch = isListStart(lines[i] ?? '');
        if (
          !itemMatch ||
          /\d/.test(itemMatch[2] ?? '') !== ordered ||
          (itemMatch[2] ?? '').slice(-1) !== bullet
        )
          break;
        const markerIndent = itemMatch[1]?.length ?? 0;
        const gap = itemMatch[3]?.length ?? 1;
        const contentIndent = markerIndent + (itemMatch[2]?.length ?? 1) + (gap > 4 ? 1 : gap);
        const body: string[] = [itemMatch[4] ?? ''];
        i++;
        while (i < lines.length) {
          const next = lines[i] ?? '';
          if (isBlank(next)) {
            let k = i;
            while (k < lines.length && isBlank(lines[k])) k++;
            const after = lines[k];
            if (after !== undefined && indentOf(after) >= contentIndent) {
              while (i < k) {
                body.push('');
                i++;
              }
              continue;
            }
            break;
          }
          if (indentOf(next) >= contentIndent) {
            body.push(dedent(next, contentIndent));
            i++;
            continue;
          }
          const last = body[body.length - 1] ?? '';
          const lazy =
            !isBlank(last) &&
            !isListStart(next) &&
            !interruptsParagraph(lines, i) &&
            !FENCE.test(last);
          if (lazy) {
            body.push(next.trim());
            i++;
            continue;
          }
          break;
        }
        let checked: boolean | undefined;
        const task = /^\[([ xX])\][ \t]+/.exec(body[0] ?? '');
        if (task) {
          checked = task[1] !== ' ';
          body[0] = (body[0] ?? '').slice(task[0].length);
        }
        items.push({ checked, blocks: parseBlocks(body, ctx, false) });
        while (i < lines.length && isBlank(lines[i])) {
          const peek = lines.slice(i).find((l) => !isBlank(l));
          const peekMatch = peek === undefined ? null : isListStart(peek);
          if (
            peekMatch &&
            (peekMatch[1]?.length ?? 0) <= markerIndent + 3 &&
            (peekMatch[2] ?? '').slice(-1) === bullet
          )
            i++;
          else break;
        }
      }
      blocks.push({ t: 'list', ordered, start, items });
      continue;
    }

    if (JSX_BLOCK.test(line)) {
      const body: string[] = [];
      while (i < lines.length && !isBlank(lines[i])) {
        body.push(lines[i] ?? '');
        i++;
      }
      blocks.push({ t: 'jsx', source: body.join('\n').trim() });
      continue;
    }

    const para: string[] = [line.replace(/^\s+/, '')];
    i++;
    let setext: HeadingLevel | undefined;
    while (i < lines.length && !isBlank(lines[i])) {
      const next = lines[i] ?? '';
      if (/^ {0,3}=+[ \t]*$/.test(next)) {
        setext = 1;
        i++;
        break;
      }
      if (/^ {0,3}-+[ \t]*$/.test(next)) {
        setext = 2;
        i++;
        break;
      }
      if (interruptsParagraph(lines, i)) break;
      para.push(next.replace(/^\s+/, ''));
      i++;
    }
    const text = para.join('\n');
    blocks.push(
      setext
        ? headingBlock(setext, text.replace(/\n/g, ' '), ctx)
        : { t: 'paragraph', c: parseInline(text) },
    );
  }
  return blocks;
}

/** Parses a Markdown/MDX document, front matter included. */
export function parseMarkdown(source: string): ParsedMarkdown {
  const { data, body } = splitFrontMatter(source);
  const lines = body
    .split('\n')
    .map((line) => line.replace(/^\t+/, (tabs) => '    '.repeat(tabs.length)));
  const ctx: Ctx = { slugs: new Map(), headings: [] };
  const blocks = parseBlocks(lines, ctx, true);
  const first = blocks.find((block) => block.t === 'heading' && block.level === 1);
  return {
    data,
    blocks,
    headings: ctx.headings,
    title: first?.t === 'heading' ? first.text : undefined,
  };
}

/** `h2`/`h3` headings, the range Docusaurus puts in "On this page". */
export function tocOf(parsed: ParsedMarkdown): TocHeading[] {
  return parsed.headings.filter((h) => h.level === 2 || h.level === 3);
}
