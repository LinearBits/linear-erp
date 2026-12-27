import { readStudioCss } from '../../test/studioCss';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LabelElement } from '../../lib/types';
import { createElement as createLabelElement } from '../../lib/elementFactory';
import { clearStyleClipboard, copyStyleToClipboard } from '../../lib/styleClipboard';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import { subscribeCanvasCommand } from '../canvas/canvasFocus';
import { getCanvasPreferences, updateCanvasPreferences } from '../canvas/canvasPreferences';
import { SHORTCUT_GROUPS, detectShortcutPlatform, formatShortcut } from './editorChrome';
import { editingSelection } from './selectionCommands';
import { CommandPalette, ShortcutDialog } from './StudioTools';
import {
  arrangeCommands,
  canvasViewCommands,
  paletteEscape,
  type DesignSelection,
  type StudioCommand,
} from './studioCommands';
import { StudioToastHost } from './StudioToast';
import { dismissStudioToast, showStudioToast } from './studioToastStore';

const noop = () => {};
const keys = (combo: string) => formatShortcut(combo, detectShortcutPlatform());

function renderPalette(onCopyDesignImage?: () => void): string {
  return renderToStaticMarkup(
    createElement(CommandPalette, {
      open: true,
      focusMode: false,
      onClose: noop,
      onOpenExport: noop,
      onCopyDesignImage,
      onPrintAlignmentTest: noop,
      onAddProduct: noop,
      onOpenImport: noop,
      onOpenPhotoMatch: noop,
      onOpenTemplates: noop,
      onOpenPreflight: noop,
      onOpenShortcuts: noop,
      onOpenFind: noop,
      onGoHome: noop,
      onToggleFocus: noop,
      onSetView: noop,
      onOpenPanel: noop,
      onOpenProps: noop,
      onShowLayers: noop,
    }),
  );
}

/** Label, detail, shortcut and state of every option the palette lists. */
function paletteOptions(markup: string) {
  return [...markup.matchAll(/<button([^>]*role="option"[^>]*)>(.*?)<\/button>/g)].map(
    ([, attributes, body]) => ({
      label: /<strong>([^<]*)<\/strong>/.exec(body!)?.[1],
      detail: /<small>([^<]*)<\/small>/.exec(body!)?.[1],
      shortcut: /<kbd>([^<]*)<\/kbd>/.exec(body!)?.[1] ?? null,
      disabled: attributes!.includes('aria-disabled="true"'),
    }),
  );
}

function option(markup: string, label: string) {
  const found = paletteOptions(markup).find((entry) => entry.label === label);
  if (!found) throw new Error(`no "${label}" in the palette`);
  return found;
}

describe('command palette copy entry', () => {
  it('lists Copy design as image right after Export campaign', () => {
    const html = renderPalette(noop);
    const labels = [...html.matchAll(/<strong>([^<]+)<\/strong>/g)].map((match) => match[1]);
    expect(labels.slice(0, 2)).toEqual(['Export campaign', 'Copy design as image']);
    expect(html).toContain('A PNG of the current design, ready to paste');
  });

  it('hides the entry when there is nothing to copy or no image clipboard', () => {
    expect(renderPalette()).not.toContain('Copy design as image');
  });
});

describe('studio toast host', () => {
  afterEach(() => dismissStudioToast());

  it('keeps an empty live region mounted', () => {
    const html = renderToStaticMarkup(createElement(StudioToastHost));
    expect(html).toBe('<div class="studio-toast-region" role="status" aria-live="polite"></div>');
  });

  it('marks a working toast busy and gives errors a dismiss button', () => {
    showStudioToast('working', 'Copying image…');
    const working = renderToStaticMarkup(createElement(StudioToastHost));
    expect(working).toContain('data-tone="working"');
    expect(working).toContain('aria-busy="true"');
    expect(working).toContain('Copying image…');
    expect(working).not.toContain('Dismiss message');

    showStudioToast('error', 'The browser didn’t allow copying.');
    const error = renderToStaticMarkup(createElement(StudioToastHost));
    expect(error).toContain('data-tone="error"');
    expect(error).toMatch(/aria-label="Dismiss message"(?: tabindex="0")? data-tip="Dismiss"/);
    expect(error).not.toContain('title=');
    expect(error).not.toContain('aria-busy');
  });
});

