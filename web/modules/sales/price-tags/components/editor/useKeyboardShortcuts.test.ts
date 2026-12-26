import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import type { PriceElement, TextElement } from '../../lib/types';
import { createElement } from '../../lib/elementFactory';
import { copyElementsToClipboard, hasElementsOnClipboard } from '../../lib/elementClipboard';
import { clearStyleClipboard, styleOnClipboard } from '../../lib/styleClipboard';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import {
  cycleCanvasSelection,
  handleShortcutKeyDown,
  isFocusModeShortcut,
  isPaletteShortcut,
  noteInteractionTarget,
} from './useKeyboardShortcuts';
import { shortcutLetter } from './editorChrome';

/** Enough of a DOM element for `instanceof` and `closest` in a node test. */
class FakeElement {
  readonly isContentEditable = false;

  constructor(
    readonly tagName: string,
    private readonly scope: {
      className?: string | undefined;
      attributes?: Record<string, string> | undefined;
    } = {},
    private readonly parent: FakeElement | null = null,
  ) {}

  matches(selector: string): boolean {
    if (selector.startsWith('.')) {
      return this.scope.className?.split(' ').includes(selector.slice(1)) ?? false;
    }
    const attribute = /^\[([\w-]+)="([^"]*)"\]$/.exec(selector);
    return attribute !== null && this.scope.attributes?.[attribute[1]!] === attribute[2];
  }

  closest(selectors: string): FakeElement | null {
    const list = selectors.split(',').map((selector) => selector.trim());
    // eslint-disable-next-line @typescript-eslint/no-this-alias -- walks up from this element like Element.closest.
    let node: FakeElement | null = this;
    while (node) {
      const current: FakeElement = node;
      if (list.some((selector) => current.matches(selector))) return current;
      node = current.parent;
    }
    return null;
  }
}

const canvas = () =>
  new FakeElement('DIV', {}, new FakeElement('DIV', { className: 'label-node' }));
const within = (scope: ConstructorParameters<typeof FakeElement>[1]) =>
  new FakeElement('BUTTON', {}, new FakeElement('DIV', scope));
const panelButton = () => within({ className: 'editor__panel editor__panel--right' });
const dialogButton = () => within({ attributes: { role: 'dialog' } });
const modalButton = () => within({ attributes: { 'aria-modal': 'true' } });

let runtime: AppRuntime;

function press(
  key: string,
  target: FakeElement,
  modifiers: {
    mod?: boolean | undefined;
    ctrl?: boolean | undefined;
    shift?: boolean | undefined;
    alt?: boolean | undefined;
    code?: string | undefined;
  } = {},
) {
  const event = {
    key,
    code: modifiers.code ?? '',
    target,
    metaKey: modifiers.mod ?? false,
    ctrlKey: modifiers.ctrl ?? false,
    shiftKey: modifiers.shift ?? false,
    altKey: modifiers.alt ?? false,
    defaultPrevented: false,
    preventDefault() {
      event.defaultPrevented = true;
    },
  };
  handleShortcutKeyDown(event as unknown as KeyboardEvent, runtime);
  return event;
}

const store = () => useProjectStore.getState();

