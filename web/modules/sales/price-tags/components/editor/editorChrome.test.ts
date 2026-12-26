import { describe, expect, it } from 'vitest';
import { readStudioCss } from '../../test/studioCss';
import {
  activeDesignId,
  ariaKeyShortcut,
  clampTooltipLeft,
  formatShortcut,
  isPrintShortcut,
  parseEditorDeepLink,
  pluralize,
  rankCommands,
  saveStatusCopy,
  sortChecksBySeverity,
  stripEditorDeepLink,
  summarizeChecks,
} from './editorChrome';

describe('formatShortcut', () => {
  it('uses symbols in modifier order on macOS', () => {
    expect(formatShortcut('mod+z', 'mac')).toBe('⌘Z');
    expect(formatShortcut('mod+shift+z', 'mac')).toBe('⇧⌘Z');
    expect(formatShortcut('shift+mod+h', 'mac')).toBe('⇧⌘H');
    expect(formatShortcut('mod+[', 'mac')).toBe('⌘[');
    expect(formatShortcut('del', 'mac')).toBe('⌫');
  });

  it('spells modifiers out elsewhere', () => {
    expect(formatShortcut('mod+z', 'other')).toBe('Ctrl+Z');
    expect(formatShortcut('mod+shift+z', 'other')).toBe('Ctrl+Shift+Z');
    expect(formatShortcut('del', 'other')).toBe('Del');
  });

  it('keeps bare keys and named keys readable', () => {
    expect(formatShortcut('?', 'mac')).toBe('?');
    expect(formatShortcut('f', 'other')).toBe('F');
    expect(formatShortcut('esc', 'mac')).toBe('Esc');
    expect(formatShortcut('shift+arrows', 'mac')).toBe('⇧↑↓←→');
    expect(formatShortcut('shift+arrows', 'other')).toBe('Shift+↑↓←→');
    expect(formatShortcut('plus', 'mac')).toBe('+');
    expect(formatShortcut('minus', 'other')).toBe('−');
  });

  it('spells out pointer drags with their modifiers', () => {
    expect(formatShortcut('alt+drag', 'mac')).toBe('⌥Drag');
    expect(formatShortcut('mod+drag', 'mac')).toBe('⌘Drag');
    expect(formatShortcut('alt+drag', 'other')).toBe('Alt+Drag');
    expect(formatShortcut('mod+drag', 'other')).toBe('Ctrl+Drag');
  });

  it('formats the layer navigation combos', () => {
    expect(formatShortcut('shift+tab', 'mac')).toBe('⇧Tab');
    expect(formatShortcut('tab', 'other')).toBe('Tab');
    expect(formatShortcut('f2', 'mac')).toBe('F2');
    expect(formatShortcut('alt+up', 'mac')).toBe('⌥↑');
    expect(formatShortcut('alt+down', 'other')).toBe('Alt+↓');
    expect(ariaKeyShortcut('shift+tab', 'other')).toBe('Shift+Tab');
    expect(ariaKeyShortcut('alt+up', 'mac')).toBe('Alt+ArrowUp');
  });

  it('does not repeat Ctrl when ctrl and mod collapse on non-mac', () => {
    expect(formatShortcut('ctrl+mod+k', 'other')).toBe('Ctrl+K');
  });

  it('formats the inspector button combos', () => {
    expect(formatShortcut('mod+shift+h', 'mac')).toBe('⇧⌘H');
    expect(formatShortcut('mod+]', 'mac')).toBe('⌘]');
    expect(formatShortcut('delete', 'mac')).toBe('⌫');
    expect(formatShortcut('mod+shift+h', 'other')).toBe('Ctrl+Shift+H');
    expect(formatShortcut('mod+d', 'other')).toBe('Ctrl+D');
    expect(formatShortcut('delete', 'other')).toBe('Del');
  });
});

