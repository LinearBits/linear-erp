import { createElement, isValidElement } from 'react';
import type { ReactElement, ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';

// renderToStaticMarkup reads zustand's server snapshot, so the palette is fed
// the live store state directly. The modal hook keeps its behaviour and
// records the palette's close-time focus fallback.
const hoisted = vi.hoisted(() => ({
  state: null as unknown as ProjectState,
  fallback: undefined as undefined | (() => HTMLElement | null | undefined),
}));

vi.mock('../../store/projectStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../store/projectStore')>();
  const hook = (selector: (state: ProjectState) => unknown) => selector(hoisted.state);
  Object.assign(hook, actual.useProjectStore);
  return { ...actual, useProjectStore: hook };
});

vi.mock('../../hooks/useModalDialog', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../hooks/useModalDialog')>();
  const useModalDialog = ((...args: Parameters<typeof actual.useModalDialog>) => {
    hoisted.fallback = args[3];
    return actual.useModalDialog(...args);
  }) as typeof actual.useModalDialog;
  return { ...actual, useModalDialog };
});

const { emptyDoc } = await import('../../store/defaults');
const { useProjectStore } = await import('../../store/projectStore');
const { PALETTE_RETURN_FOCUS } = await import('./editorChrome');
const { CommandPalette } = await import('./StudioTools');
const { paletteReturnTarget } = await import('./studioCommands');

type AnyProps = Record<string, unknown> & { children?: ReactNode | undefined };
type PaletteProps = Parameters<typeof CommandPalette>[0];
type ControlState = 'shown' | 'hidden' | 'disabled';

function elementsIn(node: unknown): ReactElement<AnyProps>[] {
  if (Array.isArray(node)) return node.flatMap(elementsIn);
  if (!isValidElement<AnyProps>(node)) return [];
  return [node, ...Object.values(node.props).flatMap(elementsIn)];
}

function textOf(node: unknown): string {
  if (typeof node === 'string') return node;
  if (Array.isArray(node)) return node.map(textOf).join('');
  return isValidElement<AnyProps>(node) ? textOf(node.props.children) : '';
}

/** A page holding the controls the selectors name, each shown or not. */
function fakePage(controls: Partial<Record<string, ControlState>>) {
  const found = new Map(
    Object.entries(controls).map(([selector, state]) => [
      selector,
      {
        selector,
        offsetParent: state === 'hidden' ? null : {},
        matches: (query: string) => query === ':disabled' && state === 'disabled',
        closest: () => null,
      } as unknown as HTMLElement,
    ]),
  );
  return {
    querySelector: (selector: string) => found.get(selector) ?? null,
    get: (selector: string) => found.get(selector),
  };
}

const EVERY_CONTROL: Record<string, ControlState> = Object.fromEntries(
  Object.values(PALETTE_RETURN_FOCUS).map((selector) => [selector, 'shown']),
);