describe('shortcut reference', () => {
  const rows = SHORTCUT_GROUPS.flatMap((group) =>
    group.entries.map((entry) => [entry.label, entry.keys.join(' / ')]),
  );

  it('documents every canvas drag modifier', () => {
    expect(rows).toEqual(
      expect.arrayContaining([
        ['Duplicate and move the copy', 'alt+drag'],
        ['Move along one axis', 'shift+drag'],
        ['Move or resize without snapping', 'mod+drag'],
        ['Resize keeping proportions', 'shift+drag'],
        ['Resize from the center', 'alt+drag'],
        ['Rotate in 15° steps', 'shift+drag'],
      ]),
    );
  });

  it('names the arrange keys as the menus and the inspector do', () => {
    const arrange = SHORTCUT_GROUPS.find((group) => group.name === 'Arrange');
    expect(arrange?.entries).toEqual(
      expect.arrayContaining([
        { keys: ['mod+]', 'mod+['], label: 'Bring to front / send to back' },
        {
          keys: ['alt+up', 'alt+down'],
          label: 'Bring forward / send backward',
        },
      ]),
    );
  });

  it('documents copy and paste style in the Edit group', () => {
    const edit = SHORTCUT_GROUPS.find((group) => group.name === 'Edit');
    expect(edit?.entries).toContainEqual({
      keys: ['mod+alt+c', 'mod+alt+v'],
      label: 'Copy / paste style',
    });
  });

  it('documents the canvas zoom, selection and edit keys', () => {
    const canvasGroup = SHORTCUT_GROUPS.find((group) => group.name === 'Canvas');
    expect(canvasGroup?.entries).toEqual([
      { keys: ['plus', 'minus'], label: 'Zoom in / out' },
      { keys: ['shift+0'], label: 'Zoom to 100%' },
      { keys: ['shift+1'], label: 'Fit all designs' },
      { keys: ['shift+2'], label: 'Zoom to selection' },
      { keys: ['mod+a'], label: 'Select all designs' },
      { keys: ['enter', 'f2'], label: 'Edit the focused design or text' },
    ]);
    expect(rows).toContainEqual(['Undo / redo', 'mod+z / mod+shift+z / mod+y']);
  });

  it('gives every row a unique label within the dialog', () => {
    const labels = rows.map(([label]) => label);
    expect(new Set(labels).size).toBe(labels.length);
  });

  it('renders the drag group in the dialog', () => {
    const markup = renderToStaticMarkup(
      createElement(ShortcutDialog, { open: true, onClose: () => {} }),
    );
    expect(markup).toContain('aria-label="Drag on canvas"');
    expect(markup).toContain('Resize from the center');
    expect(markup).toContain('aria-label="Canvas"');
    expect(markup).toContain('Zoom to selection');
  });

  it('names the close button and its key in the shared tooltip', () => {
    const markup = renderToStaticMarkup(
      createElement(ShortcutDialog, { open: true, onClose: () => {} }),
    );
    expect(markup).toMatch(
      /aria-label="Close keyboard shortcuts"(?: tabindex="0")? data-tip="Close" data-tip-shortcut="Esc" aria-keyshortcuts="Escape"/,
    );
  });
});