describe('ariaKeyShortcut', () => {
  it('maps mod to Meta on mac and Control elsewhere', () => {
    expect(ariaKeyShortcut('mod+shift+z', 'mac')).toBe('Meta+Shift+Z');
    expect(ariaKeyShortcut('mod+k', 'other')).toBe('Control+K');
    expect(ariaKeyShortcut('esc', 'mac')).toBe('Escape');
    expect(ariaKeyShortcut('f', 'mac')).toBe('F');
  });

  it('names the inspector button combos', () => {
    expect(ariaKeyShortcut('mod+shift+h', 'mac')).toBe('Meta+Shift+H');
    expect(ariaKeyShortcut('mod+d', 'other')).toBe('Control+D');
    expect(ariaKeyShortcut('delete', 'mac')).toBe('Delete');
  });
});

describe('editor deep links', () => {
  it('recognises only import and export', () => {
    expect(parseEditorDeepLink('?open=import')).toBe('import');
    expect(parseEditorDeepLink('?open=export&x=1')).toBe('export');
    expect(parseEditorDeepLink('?open=brand')).toBe('brand');
    expect(parseEditorDeepLink('?open=settings')).toBeNull();
    expect(parseEditorDeepLink('')).toBeNull();
    expect(parseEditorDeepLink('?filter=grocery')).toBeNull();
  });

  it('strips open while keeping other params', () => {
    expect(stripEditorDeepLink('?open=import')).toBe('');
    expect(stripEditorDeepLink('?open=export&x=1&y=two')).toBe('?x=1&y=two');
    expect(stripEditorDeepLink('?x=1')).toBe('?x=1');
    expect(stripEditorDeepLink('?open=brand&x=1')).toBe('?x=1');
    expect(stripEditorDeepLink('')).toBe('');
  });
});

describe('clampTooltipLeft', () => {
  it('centres when there is room', () => {
    expect(clampTooltipLeft(500, 100, 1000)).toBe(450);
  });

  it('clamps to both viewport edges', () => {
    expect(clampTooltipLeft(20, 100, 1000)).toBe(8);
    expect(clampTooltipLeft(990, 100, 1000)).toBe(892);
    expect(clampTooltipLeft(990, 100, 1000, 12)).toBe(888);
  });

  it('pins to the margin when the tooltip is wider than the viewport', () => {
    expect(clampTooltipLeft(100, 500, 300)).toBe(8);
  });
});

describe('saveStatusCopy', () => {
  it('describes each state', () => {
    expect(saveStatusCopy('saving', null).label).toBe('Saving…');
    expect(saveStatusCopy('failed', '2:30 PM').label).toBe('Not saved');
    expect(saveStatusCopy('failed', null).detail).toMatch(/storage/);
    expect(saveStatusCopy('saved', null)).toEqual({
      label: 'Saved',
      detail: 'All changes are saved in this browser',
    });
    expect(saveStatusCopy('saved', '2:30 PM').detail).toBe(
      'All changes saved in this browser at 2:30 PM',
    );
  });

  it('never calls a paused tab saved, and says how to resume', () => {
    const paused = saveStatusCopy('paused', '2:30 PM');
    expect(paused.label).toBe('Saving paused');
    expect(paused.detail).not.toMatch(/saved in this browser/);
    expect(paused.detail).toMatch(/another tab, so changes made here are not saved/);
    expect(paused.detail).toMatch(/Reload or Keep mine/);
  });
});

describe('rankCommands', () => {
  const commands = [
    { id: 'a', label: 'Open print sheet', detail: 'Preview', keywords: '' },
    { id: 'b', label: 'Export campaign', detail: 'PDF', keywords: 'print' },
    { id: 'c', label: 'Print labels', detail: '', keywords: '' },
    { id: 'd', label: 'Blueprint', detail: '', keywords: '' },
  ];

  it('returns everything in order for an empty query', () => {
    expect(rankCommands(commands, '  ').map((c) => c.id)).toEqual(['a', 'b', 'c', 'd']);
  });

  it('ranks label prefix, then label word, then substring, then detail', () => {
    expect(rankCommands(commands, 'print').map((c) => c.id)).toEqual(['c', 'a', 'd', 'b']);
  });

  it('requires every word to match', () => {
    expect(rankCommands(commands, 'export pdf').map((c) => c.id)).toEqual(['b']);
    expect(rankCommands(commands, 'export svg')).toEqual([]);
  });
});

