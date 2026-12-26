import { createElement, createRef } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { LabelElement, LabelNodeShape } from '../../lib/types';

const hoisted = vi.hoisted(() => ({
  state: null as unknown as ProjectState,
}));

vi.mock('../../store/projectStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../store/projectStore')>();
  const hook = (selector: (state: ProjectState) => unknown) => selector(hoisted.state);
  Object.assign(hook, actual.useProjectStore);
  return { ...actual, useProjectStore: hook };
});

const { emptyDoc } = await import('../../store/defaults');
const { useProjectStore } = await import('../../store/projectStore');
const { createElement: createLabelElement } = await import('../../lib/elementFactory');
const { FindReplaceDialog, FindReplacePanel } = await import('./FindReplaceDialog');
const { FIND_TOGGLE_SHORTCUTS } = await import('./findReplaceModel');
const { ariaKeyShortcut, detectShortcutPlatform } = await import('./editorChrome');
type PanelProps = import('./FindReplaceDialog').FindReplacePanelProps;

const SIZE = { labelWidthMm: 60, labelHeightMm: 30 };

function text(id: string, content: string, patch = {}): LabelElement {
  return {
    ...createLabelElement('text', SIZE),
    id,
    content,
    ...patch,
  } as LabelElement;
}

function design(
  id: string,
  name: string,
  elements: LabelElement[],
  selected = false,
): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    selected,
    data: {
      name,
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements,
    },
  };
}

function setState(patch: Partial<ProjectState>) {
  hoisted.state = {
    ...useProjectStore.getState(),
    ...emptyDoc('Find'),
    editingLabelId: null,
    selectedElementIds: [],
    past: [],
    future: [],
    ...patch,
  } as ProjectState;
}

function render(props: Partial<PanelProps> = {}): string {
  const noop = () => {};
  return renderToStaticMarkup(
    createElement(FindReplacePanel, {
      dialogRef: createRef<HTMLDivElement>(),
      findRef: createRef<HTMLInputElement>(),
      query: '',
      replacement: '',
      matchCase: false,
      wholeWord: false,
      scope: 'design',
      notice: null,
      onQueryChange: noop,
      onReplacementChange: noop,
      onMatchCaseChange: noop,
      onWholeWordChange: noop,
      onScopeChange: noop,
      onNotice: noop,
      onClose: noop,
      onGoTo: noop,
      ...props,
    }),
  );
}

beforeEach(() => {
  setState({
    nodes: [
      design('a', 'Ramadan shelf', [
        text('a1', 'Ramadan Kareem', { name: 'Headline', locked: true }),
        text('a2', '{name} ramadan ramadan'),
      ]),
      design('b', 'Window poster', [text('b1', 'Ramadan nights')]),
    ],
  });
});

describe('FindReplaceDialog', () => {
  it('renders nothing while closed', () => {
    expect(
      renderToStaticMarkup(
        createElement(FindReplaceDialog, {
          open: false,
          onClose: () => {},
          onGoTo: () => {},
        }),
      ),
    ).toBe('');
  });

  it('is a labelled modal dialog with find, replace and option toggles', () => {
    const html = render();
    expect(html).toContain('role="dialog"');
    expect(html).toContain('aria-modal="true"');
    expect(html).toMatch(/aria-labelledby="[^"]+-title"/);
    expect(html).toContain('>Find and replace</h2>');
    expect(html).toContain('>Find</label>');
    expect(html).toContain('>Replace with</label>');
    expect(html).toContain('aria-label="Match case"');
    expect(html).toContain('aria-label="Whole word"');
    expect(html).toContain(
      `aria-keyshortcuts="${ariaKeyShortcut(FIND_TOGGLE_SHORTCUTS[detectShortcutPlatform()].matchCase, detectShortcutPlatform())}"`,
    );
    expect(html).toContain('role="status"');
    expect(html).toContain('Search text and barcode or QR values');
  });

  it('searches every design without a current one and groups by design', () => {
    const html = render({ query: 'ramadan' });
    expect(html).toContain('Searching all designs');
    expect(html).not.toContain('aria-label="Search in"');
    expect(html).toContain(
      '4 matches in 3 elements across 2 designs. 1 is in a locked element, so Replace skips it.',
    );
    expect(html).toContain('Ramadan shelf');
    expect(html).toContain('Window poster');
    expect(html).toContain('<span class="badge">3 matches</span>');
    expect(html).toContain('<span class="badge">1 match</span>');
    expect(html).toContain('<mark>Ramadan</mark>');
    expect(html).toContain('aria-label="Go to Headline in Ramadan shelf"');
    expect(html).toContain('aria-label="Replace 2 matches in Text"');
    expect(html).toContain('<span class="badge">Locked</span>');
    expect(html.match(/disabled=""/g)).toHaveLength(1);
    expect(html).toMatch(
      /aria-label="Replace 1 match in Headline" title="Unlock it to replace" disabled=""/,
    );
  });

  it('disables Replace all when every match is locked', () => {
    const locked = render({ query: 'kareem' });
    expect(locked).toContain(
      '1 match in 1 element. It is in a locked element, so Replace skips it.',
    );
    expect(locked).toMatch(
      /<button(?: tabindex="(?:0|-1)")? type="button" class="button button--primary" disabled="">/,
    );
    expect(render({ query: 'nights' })).not.toContain('disabled');
  });

  it('narrows to the edited design with a scope switch', () => {
    setState({ ...hoisted.state, editingLabelId: 'b' });
    const html = render({ query: 'ramadan' });
    expect(html).toContain('aria-label="Search in"');
    expect(html).toMatch(/aria-pressed="true"[^>]*>This design/);
    expect(html).toContain('1 match in 1 element');
    expect(html).not.toContain('Ramadan shelf');

    const all = render({ query: 'ramadan', scope: 'project' });
    expect(all).toMatch(/aria-pressed="true"[^>]*>All designs/);
    expect(all).toContain('Ramadan shelf');
  });

  it('warns about token matches and disables Replace all without matches', () => {
    expect(render({ query: 'name' })).toContain('1 match is inside a {token}');
    const none = render({ query: 'christmas' });
    expect(none).toContain('No matches for “christmas”');
    expect(none).toMatch(/disabled=""[^>]*>.*Replace all/);
  });

  it('offers Undo only while the replacement is the latest history step', () => {
    const snapshot = {} as ProjectState['past'][number];
    setState({ ...hoisted.state, past: [snapshot] });
    expect(
      render({
        query: 'eid',
        notice: { text: 'Replaced 4 matches.', historyDepth: 1 },
      }),
    ).toContain('>Undo</button>');
    expect(
      render({
        query: 'eid',
        notice: { text: 'Replaced 4 matches.', historyDepth: 0 },
      }),
    ).not.toContain('>Undo</button>');
  });
});
