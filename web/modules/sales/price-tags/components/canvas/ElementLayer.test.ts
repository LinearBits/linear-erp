import { readStudioCss } from '../../test/studioCss';
import { createElement, isValidElement, type ReactElement, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { ReactFlowProvider } from '@xyflow/react';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import { RuntimeProvider } from '@/lib/runtime/RuntimeContext';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  ElementLayer,
  cloneDragBase,
  elementReadout,
  handleCursor,
  duplicateDragReady,
  framesAtBase,
  lockMenuTitles,
  selectionAfterFocus,
  selectionAfterPointerDown,
  shiftPressSelection,
  showsTransformHandles,
  snapBypassed,
  snapCandidateFrames,
  stackMenuItems,
} from './ElementLayer';
import { createElement as createLabelElement } from '../../lib/elementFactory';
import {
  RESIZE_HANDLES,
  moveGroupWithModifiers,
  snapTargets,
  snapThresholdMm,
} from '../../lib/snapping';
import { MM_TO_PX } from '../../lib/units';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import type { Frame, LabelElement } from '../../lib/types';
import { detectShortcutPlatform, formatShortcut } from '../editor/editorChrome';
import { selectionTarget } from '../editor/selectionCommands';
import { lockedDeleteTitle } from '../inspector/inspectorMath';
import { activeContextMenu, closeContextMenu } from './ContextMenu';

const LABEL_W = 210;
const LABEL_H = 297;

describe('selectionAfterPointerDown', () => {
  const group = ['headline', 'price', 'badge'];

  it('replaces the selection on a plain click outside it', () => {
    expect(selectionAfterPointerDown(group, 'logo', false)).toEqual(['logo']);
  });

  it('keeps the whole group on a plain click inside it', () => {
    expect(selectionAfterPointerDown(group, 'price', false)).toEqual(group);
  });

  it('adds an unselected element on shift-click', () => {
    expect(selectionAfterPointerDown(group, 'logo', true)).toEqual([...group, 'logo']);
  });

  it('drops only the shift-clicked member', () => {
    expect(selectionAfterPointerDown(group, 'price', true)).toEqual(['headline', 'badge']);
  });
});

describe('shiftPressSelection', () => {
  const group = ['headline', 'price', 'badge'];

  it('applies a plain press straight away', () => {
    expect(shiftPressSelection(group, 'logo', false)).toEqual({
      now: ['logo'],
      onClick: null,
    });
  });

  it('adds an unselected element straight away so ⇧Drag moves the group', () => {
    expect(shiftPressSelection(group, 'logo', true)).toEqual({
      now: [...group, 'logo'],
      onClick: null,
    });
  });

  it('keeps a member selected during the press and drops it on release', () => {
    expect(shiftPressSelection(group, 'price', true)).toEqual({
      now: group,
      onClick: ['headline', 'badge'],
    });
  });

  it('leaves a lone element draggable under ⇧, emptying only on a click', () => {
    expect(shiftPressSelection(['price'], 'price', true)).toEqual({
      now: ['price'],
      onClick: [],
    });
  });

  it('gives the press a selection every drag can use', () => {
    // Whatever the modifier, the press always leaves something to drag.
    for (const ids of [group, ['price'], []])
      for (const shiftKey of [true, false])
        expect(shiftPressSelection(ids, 'price', shiftKey).now).toContain('price');
  });
});

describe('selectionAfterFocus', () => {
  const group = ['headline', 'price', 'badge'];

  it('leaves the group alone when shift-click drops a member', () => {
    const afterDown = selectionAfterPointerDown(group, 'price', true);
    // The dropped hit box still takes pointer focus right after pointerdown.
    const afterFocus = selectionAfterFocus(afterDown, 'price', false);

    expect(afterFocus).toBeNull();
    expect(afterFocus ?? afterDown).toEqual(['headline', 'badge']);
  });

  it('leaves the group alone when a plain click lands on a member', () => {
    const afterDown = selectionAfterPointerDown(group, 'price', false);

    expect(selectionAfterFocus(afterDown, 'price', false)).toBeNull();
  });

  it('never rewrites the selection from a pointer focus', () => {
    expect(selectionAfterFocus(group, 'logo', false)).toBeNull();
  });

  it('selects the element that keyboard focus reaches', () => {
    expect(selectionAfterFocus(group, 'logo', true)).toEqual(['logo']);
  });

  it('keeps a multi-selection when keyboard focus lands on a member', () => {
    expect(selectionAfterFocus(group, 'price', true)).toBeNull();
  });
});