describe('palette key hints', () => {
  it('hides the key hints and the key legend on touch screens', () => {
    const css = readStudioCss('src/modules/sales/price-tags/components/editor/studioTools.css');
    const touch = [...css.matchAll(/@media ([^{]+){((?:[^{}]|{[^{}]*})*)}/g)]
      .filter(([, condition]) => condition!.trim() === '(hover: none)')
      .map(([, , body]) => body)
      .join('\n');
    expect(touch).toMatch(
      /\.command-palette__search kbd,\s*\.command-palette__list kbd,\s*\.command-palette__footer\s*{\s*display: none;/,
    );
  });
});

describe('paletteEscape', () => {
  it('clears a typed query before it closes the palette', () => {
    expect(paletteEscape('exp')).toBe('clear');
    expect(paletteEscape(' ')).toBe('clear');
    expect(paletteEscape('')).toBe('close');
  });
});

describe('command palette selection commands', () => {
  beforeEach(() => {
    useProjectStore.getState().loadDoc(emptyDoc('Palette'));
    clearStyleClipboard();
  });

  it('lists the style and select-same commands disabled with a reason', () => {
    const markup = renderPalette();
    expect(markup).toContain('>Selection<');
    for (const label of ['Copy style', 'Paste style', 'Select same type', 'Select same font'])
      expect(markup).toContain(`<strong>${label}</strong>`);
    expect(markup).toContain('Select an element to copy its style');
    expect(markup).toContain('No style has been copied yet');
    for (const label of ['Copy style', 'Paste style', 'Select same type', 'Select same font'])
      expect(option(markup, label).disabled).toBe(true);
  });

  it('enables them for a selection on the design being edited', () => {
    const store = useProjectStore.getState();
    const text = createLabelElement('text', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    const nodeId = store.addLabel({
      name: 'Palette design',
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [text],
    });
    store.setEditingLabel(nodeId);
    store.setSelectedElements([text.id]);
    copyStyleToClipboard(text);

    const markup = renderPalette();
    for (const label of ['Copy style', 'Paste style', 'Select same type', 'Select same font'])
      expect(option(markup, label).disabled).toBe(false);
    expect(markup).toContain('Every text element in this design');
    expect(markup).toContain('Every text and price element set in Inter');
  });
});

const size = { labelWidthMm: 60, labelHeightMm: 30 };

function addDesign(elements: LabelElement[] = []): string {
  return useProjectStore.getState().addLabel({
    name: 'Arrange design',
    templateId: null,
    size: { widthMm: 60, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements,
  });
}

function selectDesigns(ids: string[]) {
  const store = useProjectStore.getState();
  store.applyNodes(
    store.nodes.map((node) => ({ ...node, selected: ids.includes(node.id) })),
    false,
  );
}

function designSelection(): DesignSelection {
  const { nodes, editingLabelId } = useProjectStore.getState();
  return {
    count: nodes.length,
    selected: nodes.filter((node) => node.selected).map((node) => node.id),
    editing: editingLabelId,
  };
}

function command(commands: StudioCommand[], id: string): StudioCommand {
  const found = commands.find((entry) => entry.id === id);
  if (!found) throw new Error(`no ${id} command`);
  return found;
}

describe('command palette arrange commands', () => {
  const store = () => useProjectStore.getState();
  const arrange = () => arrangeCommands(editingSelection(), designSelection());
  const order = (nodeId: string) =>
    store()
      .nodes.find((node) => node.id === nodeId)
      ?.data.elements.map((element) => element.id);

  beforeEach(() => {
    store().loadDoc(emptyDoc('Arrange'));
  });

  it("follows the style commands with the element menu's items and keys", () => {
    const markup = renderPalette();
    const labels = paletteOptions(markup).map((entry) => entry.label);
    const start = labels.indexOf('Select same font') + 1;
    expect(labels.slice(start, start + 6)).toEqual([
      'Duplicate',
      'Bring to front',
      'Send to back',
      'Lock',
      'Hide',
      'Delete',
    ]);
    expect(option(markup, 'Duplicate')).toMatchObject({
      shortcut: keys('mod+d'),
      disabled: true,
      detail: 'Select an element or design first',
    });
    expect(option(markup, 'Bring to front')).toMatchObject({
      shortcut: keys('mod+]'),
      detail: 'Select an element first',
    });
    expect(option(markup, 'Lock').shortcut).toBe(keys('mod+l'));
    expect(option(markup, 'Hide').shortcut).toBe(keys('mod+shift+h'));
    expect(option(markup, 'Delete')).toMatchObject({
      shortcut: keys('del'),
      disabled: true,
    });
  });

  it('acts on the selection of the design being edited', () => {
    const [back, middle, front] = (['shape', 'text', 'price'] as const).map((type) =>
      createLabelElement(type, size),
    );
    const nodeId = addDesign([back!, middle!, front!]);
    store().setEditingLabel(nodeId);
    store().setSelectedElements([middle!.id]);

    command(arrange(), 'front').run();
    expect(order(nodeId)).toEqual([back!.id, front!.id, middle!.id]);
    expect(command(arrange(), 'front').blocked).toBe('Already at the front');
    command(arrange(), 'back').run();
    expect(order(nodeId)).toEqual([middle!.id, back!.id, front!.id]);
    expect(command(arrange(), 'back').blocked).toBe('Already at the back');

    const duplicate = command(arrange(), 'duplicate');
    expect(duplicate.detail).toBe('Copy the selected element');
    duplicate.run();
    expect(order(nodeId)).toHaveLength(4);

    store().setSelectedElements([middle!.id]);
    command(arrange(), 'lock').run();
    const locked = arrange();
    expect(command(locked, 'lock').label).toBe('Unlock');
    expect(command(locked, 'delete').blocked).toBe('Unlock it first — a lock also blocks deleting');
    command(locked, 'lock').run();

    command(arrange(), 'hide').run();
    expect(command(arrange(), 'hide').label).toBe('Show');
    const remove = command(arrange(), 'delete');
    expect(remove).toMatchObject({
      blocked: null,
      detail: 'Remove the selected element',
    });
    remove.run();
    expect(order(nodeId)).not.toContain(middle!.id);
  });

  it('duplicates and deletes the selected designs like ⌘D and Delete', () => {
    const first = addDesign();
    const second = addDesign();
    selectDesigns([first, second]);

    const commands = arrange();
    expect(command(commands, 'duplicate').detail).toBe('Copy the 2 selected designs');
    expect(command(commands, 'lock').blocked).toBe('Select an element first');
    command(commands, 'duplicate').run();
    expect(store().nodes).toHaveLength(4);

    selectDesigns([first]);
    const remove = command(arrange(), 'delete');
    expect(remove.detail).toBe('Remove the selected design');
    remove.run();
    expect(store().nodes.map((node) => node.id)).not.toContain(first);
  });

  it('keeps Delete to elements while a design is being edited', () => {
    const nodeId = addDesign([createLabelElement('text', size)]);
    selectDesigns([nodeId]);
    store().setEditingLabel(nodeId);

    const commands = arrange();
    expect(command(commands, 'delete').blocked).toBe('Select an element first');
    expect(command(commands, 'duplicate').blocked).toBeNull();
    command(commands, 'delete').run();
    expect(store().nodes).toHaveLength(1);
  });
});

describe('command palette canvas view commands', () => {
  const defaults = {
    gridStyle: 'dots',
    snapToGrid: false,
    showMinimap: true,
    compactMode: false,
  } as const;
  const cleanups: Array<() => void> = [];

  beforeEach(() => {
    useProjectStore.getState().loadDoc(emptyDoc('View'));
    updateCanvasPreferences(() => ({ ...defaults }));
  });

  afterEach(() => {
    while (cleanups.length > 0) cleanups.pop()?.();
  });

  it('lists the zoom bar and control strip after the panel commands', () => {
    const markup = renderPalette();
    const labels = paletteOptions(markup).map((entry) => entry.label);
    const start = labels.indexOf('Open Properties panel') + 1;
    expect(labels.slice(start, start + 7)).toEqual([
      'Fit all designs',
      'Zoom to selection',
      'Zoom to 100%',
      'Change grid style',
      'Turn on snap to grid',
      'Turn on compact mode',
      'Hide minimap',
    ]);
    expect(option(markup, 'Fit all designs')).toMatchObject({
      shortcut: keys('shift+1'),
      disabled: true,
      detail: 'No designs on the canvas yet',
    });
    expect(option(markup, 'Zoom to selection')).toMatchObject({
      shortcut: keys('shift+2'),
      disabled: true,
      detail: 'Select a design to zoom to it',
    });
    expect(option(markup, 'Zoom to 100%')).toMatchObject({
      shortcut: keys('shift+0'),
      disabled: false,
    });
    expect(option(markup, 'Change grid style').detail).toBe('Canvas grid: Dots. Next: Lines');
  });

  it('shows the canvas, then asks it to fit or zoom', () => {
    const first = addDesign();
    selectDesigns([first]);
    const received = vi.fn();
    cleanups.push(subscribeCanvasCommand(received));
    const onSetView = vi.fn();
    const commands = canvasViewCommands(designSelection(), defaults, {
      minimap: true,
      onSetView,
    });

    expect(command(commands, 'fit-all').blocked).toBeNull();
    expect(command(commands, 'zoom-selected').blocked).toBeNull();
    for (const id of ['fit-all', 'zoom-selected', 'zoom-100']) command(commands, id).run();
    expect(received.mock.calls).toEqual([['fit-all'], ['zoom-selected'], ['zoom-100']]);
    expect(onSetView).toHaveBeenCalledTimes(3);
    expect(onSetView).toHaveBeenCalledWith('design');
  });

  it('zooms to the design being edited when no design is selected', () => {
    const first = addDesign();
    useProjectStore.getState().setEditingLabel(first);
    selectDesigns([]);
    expect(option(renderPalette(), 'Zoom to selection')).toMatchObject({
      disabled: false,
      detail: 'Frame the selected designs, or the one being edited',
    });
    const received = vi.fn();
    cleanups.push(subscribeCanvasCommand(received));
    const commands = canvasViewCommands(designSelection(), defaults, {
      minimap: true,
      onSetView: noop,
    });
    expect(command(commands, 'zoom-selected').blocked).toBeNull();
    command(commands, 'zoom-selected').run();
    expect(received).toHaveBeenCalledWith('zoom-selected');

    useProjectStore.getState().setEditingLabel(null);
    expect(option(renderPalette(), 'Zoom to selection').disabled).toBe(true);
  });

  it('changes the grid, snap and minimap preferences the strip shows', () => {
    const onSetView = vi.fn();
    const view = () =>
      canvasViewCommands(designSelection(), getCanvasPreferences(), {
        minimap: true,
        onSetView,
      });

    command(view(), 'grid').run();
    expect(getCanvasPreferences().gridStyle).toBe('lines');
    expect(command(view(), 'grid').detail).toBe('Canvas grid: Lines. Next: Grid off');
    command(view(), 'snap').run();
    expect(getCanvasPreferences().snapToGrid).toBe(true);
    expect(command(view(), 'snap').label).toBe('Turn off snap to grid');
    command(view(), 'minimap').run();
    expect(getCanvasPreferences().showMinimap).toBe(false);
    expect(command(view(), 'minimap').label).toBe('Show minimap');
    expect(onSetView).toHaveBeenCalledTimes(3);

    const phone = canvasViewCommands(designSelection(), defaults, {
      minimap: false,
      onSetView,
    });
    expect(phone.map((entry) => entry.id)).not.toContain('minimap');
  });
});