/** The open palette: run an option as a click would, and read the fallback. */
function openPalette() {
  hoisted.state = useProjectStore.getState();
  const props: PaletteProps = {
    open: true,
    focusMode: false,
    onClose: vi.fn(),
    onOpenExport: vi.fn(),
    onPrintAlignmentTest: vi.fn(),
    onAddProduct: vi.fn(),
    onOpenImport: vi.fn(),
    onOpenPhotoMatch: vi.fn(),
    onOpenTemplates: vi.fn(),
    onOpenPreflight: vi.fn(),
    onOpenShortcuts: vi.fn(),
    onOpenFind: vi.fn(),
    onGoHome: vi.fn(),
    onToggleFocus: vi.fn(),
    onSetView: vi.fn(),
    onOpenPanel: vi.fn(),
    onOpenProps: vi.fn(),
    onShowLayers: vi.fn(),
  };
  let tree: ReactNode = null;
  const Probe = () => {
    tree = CommandPalette(props);
    return null;
  };
  renderToStaticMarkup(createElement(Probe));
  const labelOf = (option: ReactElement<AnyProps>) =>
    textOf(elementsIn(option).find((part) => part.type === 'strong'));
  const options = elementsIn(tree).filter((entry) => entry.props.role === 'option');
  return {
    props,
    click(label: string) {
      const option = options.find((entry) => labelOf(entry) === label);
      if (!option) throw new Error(`no "${label}" in the palette`);
      (option.props.onClick as () => void)();
    },
    /** Where focus goes as the palette closes, if no control had it. */
    fallback: () => hoisted.fallback?.() ?? null,
  };
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Palette focus'));
  hoisted.fallback = undefined;
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('palette focus hand-off', () => {
  it("hands an import started from the palette back to the Products panel's Import CSV", () => {
    const page = fakePage(EVERY_CONTROL);
    vi.stubGlobal('document', page);
    const palette = openPalette();

    palette.click('Import products from CSV');

    expect(palette.props.onClose).toHaveBeenCalledOnce();
    expect(palette.props.onOpenImport).toHaveBeenCalledOnce();
    expect(palette.fallback()).toBe(page.get(PALETTE_RETURN_FOCUS.importCsv));
  });

  it("uses the Quick actions button when the command's own control is off screen or disabled", () => {
    const page = fakePage({
      [PALETTE_RETURN_FOCUS.quickActions]: 'shown',
      [PALETTE_RETURN_FOCUS.importCsv]: 'hidden',
      [PALETTE_RETURN_FOCUS.matchPhotos]: 'disabled',
    });
    vi.stubGlobal('document', page);
    const quickActions = page.get(PALETTE_RETURN_FOCUS.quickActions);

    const importing = openPalette();
    importing.click('Import products from CSV');
    expect(importing.fallback()).toBe(quickActions);

    const matching = openPalette();
    matching.click('Match product photos');
    expect(matching.props.onOpenPhotoMatch).toHaveBeenCalledOnce();
    expect(matching.fallback()).toBe(quickActions);
  });

  it('names a control for every command that opens a dialog or side panel', () => {
    const page = fakePage(EVERY_CONTROL);
    vi.stubGlobal('document', page);
    const store = useProjectStore.getState();
    const nodeId = store.addLabel({
      name: 'Focus design',
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [],
    });
    store.setEditingLabel(nodeId);

    const expected: Array<[string, keyof typeof PALETTE_RETURN_FOCUS, keyof PaletteProps]> = [
      ['Export campaign', 'export', 'onOpenExport'],
      ['Add product', 'createPanel', 'onAddProduct'],
      ['Import products from CSV', 'importCsv', 'onOpenImport'],
      ['Match product photos', 'matchPhotos', 'onOpenPhotoMatch'],
      ['Find and replace', 'quickActions', 'onOpenFind'],
      ['Run campaign preflight', 'preflight', 'onOpenPreflight'],
      ['Open Create panel', 'createPanel', 'onOpenPanel'],
      ['Open Properties panel', 'propertiesPanel', 'onOpenPanel'],
      ['Show layers', 'propertiesPanel', 'onShowLayers'],
      ['Keyboard shortcuts', 'quickActions', 'onOpenShortcuts'],
    ];
    for (const [label, control, handler] of expected) {
      const palette = openPalette();
      palette.click(label);
      expect(palette.props.onClose, label).toHaveBeenCalledOnce();
      expect(palette.props[handler], label).toHaveBeenCalledOnce();
      expect(palette.fallback(), label).toBe(page.get(PALETTE_RETURN_FOCUS[control]));
    }
  });

  it('leaves focus where it was when the palette is dismissed or opens nothing', () => {
    vi.stubGlobal('document', fakePage(EVERY_CONTROL));

    const dismissed = openPalette();
    expect(dismissed.fallback()).toBeNull();

    const view = openPalette();
    view.click('Open print sheet');
    expect(view.props.onSetView).toHaveBeenCalledWith('sheet');
    expect(view.fallback()).toBeNull();
  });

  it('neither closes the palette nor hands focus on for a blocked command', () => {
    vi.stubGlobal('document', fakePage(EVERY_CONTROL));
    const palette = openPalette();

    palette.click('Copy style');

    expect(palette.props.onClose).not.toHaveBeenCalled();
    expect(palette.fallback()).toBeNull();
  });

  it('finds nothing when neither control is on the page', () => {
    const page = fakePage({ [PALETTE_RETURN_FOCUS.export]: 'hidden' });
    expect(paletteReturnTarget(PALETTE_RETURN_FOCUS.export, page)).toBeNull();
    expect(paletteReturnTarget(PALETTE_RETURN_FOCUS.importCsv, page)).toBeNull();
  });
});