describe('preflight helpers', () => {
  const checks = [
    { id: '1', status: 'pass' as const },
    { id: '2', status: 'warning' as const },
    { id: '3', status: 'error' as const },
    { id: '4', status: 'pass' as const },
    { id: '5', status: 'error' as const },
  ];

  it('counts statuses', () => {
    expect(summarizeChecks(checks)).toEqual({ pass: 2, warning: 1, error: 2 });
    expect(summarizeChecks([])).toEqual({ pass: 0, warning: 0, error: 0 });
  });

  it('orders errors first and keeps order within a status', () => {
    expect(sortChecksBySeverity(checks).map((c) => c.id)).toEqual(['3', '5', '2', '1', '4']);
  });

  it('pluralizes simple nouns', () => {
    expect(pluralize(1, 'warning')).toBe('1 warning');
    expect(pluralize(0, 'error')).toBe('0 errors');
  });
});

describe('isPrintShortcut', () => {
  const key = (init: Partial<KeyboardEvent>) => ({
    key: 'p',
    code: 'KeyP',
    metaKey: false,
    ctrlKey: false,
    altKey: false,
    shiftKey: false,
    ...init,
  });

  it("matches the platform's print chord", () => {
    expect(isPrintShortcut(key({ metaKey: true }), 'mac')).toBe(true);
    expect(isPrintShortcut(key({ key: 'P', metaKey: true }), 'mac')).toBe(true);
    expect(isPrintShortcut(key({ ctrlKey: true }), 'other')).toBe(true);
  });

  it('leaves other chords to the browser and text fields', () => {
    expect(isPrintShortcut(key({ ctrlKey: true }), 'mac')).toBe(false);
    expect(isPrintShortcut(key({ metaKey: true }), 'other')).toBe(false);
    expect(isPrintShortcut(key({ metaKey: true, shiftKey: true }), 'mac')).toBe(false);
    expect(isPrintShortcut(key({ ctrlKey: true, altKey: true }), 'other')).toBe(false);
    expect(isPrintShortcut(key({ key: 'o', metaKey: true }), 'mac')).toBe(false);
    expect(isPrintShortcut(key({}), 'mac')).toBe(false);
  });

  it('finds P by its key on layouts that type another script', () => {
    // The P key types ح on Arabic layouts and з on Russian ones.
    expect(isPrintShortcut(key({ key: 'ح', metaKey: true }), 'mac')).toBe(true);
    expect(isPrintShortcut(key({ key: 'ح', ctrlKey: true }), 'other')).toBe(true);
    expect(isPrintShortcut(key({ key: 'з', ctrlKey: true }), 'other')).toBe(true);
    expect(isPrintShortcut(key({ key: 'ح', ctrlKey: true }), 'mac')).toBe(false);
    expect(isPrintShortcut(key({ key: 'ح', metaKey: true, shiftKey: true }), 'mac')).toBe(false);
  });

  it('keeps the letter a Latin layout types', () => {
    // Dvorak prints L on the P key and P on the R key.
    expect(isPrintShortcut(key({ key: 'l', ctrlKey: true }), 'other')).toBe(false);
    expect(isPrintShortcut(key({ key: 'p', code: 'KeyR', ctrlKey: true }), 'other')).toBe(true);
    // Option+P types π on a Mac; that press is not ⌘P.
    expect(isPrintShortcut(key({ key: 'π', metaKey: true, altKey: true }), 'mac')).toBe(false);
  });
});

