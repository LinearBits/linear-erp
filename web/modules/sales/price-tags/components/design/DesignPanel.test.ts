import { createElement, isValidElement, type ReactElement, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { LabelNodeShape } from '../../lib/types';
import { MemoryStorage } from '../../test/memoryStorage';

// renderToStaticMarkup reads useSyncExternalStore's server snapshot, which for
// zustand is the store's initial state, so the panel is fed state directly.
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
const { DesignPanel, activeLabelId } = await import('./DesignPanel');
const { listCustomTemplates, saveCustomTemplate } = await import('../../templates/customTemplates');

function node(id: string, name: string, selected?: boolean): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    selected,
    data: {
      name,
      templateId: 'tpl:blue',
      size: { widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [],
    },
  };
}

function setPanelState(nodes: LabelNodeShape[], editingLabelId: string | null): void {
  hoisted.state = { ...useProjectStore.getState(), nodes, editingLabelId };
}

function renderPanel(): string {
  return renderToStaticMarkup(
    createElement(DesignPanel, {
      onOpenImport: () => {},
      onMatchPhotos: () => {},
      onOpenTemplates: () => {},
    }),
  );
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Design panel test'));
  setPanelState([], null);
});

describe('activeLabelId', () => {
  const a = node('a', 'Label A');
  const b = node('b', 'Label B');

  it('prefers the node the user just selected over a stale editing session', () => {
    expect(activeLabelId([a, { ...b, selected: true }], 'a')).toBe('b');
  });

  it('keeps the edited node while it is the selection or nothing is selected', () => {
    expect(activeLabelId([{ ...a, selected: true }, b], 'a')).toBe('a');
    expect(activeLabelId([a, b], 'a')).toBe('a');
  });

  it('resolves nothing when the selection is ambiguous', () => {
    expect(
      activeLabelId(
        [
          { ...a, selected: true },
          { ...b, selected: true },
        ],
        null,
      ),
    ).toBeNull();
    expect(activeLabelId([a, b], null)).toBeNull();
  });

  it('falls back to the only design on the canvas', () => {
    expect(activeLabelId([a], null)).toBe('a');
  });
});

describe('design panel targeting', () => {
  it('adds to the selected design, not the label left in edit mode', () => {
    setPanelState([node('a', 'Label A'), node('b', 'Label B', true)], 'a');
    const html = renderPanel();
    expect(html).toContain('Adding to Label B');
    expect(html).not.toContain('Adding to Label A');
  });

  it('lists the badges with a language toggle next to the ad blocks', () => {
    setPanelState([node('a', 'Label A', true)], null);
    const html = renderPanel();
    const blocks = html.indexOf('Building blocks');
    const badges = html.indexOf('>Badges<');
    const templates = html.indexOf('Browse ad templates');
    expect(blocks).toBeGreaterThan(-1);
    expect(badges).toBeGreaterThan(blocks);
    expect(templates).toBeGreaterThan(badges);
    expect(html).not.toContain('Badge wording');
    for (const language of ['English', 'العربية', 'Bilingual']) {
      expect(html).toContain(language);
    }
    // Cairo comes from the lang attribute, as for all Arabic interface text.
    expect(html).toContain('lang="ar">العربية</button>');
    expect(html.match(/class="design-panel__badge(?: [^"]*)?"/g)).toHaveLength(15);
    expect(html).toContain('Halal, Arabic over English');
    expect(html).toContain('Ramadan Kareem');
    expect(html.match(/class="label-canvas"/g)?.length ?? 0).toBe(15 + 5);
  });

  it('sets the wording of blocks and badges above both, outside the folds', () => {
    setPanelState([node('a', 'Label A', true)], null);
    const html = renderPanel();
    const wording = html.indexOf('role="group" aria-label="Wording"');
    expect(wording).toBeGreaterThan(-1);
    expect(html.indexOf('Wording')).toBeGreaterThan(html.indexOf('Brand kit'));
    expect(wording).toBeLessThan(html.indexOf('Building blocks'));
    // No fold holds it, so collapsing Building blocks or Badges keeps it.
    const before = html.slice(0, wording);
    expect(before.split('<details').length).toBe(before.split('</details>').length);
    expect(html).toMatch(
      /<strong id="[^"]+-wording">Wording<\/strong><span>For the building blocks and badges below<\/span>/,
    );
    // Bilingual until another wording is picked, as before the move.
    expect(html).toMatch(/aria-pressed="true"[^>]*>Bilingual<\/button>/);
  });

  it('folds building blocks, badges and save-as-template, open at first', () => {
    setPanelState([node('a', 'Label A', true)], null);
    const html = renderPanel();
    const summaries = [
      ...html.matchAll(
        /<details class="design-panel__section design-panel__disclosure" open="">\s*<summary[^>]*><span[^>]*><strong>([^<]+)<\/strong>/g,
      ),
    ].map((match) => match[1]);
    expect(summaries).toEqual(['Building blocks', 'Badges', 'Save as template']);
    expect(html).toContain('Reuse Label A on any future design');
  });

  it('draws each building block as it inserts, in the chosen wording', () => {
    setPanelState([node('a', 'Label A', true)], null);
    const html = renderPanel();
    const blocks = html.slice(
      html.indexOf('class="design-panel__blocks"'),
      html.indexOf('>Badges<'),
    );
    expect(blocks.match(/class="label-canvas"/g)).toHaveLength(5);
    for (const copy of ['SHOP THE OFFER', 'تسوق العرض', 'YOUR BIG OFFER']) {
      expect(blocks).toContain(copy);
    }
    expect(blocks).not.toContain('SHOP NOW');
  });

  it('disables the photo and block actions with a reason when nothing resolves', () => {
    setPanelState([node('a', 'Label A'), node('b', 'Label B')], null);
    const html = renderPanel();
    expect(html).toContain('Select a design first');
    const disabledWithHint = html.match(
      /disabled=""[^>]*title="Select a design on the canvas first[^"]*"|title="Select a design on the canvas first[^"]*"[^>]*disabled=""/g,
    );
    expect(disabledWithHint?.length ?? 0).toBeGreaterThanOrEqual(2 + 15);
  });
});

