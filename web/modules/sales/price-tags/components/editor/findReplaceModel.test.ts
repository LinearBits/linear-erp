import { describe, expect, it } from 'vitest';
import { EMPTY_FIND_RESULT, type FindResult } from '../../lib/findReplace';
import type { LabelNodeShape } from '../../lib/types';
import {
  countMatches,
  currentDesignId,
  effectiveScope,
  FIND_TOGGLE_SHORTCUTS,
  findToggleFor,
  goToDestination,
  isFindShortcut,
  matchSummary,
  noMatchCopy,
  replaceableDesigns,
  replaceableMatches,
  replaceSummary,
  scopeTarget,
  snippetParts,
  tokenNote,
} from './findReplaceModel';

function node(id: string, selected = false): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    selected,
    data: {
      name: id,
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [],
    },
  };
}

function result(total: number, elementCount: number, designs: number): FindResult {
  return {
    ...EMPTY_FIND_RESULT,
    total,
    elementCount,
    designs: Array.from({ length: designs }, (_, index) => ({
      nodeId: `n${index}`,
      designName: `Design ${index}`,
      hits: [],
      count: 1,
    })),
  };
}

const KEY = {
  key: 'f',
  code: 'KeyF',
  metaKey: false,
  ctrlKey: false,
  shiftKey: false,
  altKey: false,
};

describe('current design and scope', () => {
  it('prefers the edited design, then a single selected design', () => {
    const nodes = [node('a', true), node('b')];
    expect(currentDesignId({ editingLabelId: 'b', nodes })).toBe('b');
    expect(currentDesignId({ editingLabelId: 'gone', nodes })).toBe('a');
    expect(currentDesignId({ editingLabelId: null, nodes })).toBe('a');
    expect(
      currentDesignId({
        editingLabelId: null,
        nodes: [node('a', true), node('b', true)],
      }),
    ).toBeNull();
    expect(currentDesignId({ editingLabelId: null, nodes: [] })).toBeNull();
  });

  it('falls back to every design when there is no current one', () => {
    expect(effectiveScope('design', 'a')).toBe('design');
    expect(effectiveScope('design', null)).toBe('project');
    expect(effectiveScope('project', 'a')).toBe('project');
    expect(scopeTarget('design', 'a')).toEqual({ nodeIds: ['a'] });
    expect(scopeTarget('design', null)).toEqual({ nodeIds: [] });
    expect(scopeTarget('project', 'a')).toEqual({});
  });
});

describe('copy', () => {
  it('summarises live counts', () => {
    expect(countMatches(1)).toBe('1 match');
    expect(countMatches(3)).toBe('3 matches');
    expect(matchSummary(EMPTY_FIND_RESULT, 'project')).toBe('No matches');
    expect(matchSummary(result(1, 1, 1), 'design')).toBe('1 match in 1 element');
    expect(matchSummary(result(5, 3, 2), 'project')).toBe(
      '5 matches in 3 elements across 2 designs',
    );
    expect(matchSummary(result(5, 3, 1), 'project')).toBe('5 matches in 3 elements');
  });

  it('says which matches Replace skips in locked elements', () => {
    const withLocked = (lockedMatches: number) => ({
      ...result(3, 2, 2),
      lockedMatches,
      designs: [
        {
          nodeId: 'a',
          designName: 'A',
          count: 2,
          hits: [{ locked: true }, { locked: false }],
        },
        { nodeId: 'b', designName: 'B', count: 1, hits: [{ locked: true }] },
      ],
    });
    const some = withLocked(1) as unknown as FindResult;
    expect(matchSummary(some, 'project')).toBe(
      '3 matches in 2 elements across 2 designs. 1 is in a locked element, so Replace skips it.',
    );
    expect(replaceableMatches(some)).toBe(2);
    expect(replaceableDesigns(some)).toBe(1);
    expect(matchSummary(withLocked(2) as unknown as FindResult, 'project')).toContain(
      '2 are in locked elements, so Replace skips them.',
    );
    const all = {
      ...result(2, 1, 1),
      lockedMatches: 2,
    } as FindResult;
    expect(matchSummary(all, 'design')).toBe(
      '2 matches in 1 element. All are in locked elements, so Replace skips them.',
    );
    expect(replaceableMatches(all)).toBe(0);
    expect(matchSummary({ ...result(1, 1, 1), lockedMatches: 1 }, 'design')).toBe(
      '1 match in 1 element. It is in a locked element, so Replace skips it.',
    );
  });

  it('reports replacements and token matches', () => {
    expect(replaceSummary(0, 0)).toBe('Nothing to replace');
    expect(replaceSummary(1, 1)).toBe('Replaced 1 match.');
    expect(replaceSummary(7, 3)).toBe('Replaced 7 matches across 3 designs.');
    expect(tokenNote(0)).toBeNull();
    expect(tokenNote(1)).toContain('1 match is inside a {token}');
    expect(tokenNote(2)).toContain('2 matches are inside {tokens}');
  });
});

