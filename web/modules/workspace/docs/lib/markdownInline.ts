/**
 * Inline Markdown for the docs reader: code spans, emphasis, links, images,
 * autolinks, hard breaks, and entities, parsed into plain data.
 */

export type Inline =
  | { readonly t: 'text'; readonly v: string }
  | { readonly t: 'code'; readonly v: string }
  | { readonly t: 'strong' | 'em' | 'del'; readonly c: readonly Inline[] }
  | { readonly t: 'link'; readonly href: string; readonly c: readonly Inline[] }
  | { readonly t: 'img'; readonly src: string; readonly alt: string }
  | { readonly t: 'br' };

// ── Text helpers ────────────────────────────────────────────────────────

const ENTITIES: Readonly<Record<string, string>> = {
  amp: '&',
  lt: '<',
  gt: '>',
  quot: '"',
  apos: "'",
  nbsp: ' ',
  mdash: '—',
  ndash: '–',
  hellip: '…',
  copy: '©',
  rarr: '→',
  larr: '←',
};

function decodeEntities(text: string): string {
  return text.replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (whole, name: string) => {
    if (name.startsWith('#x') || name.startsWith('#X')) {
      const code = Number.parseInt(name.slice(2), 16);
      return Number.isFinite(code) && code > 0 && code <= 0x10ffff
        ? String.fromCodePoint(code)
        : whole;
    }
    if (name.startsWith('#')) {
      const code = Number.parseInt(name.slice(1), 10);
      return Number.isFinite(code) && code > 0 && code <= 0x10ffff
        ? String.fromCodePoint(code)
        : whole;
    }
    return ENTITIES[name.toLowerCase()] ?? whole;
  });
}

/** Plain text of inline content (headings, alt text, search). */
export function inlineText(nodes: readonly Inline[]): string {
  let out = '';
  for (const node of nodes) {
    switch (node.t) {
      case 'text':
      case 'code':
        out += node.v;
        break;
      case 'br':
        out += ' ';
        break;
      case 'img':
        out += node.alt;
        break;
      default:
        out += inlineText(node.c);
    }
  }
  return out;
}

/** GitHub-style heading slug (what Docusaurus uses for anchors). */
export function slugify(text: string): string {
  return text
    .toLowerCase()
    .trim()
    .replace(/[^\p{L}\p{M}\p{N}\p{Pc} -]/gu, '')
    .replace(/ /g, '-');
}

// ── Inline parsing ──────────────────────────────────────────────────────