function addDesign(): string {
  return store().addLabel({
    name: 'Test label',
    templateId: 'tpl:blue',
    size: { widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  });
}

function selectDesign(nodeId: string) {
  store().setEditingLabel(null);
  store().applyNodes(
    store().nodes.map((node) => (node.id === nodeId ? { ...node, selected: true } : node)),
    false,
  );
}

function editDesignWithTwoElements() {
  const nodeId = addDesign();
  const text = createElement('text', { labelWidthMm: 60, labelHeightMm: 30 });
  const price = createElement('price', { labelWidthMm: 60, labelHeightMm: 30 });
  store().addElements(nodeId, [text, price]);
  store().setEditingLabel(nodeId);
  return { nodeId, ids: [text.id, price.id] };
}

function frameX(nodeId: string, elementId: string): number {
  const element = store()
    .nodes.find((node) => node.id === nodeId)
    ?.data.elements.find((entry) => entry.id === elementId);
  if (!element) throw new Error(`missing element ${elementId}`);
  return element.frame.xMm;
}

beforeEach(() => {
  runtime = createAppRuntime();
  store().loadDoc(emptyDoc('Shortcut test'));
  clearStyleClipboard();
  copyElementsToClipboard([], runtime);
  vi.stubGlobal('Element', FakeElement);
  vi.stubGlobal('HTMLElement', FakeElement);
  noteInteractionTarget(null);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('canvas keys outside the canvas', () => {
  it('deletes the selected design only when focus is not in a panel or dialog', () => {
    const nodeId = addDesign();
    selectDesign(nodeId);

    for (const target of [panelButton(), dialogButton(), modalButton()]) {
      expect(press('Backspace', target).defaultPrevented).toBe(false);
      expect(press('Delete', target).defaultPrevented).toBe(false);
    }
    press('Backspace', new FakeElement('INPUT'));
    expect(store().nodes).toHaveLength(1);

    expect(press('Delete', canvas()).defaultPrevented).toBe(true);
    expect(store().nodes).toHaveLength(0);
  });

  it('deletes the element of a design that started editing while another was selected', () => {
    const other = addDesign();
    selectDesign(other);
    // As a dropped photo, a new blank design or Enter on a focused design does.
    const { nodeId, ids } = editDesignWithTwoElements();
    store().setSelectedElements([ids[0]!]);

    expect(press('Backspace', canvas()).defaultPrevented).toBe(true);
    expect(store().nodes.map((node) => node.id)).toEqual([other, nodeId]);
    expect(store().editingLabelId).toBe(nodeId);
    expect(store().nodes.find((node) => node.id === nodeId)?.data.elements).toHaveLength(1);
    expect(
      store()
        .nodes.filter((node) => node.selected)
        .map((node) => node.id),
    ).toEqual([nodeId]);
  });

  it('duplicates every selected design as one step to undo', () => {
    addDesign();
    addDesign();
    useProjectStore.setState({
      nodes: store().nodes.map((node) => ({ ...node, selected: true })),
      editingLabelId: null,
    });

    press('d', canvas(), { mod: true });
    expect(store().nodes).toHaveLength(4);
    press('d', canvas(), { mod: true });
    expect(store().nodes).toHaveLength(6);

    press('z', canvas(), { mod: true });
    expect(store().nodes).toHaveLength(4);
    press('z', canvas(), { mod: true });
    expect(store().nodes).toHaveLength(2);
  });

  it('ignores element nudges, Escape and Delete from panel and dialog controls', () => {
    const { nodeId, ids } = editDesignWithTwoElements();
    store().setSelectedElements([ids[0]!]);
    const x = frameX(nodeId, ids[0]!);

    press('ArrowRight', panelButton());
    press('Escape', dialogButton());
    press('Backspace', modalButton());

    expect(frameX(nodeId, ids[0]!)).toBe(x);
    expect(store().selectedElementIds).toEqual([ids[0]]);
    expect(store().editingLabelId).toBe(nodeId);
    expect(store().nodes[0]!.data.elements).toHaveLength(2);

    press('ArrowRight', canvas());
    expect(frameX(nodeId, ids[0]!)).toBeCloseTo(x + 0.5, 10);
  });

  it('keeps undo, redo and duplicate available from a focused panel control', () => {
    const nodeId = addDesign();
    selectDesign(nodeId);

    expect(press('d', panelButton(), { mod: true }).defaultPrevented).toBe(true);
    expect(store().nodes).toHaveLength(2);

    press('z', panelButton(), { mod: true });
    expect(store().nodes).toHaveLength(1);

    press('z', dialogButton(), { mod: true, shift: true });
    expect(store().nodes).toHaveLength(2);
  });
});

describe('select all elements', () => {
  it('leaves hidden elements out, since the Layers list is where they are reached', () => {
    const { nodeId, ids } = editDesignWithTwoElements();
    store().toggleElementsHidden(nodeId, [ids[1]!]);

    expect(press('a', canvas(), { mod: true }).defaultPrevented).toBe(true);
    expect(store().selectedElementIds).toEqual([ids[0]]);
  });

  it('selects every element when none is hidden', () => {
    const { ids } = editDesignWithTwoElements();

    press('a', canvas(), { mod: true });
    expect(store().selectedElementIds).toEqual(ids);
  });
});

describe('select all designs', () => {
  const selected = () =>
    store()
      .nodes.filter((node) => node.selected)
      .map((node) => node.id);

  it('selects every design instead of the page text outside editing', () => {
    const first = addDesign();
    const second = addDesign();
    selectDesign(first);
    const depth = store().past.length;
    const dirty = store().dirty;

    expect(press('a', canvas(), { mod: true }).defaultPrevented).toBe(true);
    expect(selected()).toEqual([first, second]);
    expect(store().editingLabelId).toBeNull();
    expect(store().past).toHaveLength(depth);
    expect(store().dirty).toBe(dirty);

    // From a panel control too, like the element shortcut.
    store().applyNodes(
      store().nodes.map((node) => ({ ...node, selected: node.id === second })),
      false,
    );
    expect(selected()).toEqual([second]);
    press('a', panelButton(), { mod: true });
    expect(selected()).toEqual([first, second]);
  });

  it('leaves the keys alone without designs, with Shift or while typing', () => {
    expect(press('a', canvas(), { mod: true }).defaultPrevented).toBe(false);

    const nodeId = addDesign();
    selectDesign(nodeId);
    addDesign();
    const shift = press('A', canvas(), { mod: true, shift: true });
    expect(shift.defaultPrevented).toBe(false);
    const typing = press('a', new FakeElement('INPUT'), { mod: true });
    expect(typing.defaultPrevented).toBe(false);
    expect(selected()).toEqual([nodeId]);
  });
});

describe('letter shortcuts on a non-Latin layout', () => {
  // An Arabic layout on Windows reports the Arabic letter with Ctrl held.
  const arabic = (key: string, code: string, modifiers: { shift?: boolean | undefined } = {}) =>
    press(key, canvas(), { ctrl: true, code, ...modifiers });

  const elementCount = () => store().nodes[0]!.data.elements.length;

  it("duplicates, undoes and redoes by the key's position", () => {
    const { ids } = editDesignWithTwoElements();
    store().setSelectedElements([ids[0]!]);

    expect(arabic('ي', 'KeyD').defaultPrevented).toBe(true);
    expect(elementCount()).toBe(3);
    expect(arabic('ئ', 'KeyZ').defaultPrevented).toBe(true);
    expect(elementCount()).toBe(2);
    arabic('~', 'KeyZ', { shift: true });
    expect(elementCount()).toBe(3);
    arabic('ئ', 'KeyZ');
    expect(arabic('غ', 'KeyY').defaultPrevented).toBe(true);
    expect(elementCount()).toBe(3);
  });

  it('copies, cuts and pastes elements', () => {
    const { nodeId, ids } = editDesignWithTwoElements();
    store().setSelectedElements([ids[0]!]);

    expect(arabic('ؤ', 'KeyC').defaultPrevented).toBe(true);
    expect(hasElementsOnClipboard(runtime)).toBe(true);
    expect(arabic('ر', 'KeyV').defaultPrevented).toBe(true);
    expect(elementCount()).toBe(3);

    store().setSelectedElements([ids[1]!]);
    expect(arabic('ء', 'KeyX').defaultPrevented).toBe(true);
    expect(
      store()
        .nodes.find((node) => node.id === nodeId)
        ?.data.elements.map((element) => element.id),
    ).not.toContain(ids[1]);
  });

  it('locks, hides and selects every element', () => {
    const { nodeId, ids } = editDesignWithTwoElements();
    const element = (id: string) =>
      store()
        .nodes.find((node) => node.id === nodeId)
        ?.data.elements.find((entry) => entry.id === id);
    store().setSelectedElements([ids[0]!]);

    arabic('م', 'KeyL');
    expect(element(ids[0]!)?.locked).toBe(true);
    arabic('أ', 'KeyH', { shift: true });
    expect(element(ids[0]!)?.hidden).toBe(true);

    store().toggleElementsHidden(nodeId, [ids[0]!]);
    store().setSelectedElements([]);
    expect(arabic('ش', 'KeyA').defaultPrevented).toBe(true);
    expect(store().selectedElementIds).toEqual(ids);
  });

  it('keeps the character Option or AltGr typed', () => {
    const { ids } = editDesignWithTwoElements();
    store().setSelectedElements([ids[0]!]);
    store().duplicateElements(store().nodes[0]!.id, [ids[0]!]);

    const option = press('Ω', canvas(), { mod: true, alt: true, code: 'KeyZ' });
    expect(option.defaultPrevented).toBe(false);
    expect(elementCount()).toBe(3);

    // Ctrl+Alt+Z on a Latin layout still types z, as before.
    press('z', canvas(), { ctrl: true, alt: true, code: 'KeyZ' });
    expect(elementCount()).toBe(2);
  });
});

describe('studio letter shortcuts', () => {
  const key = (
    value: string,
    code: string,
    modifiers: Partial<Pick<KeyboardEvent, 'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey'>> = {},
  ) => ({
    key: value,
    code,
    metaKey: false,
    ctrlKey: false,
    altKey: false,
    shiftKey: false,
    ...modifiers,
  });

  it('opens Quick actions with Cmd or Ctrl+K on any layout', () => {
    expect(isPaletteShortcut(key('k', 'KeyK', { metaKey: true }))).toBe(true);
    expect(isPaletteShortcut(key('ن', 'KeyK', { ctrlKey: true }))).toBe(true);
    expect(isPaletteShortcut(key('K', 'KeyK', { ctrlKey: true }))).toBe(true);
    expect(isPaletteShortcut(key('k', 'KeyK'))).toBe(false);
    expect(isPaletteShortcut(key('˚', 'KeyK', { metaKey: true, altKey: true }))).toBe(false);
  });

  it('toggles focus mode with a bare F only', () => {
    expect(isFocusModeShortcut(key('f', 'KeyF'))).toBe(true);
    expect(isFocusModeShortcut(key('ب', 'KeyF'))).toBe(true);
    // Caps Lock types a capital without Shift.
    expect(isFocusModeShortcut(key('F', 'KeyF'))).toBe(true);
    expect(isFocusModeShortcut(key('F', 'KeyF', { shiftKey: true }))).toBe(false);
    expect(isFocusModeShortcut(key('f', 'KeyF', { metaKey: true }))).toBe(false);
    expect(isFocusModeShortcut(key('ƒ', 'KeyF', { altKey: true }))).toBe(false);
    expect(isFocusModeShortcut(key('u', 'KeyF'))).toBe(false);
  });
});

describe('Escape on the canvas', () => {
  it('clears the element selection before leaving editing', () => {
    const { nodeId, ids } = editDesignWithTwoElements();
    store().setSelectedElements(ids);

    press('Escape', canvas());
    expect(store().selectedElementIds).toEqual([]);
    expect(store().editingLabelId).toBe(nodeId);

    press('Escape', canvas());
    expect(store().editingLabelId).toBeNull();
  });
});

describe('arrow nudges', () => {
  it('coalesces repeated nudges of one selection into one undo step', () => {
    const { nodeId, ids } = editDesignWithTwoElements();
    store().setSelectedElements([ids[0]!]);
    const x = frameX(nodeId, ids[0]!);
    vi.spyOn(Date, 'now').mockReturnValue(50_000);

    press('ArrowRight', canvas());
    press('ArrowRight', canvas());
    press('ArrowRight', canvas(), { shift: true });
    expect(frameX(nodeId, ids[0]!)).toBeCloseTo(x + 6, 10);

    store().undo();
    expect(frameX(nodeId, ids[0]!)).toBeCloseTo(x, 10);
  });

  it('starts a new undo step when the nudged selection changes', () => {
    const { nodeId, ids } = editDesignWithTwoElements();
    const [first, second] = ids;
    const firstX = frameX(nodeId, first!);
    const secondX = frameX(nodeId, second!);
    vi.spyOn(Date, 'now').mockReturnValue(50_000);

    store().setSelectedElements([first!]);
    press('ArrowRight', canvas());
    store().setSelectedElements([second!]);
    press('ArrowRight', canvas());

    store().undo();
    expect(frameX(nodeId, first!)).toBeCloseTo(firstX + 0.5, 10);
    expect(frameX(nodeId, second!)).toBeCloseTo(secondX, 10);

    store().undo();
    expect(frameX(nodeId, first!)).toBeCloseTo(firstX, 10);
  });
});

describe('copy and paste style', () => {
  function elementById<T>(nodeId: string, id: string): T {
    const element = store()
      .nodes.find((node) => node.id === nodeId)
      ?.data.elements.find((entry) => entry.id === id);
    if (!element) throw new Error(`missing element ${id}`);
    return element as T;
  }

  it('reads the letter from the physical key when Option or a layout changes it', () => {
    expect(shortcutLetter({ key: 'ç', code: 'KeyC' })).toBe('c');
    expect(shortcutLetter({ key: '√', code: 'KeyV' })).toBe('v');
    expect(shortcutLetter({ key: 'ؤ', code: 'KeyC' })).toBe('c');
    expect(shortcutLetter({ key: 'C', code: 'KeyC' })).toBe('c');
    expect(shortcutLetter({ key: 'j', code: 'KeyC' })).toBe('j');
    expect(shortcutLetter({ key: '[', code: 'BracketLeft' })).toBe('[');
  });

  it('copies with ⌥⌘C and pastes with ⌥⌘V as one undo step on macOS', () => {
    const { nodeId, ids } = editDesignWithTwoElements();
    const [textId, priceId] = ids;
    store().updateElementStyle(nodeId, textId!, {
      color: '#e11d48',
      fontToken: 'oswald',
    });
    store().setSelectedElements([textId!]);

    const copy = press('ç', canvas(), { mod: true, alt: true, code: 'KeyC' });
    expect(copy.defaultPrevented).toBe(true);
    expect(styleOnClipboard()?.typography?.color).toBe('#e11d48');
    expect(hasElementsOnClipboard(runtime)).toBe(false);

    store().setSelectedElements([priceId!]);
    const before = elementById<PriceElement>(nodeId, priceId!);
    const depth = store().past.length;
    const paste = press('√', canvas(), { mod: true, alt: true, code: 'KeyV' });
    expect(paste.defaultPrevented).toBe(true);
    const after = elementById<PriceElement>(nodeId, priceId!);
    expect(after.style.color).toBe('#e11d48');
    expect(after.style.fontToken).toBe('oswald');
    expect(after.style.currencyDisplay).toBe(before.style.currencyDisplay);
    expect(store().past).toHaveLength(depth + 1);
    expect(store().nodes[0]!.data.elements).toHaveLength(2);

    store().undo();
    expect(elementById<PriceElement>(nodeId, priceId!).style).toEqual(before.style);
  });

  it('uses Ctrl+Alt+C and V elsewhere without copying or pasting elements', () => {
    const { nodeId, ids } = editDesignWithTwoElements();
    store().updateElementStyle(nodeId, ids[1]!, { color: '#0b57d0' });
    store().setSelectedElements([ids[1]!]);

    press('c', canvas(), { ctrl: true, alt: true, code: 'KeyC' });
    expect(hasElementsOnClipboard(runtime)).toBe(false);
    expect(styleOnClipboard()?.sourceType).toBe('price');

    store().setSelectedElements(ids);
    press('v', canvas(), { ctrl: true, alt: true, code: 'KeyV' });
    expect(store().nodes[0]!.data.elements).toHaveLength(2);
    expect(elementById<TextElement>(nodeId, ids[0]!).style.color).toBe('#0b57d0');
  });

  it('works from a focused panel button but never from a text field', () => {
    const { ids } = editDesignWithTwoElements();
    store().setSelectedElements([ids[0]!]);

    const typing = press('ç', new FakeElement('INPUT'), {
      mod: true,
      alt: true,
      code: 'KeyC',
    });
    expect(typing.defaultPrevented).toBe(false);
    expect(styleOnClipboard()).toBeNull();

    press('ç', panelButton(), { mod: true, alt: true, code: 'KeyC' });
    expect(styleOnClipboard()?.sourceType).toBe('text');
  });

  it('leaves the keys alone when there is nothing to copy or paste', () => {
    const { ids } = editDesignWithTwoElements();

    store().setSelectedElements(ids);
    const many = press('ç', canvas(), { mod: true, alt: true, code: 'KeyC' });
    expect(many.defaultPrevented).toBe(false);
    expect(styleOnClipboard()).toBeNull();

    const empty = press('√', canvas(), { mod: true, alt: true, code: 'KeyV' });
    expect(empty.defaultPrevented).toBe(false);

    store().setSelectedElements([ids[0]!]);
    press('ç', canvas(), { mod: true, alt: true, code: 'KeyC' });
    store().setSelectedElements([]);
    const depth = store().past.length;
    const unselected = press('√', canvas(), {
      mod: true,
      alt: true,
      code: 'KeyV',
    });
    expect(unselected.defaultPrevented).toBe(false);
    expect(store().past).toHaveLength(depth);
  });

  it('keeps plain copy and Shift variants out of the style clipboard', () => {
    const { ids } = editDesignWithTwoElements();
    store().setSelectedElements([ids[0]!]);

    press('c', canvas(), { mod: true, code: 'KeyC' });
    expect(hasElementsOnClipboard(runtime)).toBe(true);
    expect(styleOnClipboard()).toBeNull();

    press('Ç', canvas(), { mod: true, alt: true, shift: true, code: 'KeyC' });
    expect(styleOnClipboard()).toBeNull();
  });
});

describe('Tab on the canvas', () => {
  function editDesignWithThree() {
    const nodeId = addDesign();
    const elements = (['text', 'price', 'shape'] as const).map((type) =>
      createElement(type, { labelWidthMm: 60, labelHeightMm: 30 }),
    );
    store().addElements(nodeId, elements);
    store().setEditingLabel(nodeId);
    const [back, middle, front] = elements.map((element) => element.id);
    return { nodeId, back, middle, front };
  }

  it('cycles the selection from the front of the stack and wraps', () => {
    const { back, middle, front } = editDesignWithThree();

    const first = press('Tab', canvas());
    expect(first.defaultPrevented).toBe(true);
    expect(store().selectedElementIds).toEqual([front]);
    press('Tab', canvas());
    expect(store().selectedElementIds).toEqual([middle]);
    press('Tab', new FakeElement('BODY'));
    expect(store().selectedElementIds).toEqual([back]);
    press('Tab', canvas());
    expect(store().selectedElementIds).toEqual([front]);

    press('Tab', canvas(), { shift: true });
    expect(store().selectedElementIds).toEqual([back]);
    press('Tab', canvas(), { shift: true });
    expect(store().selectedElementIds).toEqual([middle]);
  });

  it('leaves Tab to the page after a press on plain panel text', () => {
    const { middle, front } = editDesignWithThree();
    store().setSelectedElements([front!]);
    const panelText = new FakeElement(
      'P',
      {},
      new FakeElement('DIV', { className: 'editor__panel' }),
    );

    noteInteractionTarget(panelText as unknown as EventTarget);
    expect(press('Tab', new FakeElement('BODY')).defaultPrevented).toBe(false);
    expect(store().selectedElementIds).toEqual([front]);

    noteInteractionTarget(canvas() as unknown as EventTarget);
    expect(press('Tab', new FakeElement('BODY')).defaultPrevented).toBe(true);
    expect(store().selectedElementIds).toEqual([middle]);

    noteInteractionTarget(panelButton() as unknown as EventTarget);
    expect(press('Tab', new FakeElement('HTML')).defaultPrevented).toBe(false);
  });

  it('skips hidden elements and adds no history', () => {
    const { nodeId, back, middle, front } = editDesignWithThree();
    store().toggleElementsHidden(nodeId, [middle!]);
    const depth = store().past.length;

    press('Tab', canvas());
    press('Tab', canvas());
    expect(store().selectedElementIds).toEqual([back]);
    press('Tab', canvas());
    expect(store().selectedElementIds).toEqual([front]);
    expect(store().past).toHaveLength(depth);
  });

  it('keeps native Tab in panels, dialogs, inputs, the toolbar and outside editing', () => {
    const { nodeId, front } = editDesignWithThree();
    store().setSelectedElements([front!]);
    const toolbarButton = new FakeElement(
      'BUTTON',
      {},
      new FakeElement('DIV', { className: 'toolbar' }),
    );

    for (const target of [
      panelButton(),
      dialogButton(),
      modalButton(),
      new FakeElement('INPUT', {}, canvas()),
      toolbarButton,
    ]) {
      expect(press('Tab', target).defaultPrevented).toBe(false);
    }
    expect(press('Tab', canvas(), { mod: true }).defaultPrevented).toBe(false);
    expect(store().selectedElementIds).toEqual([front]);

    store().toggleElementsHidden(nodeId, [
      ...store().nodes[0]!.data.elements.map((element) => element.id),
    ]);
    expect(press('Tab', canvas()).defaultPrevented).toBe(false);

    store().setEditingLabel(null);
    expect(press('Tab', canvas()).defaultPrevented).toBe(false);
  });

  it('cycles from the inline text editor, which Tab must not escape', () => {
    // The textarea swallows the keydown, so it calls the cycle itself; without
    // that, native Tab hands focus to React Flow's zoom buttons.
    const { back, middle, front } = editDesignWithThree();
    store().setSelectedElements([front!]);

    expect(cycleCanvasSelection(1)).toBe(true);
    expect(store().selectedElementIds).toEqual([middle]);
    expect(cycleCanvasSelection(-1)).toBe(true);
    expect(store().selectedElementIds).toEqual([front]);
    expect(cycleCanvasSelection(-1)).toBe(true);
    expect(store().selectedElementIds).toEqual([back]);
  });

  it('reports nothing to cycle outside a design or with every layer hidden', () => {
    const { nodeId, front } = editDesignWithThree();
    store().setSelectedElements([front!]);
    store().toggleElementsHidden(nodeId, [
      ...store().nodes[0]!.data.elements.map((element) => element.id),
    ]);
    expect(cycleCanvasSelection(1)).toBe(false);
    expect(store().selectedElementIds).toEqual([front]);

    store().setEditingLabel(null);
    expect(cycleCanvasSelection(1)).toBe(false);
  });
});

describe('layer shortcuts on the canvas', () => {
  function editDesignWithThree() {
    const nodeId = addDesign();
    const elements = (['text', 'price', 'shape'] as const).map((type) =>
      createElement(type, { labelWidthMm: 60, labelHeightMm: 30 }),
    );
    store().addElements(nodeId, elements);
    store().setEditingLabel(nodeId);
    return { nodeId, ids: elements.map((element) => element.id) };
  }

  const order = (nodeId: string) =>
    store()
      .nodes.find((node) => node.id === nodeId)
      ?.data.elements.map((element) => element.id);

  it('steps the selection through the stack with Alt+Up and Alt+Down', () => {
    const { nodeId, ids } = editDesignWithThree();
    const [back, middle, front] = ids;
    store().setSelectedElements([back!]);
    const x = frameX(nodeId, back!);
    const depth = store().past.length;

    expect(press('ArrowUp', canvas(), { alt: true }).defaultPrevented).toBe(true);
    expect(order(nodeId)).toEqual([middle, back, front]);
    expect(frameX(nodeId, back!)).toBe(x);
    press('ArrowUp', canvas(), { alt: true });
    expect(order(nodeId)).toEqual([middle, front, back]);
    expect(store().past).toHaveLength(depth + 2);

    press('ArrowUp', canvas(), { alt: true });
    expect(store().past).toHaveLength(depth + 2);

    press('ArrowDown', canvas(), { alt: true });
    expect(order(nodeId)).toEqual([middle, back, front]);
    store().undo();
    expect(order(nodeId)).toEqual([middle, front, back]);
  });

  it('brings to front and sends to back with the advertised ⌘] and ⌘[', () => {
    const { nodeId, ids } = editDesignWithThree();
    const [back, middle, front] = ids;
    store().setSelectedElements([back!]);

    expect(press(']', canvas(), { mod: true, code: 'BracketRight' }).defaultPrevented).toBe(true);
    expect(order(nodeId)).toEqual([middle, front, back]);
    expect(press('[', canvas(), { ctrl: true, code: 'BracketLeft' }).defaultPrevented).toBe(true);
    expect(order(nodeId)).toEqual([back, middle, front]);

    // Without the modifier a bracket still moves one step.
    press(']', canvas(), { code: 'BracketRight' });
    expect(order(nodeId)).toEqual([middle, back, front]);

    // With nothing selected the keys stay with the browser.
    store().setSelectedElements([]);
    expect(press('[', canvas(), { mod: true, code: 'BracketLeft' }).defaultPrevented).toBe(false);
  });

  it('leaves Alt+arrows in panels to the focused control', () => {
    const { nodeId, ids } = editDesignWithThree();
    store().setSelectedElements([ids[0]!]);
    expect(press('ArrowUp', panelButton(), { alt: true }).defaultPrevented).toBe(false);
    expect(order(nodeId)).toEqual(ids);
  });
});