describe('activeDesignId', () => {
  const nodes = [{ id: 'a', selected: false }, { id: 'b', selected: true }, { id: 'c' }];

  it('prefers the design being edited', () => {
    expect(activeDesignId('c', nodes)).toBe('c');
  });

  it('falls back to the only selected design', () => {
    expect(activeDesignId(null, nodes)).toBe('b');
    expect(activeDesignId('gone', nodes)).toBe('b');
  });

  it('has no target when nothing or several designs are selected', () => {
    expect(activeDesignId(null, [{ id: 'a' }])).toBeNull();
    expect(
      activeDesignId(null, [
        { id: 'a', selected: true },
        { id: 'b', selected: true },
      ]),
    ).toBeNull();
  });
});

describe('toolbar responsive rules', () => {
  /** Every `@media` block in the editor stylesheet, with its condition. */
  const blocks = [
    ...readStudioCss('src/modules/sales/price-tags/styles/styles.css').matchAll(
      /@media ([^{]+){((?:[^{}]|{[^{}]*})*)}/g,
    ),
  ].map(([, condition, body]) => ({
    condition: condition!.trim(),
    body,
    min: Number(condition!.match(/min-width:\s*(\d+)px/)?.[1] ?? 0),
    max: Number(condition!.match(/max-width:\s*(\d+)px/)?.[1] ?? Infinity),
  }));

  const hides = (selector: string) =>
    blocks.filter(({ body }) =>
      new RegExp(`\\${selector}[^{}]*{[^{}]*display:\\s*none`).test(body!),
    );

  // Preflight and focus mode have no other toolbar entry point, so a laptop
  // or tablet window must not drop them — only the phone layout may.
  it.each(['.toolbar__button--preflight', '.toolbar__button--focus'])(
    'keeps %s on screen down to the phone layout',
    (selector) => {
      const hidden = hides(selector);
      expect(hidden.length).toBeGreaterThan(0);
      for (const block of hidden) expect(block.max, block.condition).toBe(600);
    },
  );

  it('drops the failed and paused labels together, and on touch rows up to 1380px', () => {
    const hidesLabel = (state: string) =>
      new RegExp(
        `\\[data-state="${state}"\\]\\s*\\.toolbar__save-label[^{}]*{[^{}]*display:\\s*none`,
      );
    const failed = blocks.filter(({ body }) => hidesLabel('failed').test(body!));
    const paused = blocks.filter(({ body }) => hidesLabel('paused').test(body!));
    expect(failed.map(({ condition }) => condition)).toEqual([
      '(max-width: 1100px), (pointer: coarse) and (max-width: 1380px)',
    ]);
    expect(paused).toEqual(failed);
  });

  it("makes the brand's parts row items wherever the toolbar is one row", () => {
    const contents = blocks.filter(({ body }) =>
      /\.toolbar__group--brand\s*{[^{}]*display:\s*contents/.test(body!),
    );
    expect(contents.map(({ condition }) => condition)).toEqual(['(min-width: 861px)']);
    const twoRows = blocks.filter(({ body }) => /\.toolbar\s*{[^{}]*flex-wrap:\s*wrap/.test(body!));
    expect(twoRows.map(({ max }) => max)).toEqual([860]);
  });

  it('lets the insert strip scroll instead wherever the toolbar is one row', () => {
    const squeezed = blocks.find(({ min, max }) => min === 861 && max === 1100)?.body;
    expect(squeezed).toBeDefined();
    expect(squeezed).toMatch(/\.toolbar__group--elements\s*{[^{}]*overflow-x:\s*auto/);
  });

  it('fades the clipped insert strip at every width it scrolls', () => {
    const scrolling = blocks.filter(({ body }) =>
      /\.toolbar__group--elements\s*{[^{}]*overflow-x:\s*auto/.test(body!),
    );
    expect(scrolling.length).toBeGreaterThan(1);
    for (const { condition, body } of scrolling) {
      const rule = /\.toolbar__group--elements\s*{([^{}]*)}/.exec(body!)?.[1];
      expect(rule, condition).toMatch(/padding-inline:\s*16px/);
      expect(rule, condition).toMatch(/(^|\s)mask-image:\s*var\(--fade-x-mask\)/);
    }
  });
});