const ESCAPABLE = /[!"#$%&'()*+,\-./:;<=>?@[\\\]^_`{|}~]/;

function runLength(src: string, at: number, ch: string): number {
  let n = 0;
  while (src[at + n] === ch) n++;
  return n;
}

/** Index of the backtick run closing a code span opened by `run` backticks. */
function codeSpanEnd(src: string, from: number, run: number): number {
  let i = from;
  while (i < src.length) {
    const at = src.indexOf('`', i);
    if (at === -1) return -1;
    const n = runLength(src, at, '`');
    if (n === run) return at;
    i = at + n;
  }
  return -1;
}

/** The index just past the code span starting at `at` (or `at` itself when none starts there). */
export function skipCode(src: string, at: number): number {
  if (src[at] !== '`') return at;
  const run = runLength(src, at, '`');
  const end = codeSpanEnd(src, at + run, run);
  return end === -1 ? at + run : end + run;
}

function isWordChar(ch: string | undefined): boolean {
  return ch !== undefined && /[\p{L}\p{N}]/u.test(ch);
}

function isSpace(ch: string | undefined): boolean {
  return ch === undefined || /\s/.test(ch);
}

interface LinkMatch {
  readonly text: string;
  readonly href: string;
  readonly end: number;
}

/** `[text](href "title")` starting at the `[` at `at`. */
function linkAt(src: string, at: number): LinkMatch | null {
  let depth = 0;
  let i = at;
  for (; i < src.length; i++) {
    const ch = src[i];
    if (ch === '\\') {
      i++;
      continue;
    }
    if (ch === '`') {
      i = skipCode(src, i) - 1;
      continue;
    }
    if (ch === '[') depth++;
    else if (ch === ']') {
      depth--;
      if (depth === 0) break;
    }
  }
  if (depth !== 0 || src[i + 1] !== '(') return null;
  const text = src.slice(at + 1, i);
  let j = i + 2;
  while (src[j] === ' ') j++;
  let href = '';
  if (src[j] === '<') {
    const close = src.indexOf('>', j);
    if (close === -1) return null;
    href = src.slice(j + 1, close);
    j = close + 1;
  } else {
    let parens = 0;
    const start = j;
    for (; j < src.length; j++) {
      const ch = src[j];
      if (ch === '\\') {
        j++;
        continue;
      }
      if (ch === '(') parens++;
      else if (ch === ')') {
        if (parens === 0) break;
        parens--;
      } else if (ch !== undefined && /\s/.test(ch)) break;
    }
    href = src.slice(start, j);
  }
  while (src[j] === ' ') j++;
  const quote = src[j];
  if (quote === '"' || quote === "'") {
    const close = src.indexOf(quote, j + 1);
    if (close === -1) return null;
    j = close + 1;
    while (src[j] === ' ') j++;
  }
  if (src[j] !== ')') return null;
  return { text, href: href.replace(/\\(.)/g, '$1'), end: j + 1 };
}

/** Closing delimiter of `width` (1 or 2) `ch`s for emphasis opened at `from`. */
function emphasisClose(src: string, from: number, ch: string, width: number): number {
  let i = from;
  while (i < src.length) {
    const c = src[i];
    if (c === '\\') {
      i += 2;
      continue;
    }
    if (c === '`') {
      i = skipCode(src, i);
      continue;
    }
    if (c === '[') {
      const link = linkAt(src, i);
      if (link) {
        i = link.end;
        continue;
      }
    }
    if (c === ch) {
      const n = runLength(src, i, ch);
      const fits = width === 2 ? n >= 2 : n === 1 || n === 3;
      if (fits && i > from && !isSpace(src[i - 1]) && (ch !== '_' || !isWordChar(src[i + n]))) {
        return width === 2 ? i + n - 2 : i;
      }
      i += n;
      continue;
    }
    i++;
  }
  return -1;
}

interface InlineMatch {
  readonly node: Inline;
  readonly end: number;
}

function emphasisAt(src: string, at: number, inLink: boolean): InlineMatch | null {
  const ch = src[at];
  if (ch === undefined) return null;
  const run = runLength(src, at, ch);
  if (ch === '~') {
    if (run !== 2 || isSpace(src[at + 2])) return null;
    const close = src.indexOf('~~', at + 2);
    if (close === -1 || close === at + 2) return null;
    return { node: { t: 'del', c: parseInline(src.slice(at + 2, close), inLink) }, end: close + 2 };
  }
  if (ch !== '*' && ch !== '_') return null;
  if (ch === '_' && isWordChar(src[at - 1])) return null;
  if (isSpace(src[at + run])) return null;
  if (run >= 2) {
    const close = emphasisClose(src, at + 2, ch, 2);
    if (close !== -1) {
      return {
        node: { t: 'strong', c: parseInline(src.slice(at + 2, close), inLink) },
        end: close + 2,
      };
    }
  }
  const close = emphasisClose(src, at + 1, ch, 1);
  if (close === -1) return null;
  return { node: { t: 'em', c: parseInline(src.slice(at + 1, close), inLink) }, end: close + 1 };
}

const AUTOLINK = /^https?:\/\/[^\s<>`]*[^\s<>`.,:;!?'")\]*_~]/;

function pushText(out: Inline[], text: string): void {
  if (!text) return;
  const last = out[out.length - 1];
  if (last?.t === 'text') out[out.length - 1] = { t: 'text', v: last.v + text };
  else out.push({ t: 'text', v: text });
}

/** Inline Markdown to nodes; inside link text (`inLink`) URLs stay plain text so links never nest. */
export function parseInline(src: string, inLink = false): Inline[] {
  const out: Inline[] = [];
  let buf = '';
  const flush = () => {
    pushText(out, decodeEntities(buf));
    buf = '';
  };
  let i = 0;
  while (i < src.length) {
    const ch = src[i] ?? '';
    if (ch === '\\') {
      const next = src[i + 1];
      if (next === '\n') {
        flush();
        out.push({ t: 'br' });
        i += 2;
        continue;
      }
      if (next !== undefined && ESCAPABLE.test(next)) {
        buf += next;
        i += 2;
        continue;
      }
    } else if (ch === '\n') {
      if (/ {2,}$/.test(buf)) {
        buf = buf.replace(/ +$/, '');
        flush();
        out.push({ t: 'br' });
      } else {
        buf = `${buf.replace(/ +$/, '')} `;
      }
      i++;
      while (src[i] === ' ') i++;
      continue;
    } else if (ch === '`') {
      const run = runLength(src, i, '`');
      const close = codeSpanEnd(src, i + run, run);
      if (close !== -1) {
        flush();
        let code = src.slice(i + run, close).replace(/\n/g, ' ');
        if (code.length > 2 && code.startsWith(' ') && code.endsWith(' ') && code.trim())
          code = code.slice(1, -1);
        out.push({ t: 'code', v: code });
        i = close + run;
        continue;
      }
      buf += '`'.repeat(run);
      i += run;
      continue;
    } else if (ch === '!' && src[i + 1] === '[') {
      const link = linkAt(src, i + 1);
      if (link) {
        flush();
        out.push({ t: 'img', src: link.href, alt: inlineText(parseInline(link.text)) });
        i = link.end;
        continue;
      }
    } else if (ch === '[') {
      const link = linkAt(src, i);
      if (link) {
        flush();
        out.push({ t: 'link', href: link.href, c: parseInline(link.text, true) });
        i = link.end;
        continue;
      }
    } else if (ch === '<') {
      const rest = src.slice(i);
      const auto = /^<((?:https?|mailto):[^\s<>]+)>/i.exec(rest);
      if (auto?.[1]) {
        const label = auto[1].replace(/^mailto:/i, '');
        if (inLink) buf += label;
        else {
          flush();
          out.push({ t: 'link', href: auto[1], c: [{ t: 'text', v: label }] });
        }
        i += auto[0].length;
        continue;
      }
      const br = /^<br\s*\/?>/i.exec(rest);
      if (br) {
        flush();
        out.push({ t: 'br' });
        i += br[0].length;
        continue;
      }
      const tag = /^(?:<!--[\s\S]*?-->|<\/?[A-Za-z][\w.:-]*(?:\s[^<>]*)?\/?>)/.exec(rest);
      if (tag) {
        i += tag[0].length;
        continue;
      }
    } else if (ch === '{' && src.startsWith('{/*', i)) {
      const end = src.indexOf('*/}', i + 3);
      if (end !== -1) {
        i = end + 3;
        continue;
      }
    } else if (ch === '*' || ch === '_' || ch === '~') {
      const em = emphasisAt(src, i, inLink);
      if (em) {
        flush();
        out.push(em.node);
        i = em.end;
        continue;
      }
      const run = runLength(src, i, ch);
      buf += ch.repeat(run);
      i += run;
      continue;
    } else if (
      !inLink &&
      (ch === 'h' || ch === 'H') &&
      !isWordChar(src[i - 1]) &&
      src[i - 1] !== '/'
    ) {
      const auto = AUTOLINK.exec(src.slice(i));
      if (auto) {
        flush();
        out.push({ t: 'link', href: auto[0], c: [{ t: 'text', v: auto[0] }] });
        i += auto[0].length;
        continue;
      }
    }
    buf += ch;
    i++;
  }
  flush();
  return out;
}