type Props = {
  children?: ReactNode | undefined;
  action?: ReactNode | undefined;
  className?: string | undefined;
  onClick?: (() => void) | undefined;
  onDismiss?: (() => void) | undefined;
  onKeyDown?: ((event: { key: string; stopPropagation(): void }) => void) | undefined;
  onSubmit?: ((event: { preventDefault(): void }) => void) | undefined;
};
type Found = ReactElement<Props> & { ref?: { current: unknown } | undefined };

function textOf(node: ReactNode): string {
  if (Array.isArray(node)) return node.map(textOf).join('');
  if (typeof node === 'string' || typeof node === 'number') return `${node}`;
  return isValidElement<Props>(node) ? textOf(node.props.children) : '';
}

/** The first element in a rendered tree, props included, that matches. */
function find(node: ReactNode, matches: (element: Found) => boolean): Found | null {
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = find(child, matches);
      if (found) return found;
    }
    return null;
  }
  if (!isValidElement<Props>(node)) return null;
  const element = node as Found;
  if (matches(element)) return element;
  return find(element.props.children, matches) ?? find(element.props.action, matches);
}

const button = (label: string) => (element: Found) =>
  element.type === 'button' && textOf(element.props.children).trim() === label;

/**
 * Renders the panel once per step: each step works the controls of the tree
 * the panel just returned, and the state it sets renders the next one, as a
 * server render reruns a component that updates itself.
 */
function workPanel(steps: Array<(tree: ReactNode) => void>): string {
  let pass = 0;
  const Probe = () => {
    const tree = DesignPanel({
      onOpenImport: () => {},
      onMatchPhotos: () => {},
      onOpenTemplates: () => {},
    });
    steps[pass]?.(tree);
    pass += 1;
    return tree;
  };
  const html = renderToStaticMarkup(createElement(Probe));
  expect(pass).toBe(steps.length + 1);
  return html;
}