describe('noMatchCopy', () => {
  const base = {
    query: 'eid',
    scope: 'project' as const,
    matchCase: false,
    wholeWord: false,
    replaced: false,
    designCount: 4,
  };

  it('suggests the change most likely to find something', () => {
    expect(noMatchCopy(base)).toEqual({
      title: 'No matches for “eid”',
      detail:
        'Check the spelling. Text, barcode and QR content is searched as written, so product values behind {tokens} never match.',
    });
    expect(noMatchCopy({ ...base, scope: 'design' }).detail).toBe('Try searching All designs.');
    expect(noMatchCopy({ ...base, matchCase: true }).detail).toBe('Try turning off match case.');
    expect(noMatchCopy({ ...base, matchCase: true, wholeWord: true }).detail).toBe(
      'Try turning off match case and whole word.',
    );
  });

  it('never sends a one-design project to All designs', () => {
    const alone = { ...base, scope: 'design' as const, designCount: 1 };
    expect(noMatchCopy(alone).detail).toBe(noMatchCopy(base).detail);
    expect(noMatchCopy(alone).detail).not.toContain('All designs');
  });

  it('confirms a replacement that cleared every match', () => {
    expect(noMatchCopy({ ...base, replaced: true }).title).toBe('Every match was replaced');
  });
});

describe('snippetParts', () => {
  it('highlights matches and collapses whitespace', () => {
    expect(snippetParts('Big\n\nSale today', [{ start: 5, end: 9 }])).toEqual([
      { text: 'Big ', match: false },
      { text: 'Sale', match: true },
      { text: ' today', match: false },
    ]);
  });

  it('trims long context around and between matches', () => {
    const text = `${'a'.repeat(40)}X${'b'.repeat(60)}Y${'c'.repeat(40)}`;
    const parts = snippetParts(
      text,
      [
        { start: 40, end: 41 },
        { start: 101, end: 102 },
      ],
      10,
    );
    expect(parts).toEqual([
      { text: `…${'a'.repeat(10)}`, match: false },
      { text: 'X', match: true },
      { text: `${'b'.repeat(10)}…${'b'.repeat(10)}`, match: false },
      { text: 'Y', match: true },
      { text: `${'c'.repeat(10)}…`, match: false },
    ]);
  });

  it('shows the whole text without matches', () => {
    expect(snippetParts('عرض  خاص', [])).toEqual([{ text: 'عرض خاص', match: false }]);
  });
});

