import { escapeRegExp } from '@linearbits/shared/escapeRegExp';
import type { LabelElement, LabelNodeShape } from '../types';

/**
 * Find and replace over literal design text: text element content and the
 * literal value of barcodes and QR codes. {tokens} are plain characters here,
 * never resolved against a product.
 */

export interface FindOptions {
  query: string;
  matchCase: boolean;
  wholeWord: boolean;
}

export type FindField = 'content' | 'literal';

export interface TextRange {
  start: number;
  end: number;
}

export interface FindHit {
  nodeId: string;
  elementId: string;
  element: LabelElement;
  field: FindField;
  text: string;
  ranges: TextRange[];
  /** Locked elements are listed but Replace leaves them unchanged. */
  locked: boolean;
}

interface DesignHits {
  nodeId: string;
  designName: string;
  hits: FindHit[];
  count: number;
}

export interface FindResult {
  designs: DesignHits[];
  /** Every match across the searched designs. */
  total: number;
  /** Elements holding at least one match. */
  elementCount: number;
  /** Matches inside locked elements, which Replace skips. */
  lockedMatches: number;
  /** Replaceable matches that overlap a {token}; replacing them changes the binding. */
  tokenMatches: number;
}

/** Which designs, and optionally which elements, a search or replace covers. */
export interface FindTarget {
  /** Undefined searches every design. */
  nodeIds?: readonly string[] | undefined;
  elementIds?: readonly string[] | undefined;
}

export const EMPTY_FIND_RESULT: FindResult = {
  designs: [],
  total: 0,
  elementCount: 0,
  lockedMatches: 0,
  tokenMatches: 0,
};

export { escapeRegExp };

// Letters, combining marks (Arabic harakat), digits, the underscore and the
// zero-width joiners all continue a word, so "عرض" is not a word in "العرض".
const WORD_CHAR = '[\\p{L}\\p{M}\\p{N}_\\u200c\\u200d]';
const WORD_CHAR_TEST = new RegExp(`^${WORD_CHAR}$`, 'u');

function isWordChar(char: string | undefined): boolean {
  return char !== undefined && WORD_CHAR_TEST.test(char);
}

/**
 * A global pattern for the query, or null when there is nothing to find.
 * Whole word only guards an edge that is itself a word character, so "50%"
 * still matches in "50%off" while "Sale" does not match in "Salez".
 */
export function findPattern(options: FindOptions): RegExp | null {
  if (options.query === '') return null;
  let source = escapeRegExp(options.query);
  if (options.wholeWord) {
    const chars = Array.from(options.query);
    if (isWordChar(chars[0])) source = `(?<!${WORD_CHAR})${source}`;
    if (isWordChar(chars[chars.length - 1])) source = `${source}(?!${WORD_CHAR})`;
  }
  try {
    return new RegExp(source, options.matchCase ? 'gu' : 'giu');
  } catch {
    return null;
  }
}

export function findRanges(text: string, options: FindOptions): TextRange[] {
  const pattern = findPattern(options);
  if (!pattern || text === '') return [];
  const ranges: TextRange[] = [];
  for (const match of text.matchAll(pattern)) {
    const start = match.index ?? 0;
    ranges.push({ start, end: start + match[0].length });
  }
  return ranges;
}

/** Every match replaced with the replacement written literally ($& stays $&). */
export function replaceInText(
  text: string,
  options: FindOptions,
  replacement: string,
): { text: string; count: number } {
  const pattern = findPattern(options);
  if (!pattern || text === '') return { text, count: 0 };
  let count = 0;
  const next = text.replace(pattern, () => {
    count += 1;
    return replacement;
  });
  return { text: next, count };
}

// The binding syntax from lib/bindings.ts: {token}, {variable_1} or
// {token|modifier|modifier:argument}.
const TOKEN_SPAN = /\{[A-Za-z][A-Za-z0-9_]*(?:\|[^|{}\n]*)*\}/g;