describe('element accessible names', () => {
  const size = { labelWidthMm: LABEL_W, labelHeightMm: LABEL_H };
  const named = (element: LabelElement, name: string): LabelElement => ({
    ...element,
    name,
  });

  const hitLabels = (elements: LabelElement[]): string[] => {
    const markup = renderToStaticMarkup(
      createElement(
        ReactFlowProvider,
        null,
        createElement(ElementLayer, {
          nodeId: 'design',
          data: {
            name: 'Flyer',
            templateId: null,
            size: { widthMm: LABEL_W, heightMm: LABEL_H, sizeId: 'sign-a4' },
            productId: null,
            background: { fill: '#ffffff' },
            elements,
          },
        }),
      ),
    );
    return [...markup.matchAll(/aria-label="([^"]*)"/g)].map((match) => match[1]!);
  };

  it('reads template slug names as words and keeps typed names', () => {
    expect(
      hitLabels([
        named(createLabelElement('price', size), 'price'),
        {
          ...named(createLabelElement('shape', size), 'discount-burst'),
          locked: true,
        },
        named(createLabelElement('image', size), 'Product photo'),
      ]),
    ).toEqual(['Price element', 'Discount burst element, locked', 'Product photo element']);
  });

  it('falls back to the type or the text when an element has no name', () => {
    const text = createLabelElement('text', size);
    expect(
      hitLabels([
        named(createLabelElement('barcode', size), ''),
        { ...named(text, '  '), content: 'Fresh bread' } as LabelElement,
      ]),
    ).toEqual(['Barcode element', 'Fresh bread element']);
  });
});

describe('handleCursor', () => {
  const cursors = (rotationDeg: number | undefined) =>
    RESIZE_HANDLES.map((handle) => handleCursor(handle, rotationDeg));

  it('points the way each handle stretches after a rotation', () => {
    // RESIZE_HANDLES runs nw, n, ne, e, se, s, sw, w.
    expect(cursors(undefined)).toEqual([
      'nwse-resize',
      'ns-resize',
      'nesw-resize',
      'ew-resize',
      'nwse-resize',
      'ns-resize',
      'nesw-resize',
      'ew-resize',
    ]);
    expect(cursors(90)).toEqual([
      'nesw-resize',
      'ew-resize',
      'nwse-resize',
      'ns-resize',
      'nesw-resize',
      'ew-resize',
      'nwse-resize',
      'ns-resize',
    ]);
    expect(cursors(45).slice(0, 2)).toEqual(['ns-resize', 'nesw-resize']);
    expect(cursors(-90)).toEqual(cursors(270));
  });
});

