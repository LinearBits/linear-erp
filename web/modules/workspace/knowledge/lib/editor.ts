/**
 * The article editor (linear-erp KnowledgeBase editor and its blocks): the
 * body is Markdown, which the reader (`articleText.ts`) splits into blocks.
 * These helpers insert a block at the cursor, outline the headings, compare
 * two versions, and read a saved version back (linear-erp saved version
 * bodies as editor blocks: a JSON array of `{ type, content }`).
 */

export const BLOCK_KINDS = [
  { value: 'h2', label: 'Heading', prefix: '## ' },
  { value: 'h3', label: 'Subheading', prefix: '### ' },
  { value: 'bullet', label: 'Bulleted list', prefix: '- ' },
  { value: 'number', label: 'Numbered list', prefix: '1. ' },
  { value: 'check', label: 'Checklist', prefix: '- [ ] ' },
  { value: 'quote', label: 'Quote', prefix: '> ' },
  { value: 'code', label: 'Code', prefix: '' },
  { value: 'divider', label: 'Divider', prefix: '' },
] as const;

export type BlockKind = (typeof BLOCK_KINDS)[number]['value'];

/** How the editor lays out the text and its preview (`?mode=`). */
export const EDITOR_MODES = [
  { value: 'split', label: 'Side by side' },
  { value: 'write', label: 'Write' },
  { value: 'preview', label: 'Preview' },
] as const;

export type EditorMode = (typeof EDITOR_MODES)[number]['value'];

export interface EditResult {
  readonly text: string;
  /** Where the cursor goes after the edit. */
  readonly cursor: number;
}

function lineStart(text: string, at: number): number {
  return at === 0 ? 0 : text.lastIndexOf('\n', at - 1) + 1;
}

function lineEnd(text: string, at: number): number {
  const end = text.indexOf('\n', at);
  return end < 0 ? text.length : end;
}

/**
 * Turns the selected lines into a block of `kind` (each line prefixed; a
 * numbered list counts up), or, for code and a divider, wraps or inserts.
 * A line that already carries a list or heading prefix loses it first.
 */
export function applyBlock(text: string, from: number, to: number, kind: BlockKind): EditResult {
  const start = lineStart(text, from);
  const end = lineEnd(text, to > from && text[to - 1] === '\n' ? to - 1 : Math.max(from, to));
  const selected = text.slice(start, end);
  const before = text.slice(0, start);
  const after = text.slice(end);
  if (kind === 'divider') {
    const insert = `${selected}${selected ? '\n' : ''}\n---\n`;
    return { text: before + insert + after, cursor: start + insert.length };
  }
  if (kind === 'code') {
    const body = selected || '';
    const insert = `\`\`\`\n${body}\n\`\`\``;
    return { text: before + insert + after, cursor: start + 4 + body.length };
  }
  const meta = BLOCK_KINDS.find((b) => b.value === kind)!;
  const lines = selected
    .split('\n')
    .map((line) =>
      line.replace(/^\s*(#{1,6}\s+|[-*+]\s+\[[ xX]\]\s+|[-*+•]\s+|\d+[.)]\s+|>\s?)/, ''),
    );
  const replaced = lines
    .map((line, i) => (kind === 'number' ? `${i + 1}. ${line}` : `${meta.prefix}${line}`))
    .join('\n');
  return { text: before + replaced + after, cursor: start + replaced.length };
}

export interface OutlineEntry {
  readonly level: 1 | 2 | 3;
  readonly text: string;
  /** Offset of the heading line, to move the cursor there. */
  readonly at: number;
}

/** The headings, outside code fences, in order. */
export function outline(text: string): OutlineEntry[] {
  const out: OutlineEntry[] = [];
  let fenced = false;
  let at = 0;
  for (const line of text.split('\n')) {
    if (/^\s*```/.test(line)) fenced = !fenced;
    const match = !fenced ? /^(#{1,3})\s+(.+)$/.exec(line) : null;
    if (match) {
      out.push({
        level: match[1]!.length as 1 | 2 | 3,
        text: match[2]!.trim(),
        at,
      });
    }
    at += line.length + 1;
  }
  return out;
}

export function wordCount(text: string): number {
  const words = text.replace(/[#>*`\-[\]_]/g, ' ').match(/\S+/g);
  return words ? words.length : 0;
}

/** About 220 words a minute, at least one. */
export function readingMinutes(text: string): number {
  return Math.max(1, Math.round(wordCount(text) / 220));
}

export interface LineDiff {
  readonly added: number;
  readonly removed: number;
}

/** Lines added and removed going from `from` to `to`, counted as multisets. */
export function lineDiff(from: string, to: string): LineDiff {
  const count = (text: string) => {
    const map = new Map<string, number>();
    for (const line of text.split('\n')) {
      const key = line.trim();
      if (key) map.set(key, (map.get(key) ?? 0) + 1);
    }
    return map;
  };
  const a = count(from);
  const b = count(to);
  let added = 0;
  let removed = 0;
  for (const [line, n] of b) added += Math.max(0, n - (a.get(line) ?? 0));
  for (const [line, n] of a) removed += Math.max(0, n - (b.get(line) ?? 0));
  return { added, removed };
}

/**
 * A saved version's body as text: a block array (`[{ type, content }]`,
 * the linear-erp editor's form) joins its contents; a string is itself.
 */
export function versionText(content: unknown): string {
  let value = content;
  if (typeof value === 'string' && value.trimStart().startsWith('[')) {
    try {
      value = JSON.parse(value) as unknown;
    } catch {
      return content as string;
    }
  }
  if (Array.isArray(value)) {
    return value
      .map((block) =>
        block &&
        typeof block === 'object' &&
        typeof (block as { content?: unknown }).content === 'string'
          ? (block as { content: string }).content
          : '',
      )
      .filter(Boolean)
      .join('\n\n');
  }
  return typeof value === 'string' ? value : '';
}

/**
 * The version saved before an article changes: its previous title and body
 * (as one paragraph block, which linear-erp's editor also reads). The server
 * numbers it.
 */
export function versionPayload(
  previous: { readonly id: string; readonly title: string; readonly content: string },
  summary: string,
  authorName: string,
): Record<string, unknown> {
  return {
    document_id: previous.id,
    // Required by the server, which replaces it with the document's next number.
    version_number: '0',
    title: previous.title,
    content: [{ type: 'paragraph', content: previous.content }],
    change_summary: summary.trim() || 'Saved before an edit',
    ...(authorName.trim() ? { created_by_name: authorName.trim() } : {}),
    is_auto_save: false,
  };
}