function tokenRanges(text: string): TextRange[] {
  return Array.from(text.matchAll(TOKEN_SPAN), (match) => ({
    start: match.index ?? 0,
    end: (match.index ?? 0) + match[0].length,
  }));
}

function overlapsAny(range: TextRange, others: readonly TextRange[]): boolean {
  return others.some((other) => range.start < other.end && other.start < range.end);
}

/** The searchable literal of an element, or null when it holds none. */
export function searchableText(element: LabelElement): { field: FindField; text: string } | null {
  if (element.type === 'text') return { field: 'content', text: element.content };
  if ((element.type === 'barcode' || element.type === 'qrcode') && element.source === 'literal')
    return { field: 'literal', text: element.literal ?? '' };
  return null;
}

function inTarget(ids: readonly string[] | undefined, id: string): boolean {
  return ids === undefined || ids.includes(id);
}

function designName(node: LabelNodeShape): string {
  return node.data.name.trim() || 'Untitled design';
}

export function findInNodes(
  nodes: readonly LabelNodeShape[],
  options: FindOptions,
  target: FindTarget = {},
): FindResult {
  if (findPattern(options) === null) return EMPTY_FIND_RESULT;
  const designs: DesignHits[] = [];
  let total = 0;
  let elementCount = 0;
  let lockedMatches = 0;
  let tokenMatches = 0;
  for (const node of nodes) {
    if (!inTarget(target.nodeIds, node.id)) continue;
    const hits: FindHit[] = [];
    let count = 0;
    for (const element of node.data.elements) {
      if (!inTarget(target.elementIds, element.id)) continue;
      const searchable = searchableText(element);
      if (!searchable) continue;
      const ranges = findRanges(searchable.text, options);
      if (ranges.length === 0) continue;
      const locked = element.locked === true;
      if (locked) {
        lockedMatches += ranges.length;
      } else {
        const tokens = tokenRanges(searchable.text);
        tokenMatches += ranges.filter((range) => overlapsAny(range, tokens)).length;
      }
      hits.push({
        nodeId: node.id,
        elementId: element.id,
        element,
        field: searchable.field,
        text: searchable.text,
        ranges,
        locked,
      });
      count += ranges.length;
    }
    if (hits.length === 0) continue;
    designs.push({
      nodeId: node.id,
      designName: designName(node),
      hits,
      count,
    });
    total += count;
    elementCount += hits.length;
  }
  return { designs, total, elementCount, lockedMatches, tokenMatches };
}

/** The element with its matches replaced, or the same object when none match. */
export function replaceInElement(
  element: LabelElement,
  options: FindOptions,
  replacement: string,
): { element: LabelElement; count: number } {
  const searchable = searchableText(element);
  if (!searchable) return { element, count: 0 };
  const { text, count } = replaceInText(searchable.text, options, replacement);
  if (count === 0 || text === searchable.text) return { element, count: 0 };
  return {
    element: { ...element, [searchable.field]: text } as LabelElement,
    count,
  };
}

/**
 * Replaces across the target, skipping locked elements as the bulk style
 * edits do. Untouched designs and elements keep their identity; `replaced`
 * counts matches that were rewritten.
 */
export function replaceInNodes(
  nodes: readonly LabelNodeShape[],
  options: FindOptions,
  replacement: string,
  target: FindTarget = {},
): { nodes: LabelNodeShape[]; replaced: number; elements: number } {
  let replaced = 0;
  let elements = 0;
  const next = nodes.map((node) => {
    if (!inTarget(target.nodeIds, node.id)) return node;
    let changed = false;
    const nextElements = node.data.elements.map((element) => {
      if (!inTarget(target.elementIds, element.id) || element.locked === true) return element;
      const result = replaceInElement(element, options, replacement);
      if (result.element === element) return element;
      changed = true;
      replaced += result.count;
      elements += 1;
      return result.element;
    });
    return changed ? { ...node, data: { ...node.data, elements: nextElements } } : node;
  });
  return { nodes: next, replaced, elements };
}
