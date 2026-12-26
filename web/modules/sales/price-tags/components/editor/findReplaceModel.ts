import type { FindResult, FindTarget, TextRange } from '../../lib/findReplace';
import type { LabelNodeShape } from '../../lib/types';
import { commandLetter, pluralize } from './editorChrome';
import type { ShortcutPlatform } from './editorChrome';

export type FindScope = 'design' | 'project';

export function countMatches(count: number): string {
  return `${count} ${count === 1 ? 'match' : 'matches'}`;
}

/** The design being edited, else the one selected design, else none. */
export function currentDesignId(state: {
  editingLabelId: string | null;
  nodes: readonly LabelNodeShape[];
}): string | null {
  if (state.editingLabelId !== null && state.nodes.some((node) => node.id === state.editingLabelId))
    return state.editingLabelId;
  const selected = state.nodes.filter((node) => node.selected);
  return selected.length === 1 ? selected[0]!.id : null;
}

export function effectiveScope(requested: FindScope, designId: string | null): FindScope {
  return requested === 'design' && designId === null ? 'project' : requested;
}

export function scopeTarget(scope: FindScope, designId: string | null): FindTarget {
  if (scope === 'project') return {};
  return { nodeIds: designId === null ? [] : [designId] };
}

export function matchSummary(result: FindResult, scope: FindScope): string {
  if (result.total === 0) return 'No matches';
  const matches = countMatches(result.total);
  const elements = pluralize(result.elementCount, 'element');
  const found =
    scope === 'design' || result.designs.length <= 1
      ? `${matches} in ${elements}`
      : `${matches} in ${elements} across ${pluralize(result.designs.length, 'design')}`;
  const locked = result.lockedMatches;
  if (locked === 0) return found;
  const where =
    locked === 1
      ? 'in a locked element, so Replace skips it.'
      : 'in locked elements, so Replace skips them.';
  if (locked === result.total) return `${found}. ${locked === 1 ? 'It is' : 'All are'} ${where}`;
  return `${found}. ${locked === 1 ? '1 is' : `${locked} are`} ${where}`;
}

/** Matches Replace would rewrite: every match outside locked elements. */
export function replaceableMatches(result: FindResult): number {
  return result.total - result.lockedMatches;
}

/** Designs holding at least one match Replace would rewrite. */
export function replaceableDesigns(result: FindResult): number {
  return result.designs.filter((design) => design.hits.some((hit) => !hit.locked)).length;
}

export function replaceSummary(replaced: number, designs: number): string {
  if (replaced === 0) return 'Nothing to replace';
  const where = designs > 1 ? ` across ${pluralize(designs, 'design')}` : '';
  return `Replaced ${countMatches(replaced)}${where}.`;
}

export function tokenNote(tokenMatches: number): string | null {
  if (tokenMatches === 0) return null;
  return tokenMatches === 1
    ? '1 match is inside a {token}. Replacing it changes what the design shows.'
    : `${tokenMatches} matches are inside {tokens}. Replacing them changes what the designs show.`;
}

export function noMatchCopy(state: {
  query: string;
  scope: FindScope;
  matchCase: boolean;
  wholeWord: boolean;
  /** A replacement just removed the last matches. */
  replaced: boolean;
  /** Designs in the project: with one, All designs searches the same text. */
  designCount: number;
}): { title: string; detail: string } {
  if (state.replaced)
    return {
      title: 'Every match was replaced',
      detail: 'Use Undo to bring the previous text back.',
    };
  const title = `No matches for “${state.query}”`;
  const options = [
    state.matchCase ? 'match case' : null,
    state.wholeWord ? 'whole word' : null,
  ].filter(Boolean);
  if (options.length > 0) return { title, detail: `Try turning off ${options.join(' and ')}.` };
  if (state.scope === 'design' && state.designCount > 1)
    return { title, detail: 'Try searching All designs.' };
  return {
    title,
    detail:
      'Check the spelling. Text, barcode and QR content is searched as written, so product values behind {tokens} never match.',
  };
}

export interface SnippetPart {
  text: string;
  match: boolean;
}

/**
 * A one-line excerpt around the matches: whitespace runs collapse to a space,
 * long stretches between or around matches shrink to an ellipsis.
 */
export function snippetParts(
  text: string,
  ranges: readonly TextRange[],
  context = 24,
): SnippetPart[] {
  const flat = (value: string) => value.replace(/\s+/g, ' ');
  if (ranges.length === 0) return [{ text: flat(text), match: false }];
  const parts: SnippetPart[] = [];
  let cursor = 0;
  ranges.forEach((range, index) => {
    const gap = text.slice(cursor, range.start);
    if (index === 0) {
      parts.push({
        text: gap.length > context ? `…${flat(gap.slice(-context))}` : flat(gap),
        match: false,
      });
    } else if (gap.length > context * 2) {
      parts.push({
        text: `${flat(gap.slice(0, context))}…${flat(gap.slice(-context))}`,
        match: false,
      });
    } else {
      parts.push({ text: flat(gap), match: false });
    }
    parts.push({ text: flat(text.slice(range.start, range.end)), match: true });
    cursor = range.end;
  });
  const tail = text.slice(cursor);
  parts.push({
    text: tail.length > context ? `${flat(tail.slice(0, context))}…` : flat(tail),
    match: false,
  });
  return parts.filter((part) => part.text !== '');
}

type ShortcutEvent = Pick<
  KeyboardEvent,
  'key' | 'code' | 'metaKey' | 'ctrlKey' | 'shiftKey' | 'altKey'
>;

/**
 * Cmd/Ctrl+Shift+F. Non-Latin layouts use the key's physical position; a Latin
 * layout that types another letter there (Dvorak) keeps its own F.
 */
export function isFindShortcut(event: ShortcutEvent): boolean {
  return (
    (event.metaKey || event.ctrlKey) &&
    event.shiftKey &&
    !event.altKey &&
    commandLetter(event) === 'f'
  );
}

export type FindToggle = 'matchCase' | 'wholeWord';

/** Option+C and Option+W type ç and ∑ on a Mac, so the toggles add Cmd there. */
export const FIND_TOGGLE_SHORTCUTS: Record<ShortcutPlatform, Record<FindToggle, string>> = {
  mac: { matchCase: 'mod+alt+c', wholeWord: 'mod+alt+w' },
  other: { matchCase: 'alt+c', wholeWord: 'alt+w' },
};

export function findToggleFor(event: ShortcutEvent, platform: ShortcutPlatform): FindToggle | null {
  if (!event.altKey || event.shiftKey || event.ctrlKey || event.metaKey !== (platform === 'mac'))
    return null;
  if (event.code === 'KeyC') return 'matchCase';
  if (event.code === 'KeyW') return 'wholeWord';
  return null;
}

/** Rows rendered at once; the summary still counts every match. */
export const RESULT_ROW_LIMIT = 200;

/**
 * Where Go to can show a match: its hit box on the canvas, or its row in the
 * Layers list when the element is hidden and the canvas draws no hit box.
 */
export function goToDestination(
  nodes: ReadonlyArray<{
    id: string;
    data: { elements: ReadonlyArray<{ id: string; hidden?: boolean | undefined }> };
  }>,
  nodeId: string,
  elementId: string,
): 'canvas' | 'layers' | null {
  const element = nodes
    .find((node) => node.id === nodeId)
    ?.data.elements.find((entry) => entry.id === elementId);
  if (!element) return null;
  return element.hidden ? 'layers' : 'canvas';
}