describe('findToggleFor', () => {
  const toggle = (patch: Partial<typeof KEY>, platform: 'mac' | 'other') =>
    findToggleFor({ ...KEY, ...patch }, platform);

  it('uses Cmd+Option on a Mac, where Option+C and Option+W type characters', () => {
    expect(toggle({ code: 'KeyC', altKey: true }, 'mac')).toBeNull();
    expect(toggle({ code: 'KeyW', altKey: true }, 'mac')).toBeNull();
    expect(toggle({ code: 'KeyC', altKey: true, metaKey: true }, 'mac')).toBe('matchCase');
    expect(toggle({ code: 'KeyW', altKey: true, metaKey: true }, 'mac')).toBe('wholeWord');
    expect(FIND_TOGGLE_SHORTCUTS.mac).toEqual({
      matchCase: 'mod+alt+c',
      wholeWord: 'mod+alt+w',
    });
  });

  it('uses Alt elsewhere and ignores AltGr and extra modifiers', () => {
    expect(toggle({ code: 'KeyC', altKey: true }, 'other')).toBe('matchCase');
    expect(toggle({ code: 'KeyW', altKey: true }, 'other')).toBe('wholeWord');
    expect(toggle({ code: 'KeyC', altKey: true, ctrlKey: true }, 'other')).toBeNull();
    expect(toggle({ code: 'KeyC', altKey: true, metaKey: true }, 'other')).toBeNull();
    expect(toggle({ code: 'KeyW', altKey: true, shiftKey: true }, 'other')).toBeNull();
    expect(toggle({ code: 'KeyF', altKey: true }, 'other')).toBeNull();
    expect(toggle({ code: 'KeyC' }, 'other')).toBeNull();
    expect(FIND_TOGGLE_SHORTCUTS.other).toEqual({
      matchCase: 'alt+c',
      wholeWord: 'alt+w',
    });
  });
});

describe('isFindShortcut', () => {
  it('accepts Cmd or Ctrl with Shift and F', () => {
    expect(isFindShortcut({ ...KEY, metaKey: true, shiftKey: true })).toBe(true);
    expect(isFindShortcut({ ...KEY, key: 'F', ctrlKey: true, shiftKey: true })).toBe(true);
    expect(isFindShortcut({ ...KEY, key: 'ب', metaKey: true, shiftKey: true })).toBe(true);
  });

  it('follows the letter a Latin layout types, not the physical F key', () => {
    // Dvorak types U on the F key and F on the Y key.
    expect(
      isFindShortcut({
        ...KEY,
        key: 'U',
        code: 'KeyF',
        metaKey: true,
        shiftKey: true,
      }),
    ).toBe(false);
    expect(
      isFindShortcut({
        ...KEY,
        key: 'F',
        code: 'KeyY',
        metaKey: true,
        shiftKey: true,
      }),
    ).toBe(true);
  });

  it('leaves focus mode, browser find and other combos alone', () => {
    expect(isFindShortcut(KEY)).toBe(false);
    expect(isFindShortcut({ ...KEY, metaKey: true })).toBe(false);
    expect(isFindShortcut({ ...KEY, shiftKey: true })).toBe(false);
    expect(isFindShortcut({ ...KEY, metaKey: true, shiftKey: true, altKey: true })).toBe(false);
    expect(
      isFindShortcut({
        ...KEY,
        key: 'h',
        code: 'KeyH',
        metaKey: true,
        shiftKey: true,
      }),
    ).toBe(false);
  });
});

describe('goToDestination', () => {
  const design = {
    id: 'd1',
    data: {
      elements: [
        { id: 'shown' },
        { id: 'hidden', hidden: true },
        { id: 'unhidden', hidden: false },
      ],
    },
  };

  it('shows visible matches on the canvas', () => {
    expect(goToDestination([design], 'd1', 'shown')).toBe('canvas');
    expect(goToDestination([design], 'd1', 'unhidden')).toBe('canvas');
  });

  it('sends hidden matches to the Layers list, which still lists them', () => {
    expect(goToDestination([design], 'd1', 'hidden')).toBe('layers');
  });

  it('goes nowhere for a match that no longer exists', () => {
    expect(goToDestination([design], 'd1', 'gone')).toBeNull();
    expect(goToDestination([design], 'd2', 'shown')).toBeNull();
  });
});
