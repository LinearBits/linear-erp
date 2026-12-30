import type { Block } from './markdown';
import { blocksText } from './markdownText';

export interface SearchSource {
  /** Doc id. */
  readonly key: string;
  readonly title: string;
  /** Section label. */
  readonly group: string;
  readonly blocks: readonly Block[];
}

interface Chunk {
  readonly source: SearchSource;
  readonly titleLower: string;
  readonly anchor: string | undefined;
  readonly heading: string | undefined;
  readonly text: string;
  readonly lower: string;
  readonly headingLower: string;
}

export interface SearchIndex {
  readonly size: number;
  readonly chunks: readonly Chunk[];
}

export interface SnippetPart {
  readonly text: string;
  readonly mark: boolean;
}

export interface SearchHit {
  readonly key: string;
  readonly title: string;
  readonly group: string;
  readonly anchor: string | undefined;
  readonly heading: string | undefined;
  readonly snippet: readonly SnippetPart[];
  readonly score: number;
}

/** Splits every source at its `##`/`###` headings so a hit can open the right section. */
export function buildSearchIndex(sources: readonly SearchSource[]): SearchIndex {
  const chunks: Chunk[] = [];
  for (const source of sources) {
    const titleLower = source.title.toLowerCase();
    const before = chunks.length;
    let anchor: string | undefined;
    let heading: string | undefined;
    let pending: Block[] = [];
    const flush = () => {
      const text = blocksText(pending).replace(/\s+/g, ' ').trim();
      if (text || heading) {
        chunks.push({
          source,
          titleLower,
          anchor,
          heading,
          text,
          lower: text.toLowerCase(),
          headingLower: (heading ?? '').toLowerCase(),
        });
      }
      pending = [];
    };
    for (const block of source.blocks) {
      if (block.t === 'heading' && block.level === 1) continue;
      if (block.t === 'heading' && block.level <= 3) {
        flush();
        anchor = block.id;
        heading = block.text;
        continue;
      }
      pending.push(block);
    }
    flush();
    if (chunks.length === before) {
      chunks.push({
        source,
        titleLower,
        anchor: undefined,
        heading: undefined,
        text: '',
        lower: '',
        headingLower: '',
      });
    }
  }
  return { size: sources.length, chunks };
}

export function queryTerms(query: string): string[] {
  const terms = query
    .toLowerCase()
    .split(/[\s,;]+/)
    .map((term) => term.replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}]+$/gu, ''))
    .filter(Boolean);
  return [...new Set(terms)];
}

function occurrences(haystack: string, needle: string, cap: number): number {
  let count = 0;
  let at = haystack.indexOf(needle);
  while (at !== -1 && count < cap) {
    count++;
    at = haystack.indexOf(needle, at + needle.length);
  }
  return count;
}

/** A window of `text` around the first term, with every term occurrence marked. */
export function snippetOf(text: string, terms: readonly string[], width = 180): SnippetPart[] {
  if (!text) return [];
  const lower = text.toLowerCase();
  let first = -1;
  for (const term of terms) {
    const at = lower.indexOf(term);
    if (at !== -1 && (first === -1 || at < first)) first = at;
  }
  let start = first === -1 ? 0 : Math.max(0, first - Math.floor(width / 3));
  if (start > 0) {
    const space = text.indexOf(' ', start);
    if (space !== -1 && space < (first === -1 ? start + 20 : first)) start = space + 1;
  }
  let end = Math.min(text.length, start + width);
  if (end < text.length) {
    const space = text.lastIndexOf(' ', end);
    if (space > start + width / 2) end = space;
  }
  const windowText = text.slice(start, end);
  const windowLower = windowText.toLowerCase();
  const ranges: [number, number][] = [];
  for (const term of terms) {
    let at = windowLower.indexOf(term);
    while (at !== -1) {
      ranges.push([at, at + term.length]);
      at = windowLower.indexOf(term, at + term.length);
    }
  }
  ranges.sort((a, b) => a[0] - b[0]);
  const merged: [number, number][] = [];
  for (const range of ranges) {
    const last = merged[merged.length - 1];
    if (last && range[0] <= last[1]) last[1] = Math.max(last[1], range[1]);
    else merged.push([range[0], range[1]]);
  }
  const parts: SnippetPart[] = [];
  if (start > 0) parts.push({ text: '…', mark: false });
  let cursor = 0;
  for (const [from, to] of merged) {
    if (from > cursor) parts.push({ text: windowText.slice(cursor, from), mark: false });
    parts.push({ text: windowText.slice(from, to), mark: true });
    cursor = to;
  }
  if (cursor < windowText.length) parts.push({ text: windowText.slice(cursor), mark: false });
  if (end < text.length) parts.push({ text: '…', mark: false });
  return parts;
}

/**
 * Every source whose title, section heading, or text holds all the query's
 * terms, best section first: a title match outweighs a heading match, which
 * outweighs body occurrences; the exact phrase earns a bonus.
 */
export function searchIndex(
  index: SearchIndex,
  query: string,
  options: {
    readonly limit?: number;
    readonly headingsOnly?: boolean;
    readonly exact?: boolean;
  } = {},
): SearchHit[] {
  const terms = queryTerms(query);
  if (!terms.length) return [];
  const phrase = terms.join(' ');
  const best = new Map<SearchSource, { chunk: Chunk; score: number }>();
  for (const chunk of index.chunks) {
    const title = chunk.titleLower;
    const body = options.headingsOnly ? '' : chunk.lower;
    if (options.exact && ![title, chunk.headingLower, body].some((value) => value.includes(phrase)))
      continue;
    let score = 0;
    let all = true;
    for (const term of terms) {
      const inTitle = title.includes(term);
      const inHeading = chunk.headingLower.includes(term);
      const inText = occurrences(body, term, 5);
      if (!inTitle && !inHeading && !inText) {
        all = false;
        break;
      }
      score += (inTitle ? 8 : 0) + (inHeading ? 4 : 0) + inText;
    }
    if (!all) continue;
    if (terms.length > 1) {
      if (title.includes(phrase)) score += 10;
      if (chunk.headingLower.includes(phrase)) score += 5;
      if (body.includes(phrase)) score += 3;
    }
    const current = best.get(chunk.source);
    if (!current || score > current.score) best.set(chunk.source, { chunk, score });
  }
  const hits = [...best.values()].map(({ chunk, score }): SearchHit => {
    const source = chunk.source;
    return {
      key: source.key,
      title: source.title,
      group: source.group,
      anchor: chunk.anchor,
      heading: chunk.heading,
      snippet: snippetOf(chunk.text, terms),
      score,
    };
  });
  hits.sort((a, b) => b.score - a.score || a.title.localeCompare(b.title));
  return options.limit ? hits.slice(0, options.limit) : hits;
}

export interface HitGroup {
  readonly group: string;
  readonly hits: readonly SearchHit[];
  /** Position of the group's first hit in the flattened order. */
  readonly offset: number;
}

/** Hits by section: sections in the order of their best hit, hits keeping their rank. */
export function groupHits(hits: readonly SearchHit[]): HitGroup[] {
  const groups = new Map<string, SearchHit[]>();
  for (const hit of hits) {
    const list = groups.get(hit.group);
    if (list) list.push(hit);
    else groups.set(hit.group, [hit]);
  }
  let offset = 0;
  return [...groups].map(([group, list]) => {
    const entry = { group, hits: list, offset };
    offset += list.length;
    return entry;
  });
}