describe('handle grab slop', () => {
  const css = readStudioCss('src/modules/sales/price-tags/components/canvas/canvas.css');
  const slop = (selector: string) =>
    new RegExp(`\\.element-layer__handle\\[data-handle${selector}\\]::after\\s*{([^}]*)}`).exec(
      css,
    )?.[1] ?? '';

  it("reaches outwards only, so a small element's body still drags", () => {
    expect(slop('\\^="n"')).toMatch(/^\s*bottom:\s*50%;\s*$/);
    expect(slop('\\^="s"')).toMatch(/^\s*top:\s*50%;\s*$/);
    expect(slop('\\*="e"')).toMatch(/^\s*left:\s*50%;\s*$/);
    expect(slop('\\*="w"')).toMatch(/^\s*right:\s*50%;\s*$/);
  });

  it('stops growing past 8 screen px when zoomed in', () => {
    expect(css).toMatch(
      /\.element-layer__handle::after,\s*\.canvas-workspace \.element-layer__rotate::after\s*{\s*inset:\s*max\(-8px, calc\(-8px \/ var\(--canvas-zoom, 1\)\)\);/,
    );
  });
});

describe('rule-hidden hit boxes', () => {
  const size = { labelWidthMm: LABEL_W, labelHeightMm: LABEL_H };

  it('marks elements a showWhen rule hides and says so to screen readers', () => {
    const burst = {
      ...createLabelElement('shape', size),
      name: 'Sale burst',
      showWhen: { when: 'onSale' },
    } as LabelElement;
    const price = { ...createLabelElement('price', size), name: 'Price' };
    const markup = renderToStaticMarkup(
      createElement(
        ReactFlowProvider,
        null,
        createElement(ElementLayer, {
          nodeId: 'design',
          ruleHiddenIds: [burst.id],
          data: {
            name: 'Tag',
            templateId: null,
            size: { widthMm: LABEL_W, heightMm: LABEL_H, sizeId: null },
            productId: 'p1',
            background: { fill: '#ffffff' },
            elements: [burst, price],
          },
        }),
      ),
    );
    expect(markup.match(/is-rule-off/g)).toHaveLength(1);
    expect(markup).toContain('aria-label="Sale burst element, not printed for this product"');
    expect(markup).toContain('aria-label="Price element"');
  });
});

describe('showsTransformHandles', () => {
  const free = { locked: undefined };
  const locked = { locked: true };

  it('shows them on a single unlocked selection', () => {
    expect(showsTransformHandles(free, true, 1)).toBe(true);
  });

  it('hides them on an unselected element', () => {
    expect(showsTransformHandles(free, false, 1)).toBe(false);
  });

  it('hides them on a locked element', () => {
    expect(showsTransformHandles(locked, true, 1)).toBe(false);
  });

  it('hides them across a multi-selection, where they cover its centre', () => {
    // A stacked badge puts one element's bottom-middle handle and the next
    // element's top-middle handle exactly on the group's centre.
    expect(showsTransformHandles(free, true, 3)).toBe(false);
  });
});

describe('snapCandidateFrames', () => {
  const size = { labelWidthMm: 60, labelHeightMm: 30 };
  const at = (element: LabelElement, xMm: number): LabelElement => ({
    ...element,
    frame: { ...element.frame, xMm },
  });

  it('offers visible bystanders but never hidden or moving elements', () => {
    const moving = at(createLabelElement('text', size), 1);
    const visible = at(createLabelElement('shape', size), 5);
    const locked = {
      ...at(createLabelElement('price', size), 9),
      locked: true,
    };
    const hidden = {
      ...at(createLabelElement('image', size), 13.3),
      hidden: true,
    };

    expect(
      snapCandidateFrames([moving, visible, locked, hidden], new Set([moving.id])).map(
        (frame) => frame.xMm,
      ),
    ).toEqual([5, 9]);
  });
});

describe('snapBypassed', () => {
  it('turns snapping off while Cmd or Ctrl is held', () => {
    expect(snapBypassed({ metaKey: true, ctrlKey: false })).toBe(true);
    expect(snapBypassed({ metaKey: false, ctrlKey: true })).toBe(true);
    expect(snapBypassed({ metaKey: false, ctrlKey: false })).toBe(false);
  });
});

describe('cloneDragBase', () => {
  const size = { labelWidthMm: 60, labelHeightMm: 30 };
  const [a, b, c] = (['text', 'shape', 'price'] as const).map((type) =>
    createLabelElement(type, size),
  );
  const base = (ids: string[]) =>
    new Map<string, Frame>(
      [a, b, c]
        .filter((element) => ids.includes(element!.id))
        .map((element) => [element!.id, element!.frame]),
    );

  it('pairs moving originals with clones in document order', () => {
    const moving = new Map<string, Frame>([
      [c!.id, c!.frame],
      [a!.id, a!.frame],
    ]);
    expect([...cloneDragBase([a!, b!, c!], moving, ['a2', 'c2'])]).toEqual([
      [a!.id, 'a2'],
      [c!.id, 'c2'],
    ]);
  });

  it('drops originals that got no clone', () => {
    expect([...cloneDragBase([a!, b!, c!], base([a!.id, b!.id]), ['a2'])]).toEqual([[a!.id, 'a2']]);
    expect(cloneDragBase([a!, b!, c!], base([b!.id]), []).size).toBe(0);
  });
});

describe('Alt-drag duplicate', () => {
  const zoom = 1.6;
  const px = (value: number) => value / (MM_TO_PX * zoom);
  const original: Frame = { xMm: 4, yMm: 4, wMm: 10, hMm: 10 };
  const bystander: Frame = { xMm: 30, yMm: 20, wMm: 8, hMm: 8 };
  // An Alt-drag snaps to the originals it leaves behind.
  const snap = {
    targets: snapTargets([original, bystander], 60, 40),
    thresholdMm: snapThresholdMm(zoom),
  };
  const step = (dxPx: number, dyPx: number, snapping = true) => {
    const travel = { dxMm: px(dxPx), dyMm: px(dyPx) };
    return {
      travel,
      step: moveGroupWithModifiers(
        [original],
        original,
        travel.dxMm,
        travel.dyMm,
        { snap: snapping ? snap : null },
        60,
        40,
      ),
    };
  };

  it('makes no copy for a drag released inside the snap reach', () => {
    for (const [dx, dy] of [
      [5, 0],
      [3, 3],
      [0, -5.5],
    ]) {
      const move = step(dx!, dy!);
      expect(duplicateDragReady(move.travel, move.step, zoom)).toBe(false);
    }
  });

  it('copies once the snapped move leaves the original', () => {
    const move = step(12, 0);
    expect(duplicateDragReady(move.travel, move.step, zoom)).toBe(true);
  });

  it('still ignores a stray Alt-click when snapping is bypassed', () => {
    const jitter = step(2, 0, false);
    expect(duplicateDragReady(jitter.travel, jitter.step, zoom)).toBe(false);
    const drag = step(5, 0, false);
    expect(duplicateDragReady(drag.travel, drag.step, zoom)).toBe(true);
  });

  it('recognises copies that ended back on their start', () => {
    const size = { labelWidthMm: 60, labelHeightMm: 30 };
    const copy = createLabelElement('shape', size);
    const base = new Map([[copy.id, { ...copy.frame }]]);

    expect(framesAtBase([copy], base)).toBe(true);
    expect(
      framesAtBase([{ ...copy, frame: { ...copy.frame, xMm: copy.frame.xMm + 1e-12 } }], base),
    ).toBe(true);
    expect(
      framesAtBase([{ ...copy, frame: { ...copy.frame, yMm: copy.frame.yMm + 0.2 } }], base),
    ).toBe(false);
    expect(framesAtBase([], base)).toBe(false);
  });
});

describe('stackMenuItems', () => {
  const store = () => useProjectStore.getState();
  const size = { labelWidthMm: 60, labelHeightMm: 30 };
  let nodeId = '';
  let ids: string[] = [];

  beforeEach(() => {
    store().loadDoc(emptyDoc('Stack menu'));
    const elements = (['shape', 'text', 'price'] as const).map((type) =>
      createLabelElement(type, size),
    );
    nodeId = store().addLabel({
      name: 'Stack',
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements,
    });
    ids = elements.map((element) => element.id);
  });

  const items = (...selected: string[]) =>
    stackMenuItems(
      selectionTarget(
        nodeId,
        store().nodes.find((node) => node.id === nodeId)?.data.elements ?? [],
        selected,
      ),
    );
  const order = () =>
    store()
      .nodes.find((node) => node.id === nodeId)
      ?.data.elements.map((element) => element.id);

  it('offers one-step moves beside front and back, with the Layers keys', () => {
    const menu = items(ids[1]!);
    const platform = detectShortcutPlatform();
    expect(menu.map(({ label, hint, disabled }) => [label, hint, disabled])).toEqual([
      ['Bring to front', formatShortcut('mod+]', platform), false],
      ['Bring forward', formatShortcut('alt+up', platform), false],
      ['Send backward', formatShortcut('alt+down', platform), false],
      ['Send to back', formatShortcut('mod+[', platform), false],
    ]);
    expect(menu[0]!.dividerBefore).toBe(true);
  });

  it('steps the selection one place per choice', () => {
    const [back, middle, front] = ids;
    items(back!)[1]!.onSelect();
    expect(order()).toEqual([middle, back, front]);
    items(back!)[2]!.onSelect();
    expect(order()).toEqual([back, middle, front]);
    items(middle!)[0]!.onSelect();
    expect(order()).toEqual([back, front, middle]);
    items(middle!)[3]!.onSelect();
    expect(order()).toEqual([middle, back, front]);
  });

  it('disables the moves the stack has no room for, with a reason', () => {
    const atFront = items(ids[2]!);
    expect(atFront.map((item) => item.disabled)).toEqual([true, true, false, false]);
    expect(atFront[1]!.title).toBe('Already at the front');
    const atBack = items(ids[0]!, ids[1]!);
    expect(atBack.map((item) => item.disabled)).toEqual([false, false, true, true]);
    expect(atBack[2]!.title).toBe('Already at the back');
  });

  it('steps past hidden layers, and says when only hidden ones remain', () => {
    const [back, middle, front] = ids;
    store().toggleElementsHidden(nodeId, [middle!]);
    items(back!)[1]!.onSelect();
    expect(order()).toEqual([middle, front, back]);

    // Only the hidden middle is behind front now.
    expect(items(front!)[2]).toMatchObject({
      disabled: true,
      title: 'Only hidden elements are behind',
    });
    expect(items(front!)[3]!.disabled).toBe(false);

    // And only a hidden element is in front of it once back is hidden too.
    store().toggleElementsHidden(nodeId, [back!]);
    expect(items(front!)[1]).toMatchObject({
      disabled: true,
      title: 'Only hidden elements are in front',
    });
    expect(items(front!)[0]!.disabled).toBe(false);
    expect(items(back!)[1]).toMatchObject({
      disabled: true,
      title: 'Already at the front',
    });
  });
});

describe('elementReadout', () => {
  const element = {
    id: 'badge',
    frame: { xMm: 12.34, yMm: 5, wMm: 20, hMm: 8.25 },
  };
  const idle = {
    selected: true,
    selectionSize: 1,
    rotating: false,
    editingText: false,
    movingId: null,
  };

  it("shows a lone selection's size", () => {
    expect(elementReadout(element, idle)).toBe('20 × 8.25 mm');
  });

  it('shows the position of the element leading a move instead', () => {
    const moving = { ...idle, movingId: 'badge' };
    expect(elementReadout(element, moving)).toBe('X 12.34 · Y 5 mm');
    // Group moves, too, where no size chip shows.
    expect(elementReadout(element, { ...moving, selectionSize: 3 })).toBe('X 12.34 · Y 5 mm');
    expect(elementReadout(element, { ...idle, movingId: 'other' })).toBeNull();
  });

  it('stays out of the way of rotating, typing and group selections', () => {
    expect(elementReadout(element, { ...idle, selected: false })).toBeNull();
    expect(elementReadout(element, { ...idle, selectionSize: 2 })).toBeNull();
    expect(elementReadout(element, { ...idle, rotating: true })).toBeNull();
    expect(elementReadout(element, { ...idle, editingText: true })).toBeNull();
  });
});

describe('element menu lock wording', () => {
  const size = { labelWidthMm: 60, labelHeightMm: 30 };

  type HostProps = {
    'data-element-id'?: string | undefined;
    children?: ReactNode | undefined;
    onContextMenu?: ((event: unknown) => void) | undefined;
  };

  function findHit(node: ReactNode, id: string): ReactElement<HostProps> | null {
    if (Array.isArray(node)) {
      for (const child of node) {
        const found = findHit(child, id);
        if (found) return found;
      }
      return null;
    }
    if (!isValidElement<HostProps>(node)) return null;
    if (node.props['data-element-id'] === id) return node;
    return findHit(node.props.children, id);
  }

  let runtime = createAppRuntime();

  /** Right-clicks an element's hit box through the layer's real handler. */
  function menuFor(element: LabelElement) {
    runtime = createAppRuntime();
    let layer: ReactNode = null;
    const Probe = () => {
      layer = ElementLayer({
        nodeId: 'design',
        data: {
          name: 'Shelf tag',
          templateId: null,
          size: { widthMm: 60, heightMm: 30, sizeId: null },
          productId: null,
          background: { fill: '#ffffff' },
          elements: [element],
        },
      });
      return null;
    };
    renderToStaticMarkup(
      createElement(RuntimeProvider, {
        runtime,
        children: createElement(ReactFlowProvider, null, createElement(Probe)),
      }),
    );
    const hit = findHit(layer, element.id);
    if (!hit?.props.onContextMenu) throw new Error('No hit box to right-click');
    hit.props.onContextMenu({
      preventDefault: () => undefined,
      stopPropagation: () => undefined,
      clientX: 20,
      clientY: 20,
    });
    const menu = activeContextMenu(runtime);
    if (!menu) throw new Error('The element menu did not open');
    return new Map(menu.items.map((item) => [item.id, item]));
  }

  afterEach(() => closeContextMenu(runtime));

  it('talks about one locked element as it, as the inspector does', () => {
    const items = menuFor({
      ...createLabelElement('text', size),
      id: 'headline',
      locked: true,
    });
    expect(items.get('cut')).toMatchObject({
      disabled: true,
      title: lockedDeleteTitle(1),
    });
    expect(items.get('delete')).toMatchObject({
      disabled: true,
      title: 'Unlock it first — a lock also blocks deleting',
    });
    expect(items.get('lock')?.title).toBe('Make it editable on the canvas again');
    expect(items.get('hide')?.title).toBe('Hide it from the label and every export');
  });

  it('words the lock of one unlocked element the same way', () => {
    const items = menuFor({ ...createLabelElement('price', size), id: 'p' });
    expect(items.get('delete')?.disabled).toBe(false);
    expect(items.get('delete')?.title).toBeUndefined();
    expect(items.get('lock')?.title).toBe('Keep it from being moved, changed or deleted');
  });

  it('keeps talking about several elements as these', () => {
    expect(lockMenuTitles(3)).toEqual({
      locked: lockedDeleteTitle(3),
      lock: 'Keep these from being moved, changed or deleted',
      unlock: 'Make these editable on the canvas again',
      hide: 'Hide these from the label and every export',
      show: 'Show these on the label again',
    });
    expect(lockMenuTitles(1).show).toBe('Show it on the label again');
  });
});

describe('inline text editing', () => {
  type Props = Record<string, unknown> & { children?: ReactNode | undefined };

  function find(node: ReactNode, match: (props: Props) => boolean): ReactElement<Props> | null {
    if (Array.isArray(node)) {
      for (const child of node) {
        const found = find(child, match);
        if (found) return found;
      }
      return null;
    }
    if (!isValidElement<Props>(node)) return null;
    return match(node.props) ? node : find(node.props.children, match);
  }

  /** Whether the inline editor is open after `open` ran against the text's hit box. */
  function editorOpensAfter(element: LabelElement, open: (hit: Props) => void): boolean {
    let layer: ReactNode = null;
    let acted = false;
    const Probe = () => {
      layer = ElementLayer({
        nodeId: 'design',
        data: {
          name: 'Shelf tag',
          templateId: null,
          size: { widthMm: 60, heightMm: 30, sizeId: null },
          productId: null,
          background: { fill: '#ffffff' },
          elements: [element],
        },
      });
      if (!acted) {
        acted = true;
        const hit = find(layer, (props) => props['data-element-id'] === element.id);
        if (!hit) throw new Error('No hit box for the text');
        open(hit.props);
      }
      return null;
    };
    renderToStaticMarkup(createElement(ReactFlowProvider, null, createElement(Probe)));
    return find(layer, (props) => props.element === element && 'onClose' in props) !== null;
  }

  const event = { key: 'Enter', preventDefault: () => undefined, stopPropagation: () => undefined };
  const doubleClick = (hit: Props) => (hit.onDoubleClick as (e: unknown) => void)(event);
  const pressEnter = (hit: Props) => (hit.onKeyDown as (e: unknown) => void)(event);
  const text = (): LabelElement => ({
    ...createLabelElement('text', { labelWidthMm: 60, labelHeightMm: 30 }),
    id: 'headline',
  });

  beforeEach(() => useProjectStore.getState().loadDoc(emptyDoc('Inline edit test')));

  it('opens on a double-click or Enter', () => {
    expect(editorOpensAfter(text(), doubleClick)).toBe(true);
    expect(editorOpensAfter(text(), pressEnter)).toBe(true);
  });

  it('stays shut on locked text, which a lock keeps from being changed', () => {
    expect(editorOpensAfter({ ...text(), locked: true }, doubleClick)).toBe(false);
    expect(editorOpensAfter({ ...text(), locked: true }, pressEnter)).toBe(false);
  });
});