describe('save as template focus', () => {
  let storage: MemoryStorage;

  beforeEach(() => {
    storage = new MemoryStorage();
    vi.stubGlobal('window', {
      localStorage: storage,
      dispatchEvent: () => true,
    });
    setPanelState([node('a', 'Label A', true)], null);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const SAVE_BUTTON =
    /<button(?: tabindex="(?:0|-1)")? type="button" class="button button--small design-panel__save-template"/;
  const SAVE_BUTTON_FOCUSED =
    /<button(?: tabindex="(?:0|-1)")? type="button" class="button button--small design-panel__save-template" autofocus="">/;
  const SAVE_BUTTON_IDLE =
    /<button(?: tabindex="(?:0|-1)")? type="button" class="button button--small design-panel__save-template">/;
  const open = (tree: ReactNode) => find(tree, button('Save as template'))!.props.onClick!();
  const form = (tree: ReactNode) => find(tree, (element) => element.type === 'form')!;
  const submit = (tree: ReactNode) => form(tree).props.onSubmit!({ preventDefault() {} });
  const nameField = (tree: ReactNode) =>
    find(form(tree).props.children, (element) => element.type === 'input')!;
  /** The "already exists" note, with its Replace and Keep both actions. */
  const twinNote = (tree: ReactNode) =>
    find(
      form(tree).props.children,
      (element) => element.props.action !== undefined && element.props.onDismiss !== undefined,
    )!;

  it('gives the button back its focus after Escape or Cancel', () => {
    const opened = workPanel([open]);
    expect(opened).not.toMatch(SAVE_BUTTON);
    expect(opened).toMatch(/<input autofocus=""[^>]*value="Label A"/);

    const stopPropagation = vi.fn();
    const escaped = workPanel([
      open,
      (tree) => {
        const { onKeyDown } = nameField(tree).props;
        onKeyDown!({ key: 'a', stopPropagation });
        expect(stopPropagation).not.toHaveBeenCalled();
        onKeyDown!({ key: 'Escape', stopPropagation });
      },
    ]);
    expect(escaped).toMatch(SAVE_BUTTON_FOCUSED);
    // The phone drawer around the panel stays open.
    expect(stopPropagation).toHaveBeenCalledOnce();

    const cancelled = workPanel([open, (tree) => find(tree, button('Cancel'))!.props.onClick!()]);
    expect(cancelled).toMatch(SAVE_BUTTON_FOCUSED);
    // Nothing asks for focus while the panel simply opens.
    expect(workPanel([])).toMatch(SAVE_BUTTON_IDLE);
  });

  it.each([
    ['Keep both', 'Saved “Label A copy” to My templates.'],
    ['Replace', 'Replaced “Label A” in My templates.'],
  ])('gives the button back its focus after %s', (choice, note) => {
    saveCustomTemplate('label a', node('b', 'Label B').data);
    const html = workPanel([
      open,
      submit,
      (tree) => {
        expect(textOf(twinNote(tree).props.children)).toBe(
          'A template called “label a” already exists.',
        );
        find(twinNote(tree).props.action, button(choice))!.props.onClick!();
      },
    ]);
    expect(html).toMatch(SAVE_BUTTON_FOCUSED);
    expect(html).toContain(note);
    expect(listCustomTemplates(storage).map((entry) => entry.name)).toEqual(
      choice === 'Replace' ? ['Label A'] : ['Label A copy', 'label a'],
    );
  });

  it('keeps focus in the form when the note goes or the save fails', () => {
    saveCustomTemplate('Label A', node('b', 'Label B').data);
    const field = { focus: vi.fn() };
    const dismissed = workPanel([
      open,
      submit,
      (tree) => {
        nameField(tree).ref!.current = field;
        twinNote(tree).props.onDismiss!();
      },
    ]);
    expect(field.focus).toHaveBeenCalledOnce();
    expect(dismissed).not.toContain('already exists');
    expect(dismissed).not.toMatch(SAVE_BUTTON);

    storage.failWrites = true;
    const failed = workPanel([
      open,
      submit,
      (tree) => {
        nameField(tree).ref!.current = field;
        find(twinNote(tree).props.action, button('Keep both'))!.props.onClick!();
      },
    ]);
    expect(field.focus).toHaveBeenCalledTimes(2);
    expect(failed).toContain('There is no room left in browser storage.');
    expect(failed).not.toMatch(SAVE_BUTTON);
  });
});

describe('panel notes', () => {
  it('dismisses with the shared tooltip', async () => {
    const { Note } = await import('./Note');
    const html = renderToStaticMarkup(
      createElement(Note, {
        tone: 'error',
        onDismiss: () => {},
        children: 'Too big',
      }),
    );
    expect(html).toMatch(
      /<button(?: tabindex="0")? type="button" class="lp-note__dismiss" aria-label="Dismiss message"(?: tabindex="0")? data-tip="Dismiss">/,
    );
  });
});
