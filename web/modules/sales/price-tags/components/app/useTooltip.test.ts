import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  TOOLTIP_DELAY_MS,
  TOOLTIP_GRACE_MS,
  createTooltipController,
  createTooltipSlot,
  placeTooltip,
  tooltipGroupProps,
  tooltipProps,
  type TooltipRect,
  type TooltipState,
} from './useTooltip';

describe('tooltipProps', () => {
  it('renders the label, and the shortcut only when there is one', () => {
    expect(renderToStaticMarkup(createElement('button', tooltipProps('Add product')))).toBe(
      '<button data-tip="Add product"></button>',
    );
    expect(
      renderToStaticMarkup(createElement('button', tooltipProps('Undo', 'mod+z', 'mac'))),
    ).toBe('<button data-tip="Undo" data-tip-shortcut="⌘Z" aria-keyshortcuts="Meta+Z"></button>');
  });

  it('writes shortcuts the way each platform does', () => {
    expect(tooltipProps('Undo', 'mod+z', 'other')).toEqual({
      'data-tip': 'Undo',
      'data-tip-shortcut': 'Ctrl+Z',
      'aria-keyshortcuts': 'Control+Z',
    });
    expect(tooltipProps('Bring forward', 'alt+up', 'mac')).toMatchObject({
      'data-tip-shortcut': '⌥↑',
      'aria-keyshortcuts': 'Alt+ArrowUp',
    });
    expect(tooltipProps('Send backward', 'alt+down', 'other')).toMatchObject({
      'data-tip-shortcut': 'Alt+↓',
      'aria-keyshortcuts': 'Alt+ArrowDown',
    });
    expect(tooltipProps('Export', 'mod+enter', 'mac')).toMatchObject({
      'data-tip-shortcut': '⌘↵',
      'aria-keyshortcuts': 'Meta+Enter',
    });
    expect(tooltipProps('Export', 'mod+enter', 'other')).toMatchObject({
      'data-tip-shortcut': 'Ctrl+Enter',
      'aria-keyshortcuts': 'Control+Enter',
    });
    expect(tooltipProps('Close', 'esc', 'mac')).toMatchObject({
      'data-tip-shortcut': 'Esc',
      'aria-keyshortcuts': 'Escape',
    });
  });

  it('names keys that have no single character', () => {
    expect(tooltipProps('Zoom in', 'plus', 'mac')).toMatchObject({
      'data-tip-shortcut': '+',
      'aria-keyshortcuts': 'Plus',
    });
    expect(tooltipProps('Zoom out', 'minus', 'other')).toMatchObject({
      'data-tip-shortcut': '−',
      'aria-keyshortcuts': '-',
    });
    expect(tooltipProps('Previous page', 'pageup', 'mac')).toMatchObject({
      'data-tip-shortcut': 'Page Up',
      'aria-keyshortcuts': 'PageUp',
    });
    expect(tooltipProps('Next page', 'pagedown', 'other')).toMatchObject({
      'data-tip-shortcut': 'Page Down',
      'aria-keyshortcuts': 'PageDown',
    });
    expect(tooltipProps('Zoom to 100%', 'shift+0', 'mac')).toMatchObject({
      'data-tip-shortcut': '⇧0',
      'aria-keyshortcuts': 'Shift+0',
    });
  });

  it('marks a group with an empty attribute', () => {
    expect(renderToStaticMarkup(createElement('header', tooltipGroupProps))).toBe(
      '<header data-tip-group=""></header>',
    );
  });
});

const rect = (left: number, top: number, width: number, height: number): TooltipRect => ({
  left,
  top,
  width,
  height,
  bottom: top + height,
});

describe('placeTooltip', () => {
  const viewport = { width: 1000, height: 700 };
  const size = { width: 100, height: 24 };

  it('centres the tooltip 8 px under its control', () => {
    expect(placeTooltip(rect(480, 10, 40, 32), size, viewport)).toEqual({
      left: 450,
      top: 50,
      side: 'bottom',
    });
  });

  it('keeps 8 px from the left and right edges', () => {
    expect(placeTooltip(rect(0, 10, 32, 32), size, viewport).left).toBe(8);
    expect(placeTooltip(rect(968, 10, 32, 32), size, viewport).left).toBe(892);
  });

  it('flips above a control near the bottom edge', () => {
    expect(placeTooltip(rect(480, 650, 40, 32), size, viewport)).toEqual({
      left: 450,
      top: 618,
      side: 'top',
    });
    // Exactly enough room below still stays below.
    expect(placeTooltip(rect(480, 628, 40, 32), size, viewport)).toEqual({
      left: 450,
      top: 668,
      side: 'bottom',
    });
  });

  it('stays on screen when neither side has room', () => {
    const tall = { width: 100, height: 400 };
    expect(placeTooltip(rect(480, 300, 40, 32), tall, viewport)).toEqual({
      left: 450,
      top: 292,
      side: 'bottom',
    });
    expect(placeTooltip(rect(480, 400, 40, 32), tall, viewport)).toEqual({
      left: 450,
      top: 8,
      side: 'top',
    });
  });
});

describe('createTooltipSlot', () => {
  it('keeps one owner and hides the one it replaces', () => {
    const slot = createTooltipSlot();
    const first = { hide: vi.fn() };
    const second = { hide: vi.fn() };
    slot.claim(first);
    slot.claim(first);
    expect(first.hide).not.toHaveBeenCalled();
    slot.claim(second);
    expect(first.hide).toHaveBeenCalledTimes(1);
    expect(slot.owner).toBe(second);
    slot.release(first);
    expect(slot.owner).toBe(second);
    slot.release(second);
    expect(slot.owner).toBeNull();
    expect(second.hide).not.toHaveBeenCalled();
  });
});

/** Just enough of an element for the controller. */
class FakeElement {
  readonly attributes = new Map<string, string>();
  isConnected = true;
  innerText = '';
  focusVisible = false;
  box: TooltipRect = rect(100, 20, 32, 32);

  constructor(
    readonly parent: FakeElement | null = null,
    attributes: Record<string, string> = {},
  ) {
    for (const [name, value] of Object.entries(attributes)) {
      this.attributes.set(name, value);
    }
  }

  getAttribute(name: string): string | null {
    return this.attributes.get(name) ?? null;
  }

  closest(selector: string): FakeElement | null {
    const name = selector.slice(1, -1);
    // eslint-disable-next-line @typescript-eslint/no-this-alias -- walks up from this element like Element.closest.
    for (let node: FakeElement | null = this; node; node = node.parent) {
      if (node.attributes.has(name)) return node;
    }
    return null;
  }

  contains(other: FakeElement | null): boolean {
    for (let node = other; node; node = node.parent) {
      if (node === this) return true;
    }
    return false;
  }

  matches(selector: string): boolean {
    return selector === ':focus-visible' && this.focusVisible;
  }

  getBoundingClientRect(): TooltipRect {
    return this.box;
  }
}

const asTarget = (element: FakeElement | null) => element as unknown as EventTarget | null;

function setup(slot = createTooltipSlot()) {
  const shown: Array<TooltipState | null> = [];
  const watched: Array<unknown> = [];
  const controller = createTooltipController(
    {
      show: (state) => shown.push(state),
      hide: () => shown.push(null),
      watch: (anchor) => watched.push(anchor),
    },
    { slot },
  );
  const page = new FakeElement();
  const hover = (element: FakeElement | null, pointerType = 'mouse') =>
    controller.pointerOver(asTarget(element), pointerType, 0);
  const visible = () => shown.at(-1) ?? null;
  return { controller, page, shown, watched, hover, visible };
}

describe('createTooltipController', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('waits before the first tooltip, then shows the label and shortcut', () => {
    const { page, hover, visible } = setup();
    const undo = new FakeElement(page, {
      'data-tip': 'Undo',
      'data-tip-shortcut': '⌘Z',
    });
    const icon = new FakeElement(undo);
    hover(icon);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS - 1);
    expect(visible()).toBeNull();
    vi.advanceTimersByTime(1);
    expect(visible()).toEqual({
      label: 'Undo',
      shortcut: '⌘Z',
      anchor: undo.box,
    });
  });

  it('cancels a pending tooltip when the pointer moves off first', () => {
    const { page, hover, shown } = setup();
    hover(new FakeElement(page, { 'data-tip': 'Undo' }));
    hover(page);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS * 2);
    expect(shown).toEqual([]);
  });

  it('shows neighbours at once, until the pointer has been away a while', () => {
    const { page, hover, visible } = setup();
    const first = new FakeElement(page, { 'data-tip': 'Bold' });
    const second = new FakeElement(page, { 'data-tip': 'Italic' });
    const third = new FakeElement(page, { 'data-tip': 'Underline' });
    hover(first);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    hover(page);
    expect(visible()).toBeNull();
    vi.advanceTimersByTime(TOOLTIP_GRACE_MS - 1);
    hover(second);
    expect(visible()?.label).toBe('Italic');
    hover(page);
    vi.advanceTimersByTime(TOOLTIP_GRACE_MS);
    hover(third);
    expect(visible()).toBeNull();
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    expect(visible()?.label).toBe('Underline');
  });

  it('stays warm anywhere inside a tooltip group, like the toolbar', () => {
    const { page, hover, visible } = setup();
    const toolbar = new FakeElement(page, tooltipGroupProps);
    const gap = new FakeElement(toolbar);
    const undo = new FakeElement(toolbar, { 'data-tip': 'Undo' });
    const redo = new FakeElement(toolbar, { 'data-tip': 'Redo' });
    hover(undo);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    hover(gap);
    vi.advanceTimersByTime(TOOLTIP_GRACE_MS * 10);
    hover(redo);
    expect(visible()?.label).toBe('Redo');
    // Leaving the group cools it after the grace period.
    hover(page);
    vi.advanceTimersByTime(TOOLTIP_GRACE_MS);
    hover(undo);
    expect(visible()).toBeNull();
  });

  it("doesn't pop up a control that slides under a resting pointer", () => {
    const { controller, page, hover, visible } = setup();
    const first = new FakeElement(page, { 'data-tip': 'Lock Headline' });
    const second = new FakeElement(page, { 'data-tip': 'Lock Band' });
    hover(first);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    expect(visible()?.label).toBe('Lock Headline');
    // A row above went away, so the next row's button is now under the pointer.
    controller.pointerOver(asTarget(second), 'mouse', 0, false);
    expect(visible()).toBeNull();
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    expect(visible()).toBeNull();
    // Moving the pointer onto it shows it as usual.
    hover(second);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    expect(visible()?.label).toBe('Lock Band');
  });

  it('keeps a keyboard tooltip when content moves under the pointer', () => {
    const { controller, page, visible } = setup();
    const lock = new FakeElement(page, { 'data-tip': 'Unlock' });
    const other = new FakeElement(page, { 'data-tip': 'Bring forward' });
    lock.focusVisible = true;
    controller.focusIn(asTarget(lock));
    controller.pointerOver(asTarget(other), 'mouse', 0, false);
    controller.pointerOver(asTarget(page), 'mouse', 0, false);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    expect(visible()?.label).toBe('Unlock');
  });

  it('stays quiet while a closing overlay hands focus back', () => {
    const { controller, page, visible } = setup();
    const trigger = new FakeElement(page, { 'data-tip': 'Browse templates' });
    trigger.focusVisible = true;
    controller.focusIn(asTarget(trigger), true);
    expect(visible()).toBeNull();
    controller.focusIn(asTarget(trigger));
    expect(visible()?.label).toBe('Browse templates');
  });

  it('ignores touch and pointers dragging with a button held', () => {
    const { controller, page, hover, shown } = setup();
    const button = new FakeElement(page, { 'data-tip': 'Zoom in' });
    hover(button, 'touch');
    controller.pointerOver(asTarget(button), 'mouse', 1);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS * 2);
    expect(shown).toEqual([]);
  });

  it('skips a tooltip that only repeats the visible label', () => {
    const { page, hover, visible } = setup();
    const tab = new FakeElement(page, { 'data-tip': 'Templates' });
    tab.innerText = ' Templates ';
    hover(tab);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    expect(visible()).toBeNull();
    // Once the label is hidden (a narrow header), the tooltip names it.
    tab.innerText = '';
    hover(page);
    hover(tab);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    expect(visible()?.label).toBe('Templates');
    // A shortcut is worth showing even under a matching label.
    const next = new FakeElement(page, {
      'data-tip': 'Continue',
      'data-tip-shortcut': '⌘↵',
    });
    next.innerText = 'Continue';
    hover(next);
    expect(visible()?.label).toBe('Continue');
  });

  it('shows at once for keyboard focus, and hides on blur', () => {
    const { controller, page, visible } = setup();
    const lock = new FakeElement(page, { 'data-tip': 'Lock' });
    controller.focusIn(asTarget(lock));
    expect(visible()).toBeNull();
    lock.focusVisible = true;
    controller.focusIn(asTarget(lock));
    expect(visible()?.label).toBe('Lock');
    controller.focusOut(asTarget(page));
    expect(visible()?.label).toBe('Lock');
    controller.focusOut(asTarget(lock));
    expect(visible()).toBeNull();
  });

  it('keeps a keyboard tooltip while the mouse crosses plain elements', () => {
    const { controller, page, hover, visible } = setup();
    const hide = new FakeElement(page, { 'data-tip': 'Hide' });
    hide.focusVisible = true;
    controller.focusIn(asTarget(hide));
    hover(page);
    expect(visible()?.label).toBe('Hide');
    controller.pointerDown();
    expect(visible()).toBeNull();
  });

  it('hides on Escape and makes the next tooltip wait again', () => {
    const { controller, page, hover, visible } = setup();
    const toolbar = new FakeElement(page, tooltipGroupProps);
    const undo = new FakeElement(toolbar, { 'data-tip': 'Undo' });
    const redo = new FakeElement(toolbar, { 'data-tip': 'Redo' });
    hover(undo);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    controller.keyDown('Enter');
    expect(visible()?.label).toBe('Undo');
    controller.keyDown('Escape');
    expect(visible()).toBeNull();
    hover(redo);
    expect(visible()).toBeNull();
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    expect(visible()?.label).toBe('Redo');
  });

  it('hides on press but stays warm inside the group', () => {
    const { controller, page, hover, visible } = setup();
    const toolbar = new FakeElement(page, tooltipGroupProps);
    const undo = new FakeElement(toolbar, { 'data-tip': 'Undo' });
    const redo = new FakeElement(toolbar, { 'data-tip': 'Redo' });
    hover(undo);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    controller.pointerDown();
    expect(visible()).toBeNull();
    controller.dismiss(false);
    hover(redo);
    expect(visible()?.label).toBe('Redo');
  });

  it('cools at once when the pointer leaves the window or it loses focus', () => {
    const { controller, page, hover, visible } = setup();
    const toolbar = new FakeElement(page, tooltipGroupProps);
    const undo = new FakeElement(toolbar, { 'data-tip': 'Undo' });
    hover(undo);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    controller.pointerLeftWindow();
    expect(visible()).toBeNull();
    hover(undo);
    expect(visible()).toBeNull();
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    controller.dismiss(true);
    expect(visible()).toBeNull();
    hover(page);
    hover(undo);
    expect(visible()).toBeNull();
  });

  it('follows a label that flips, and hides when the control goes', () => {
    const { controller, page, hover, visible, watched } = setup();
    const lock = new FakeElement(page, {
      'data-tip': 'Lock',
      'data-tip-shortcut': '⌘L',
    });
    hover(lock);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    expect(watched).toEqual([lock]);
    lock.attributes.set('data-tip', 'Unlock');
    controller.refresh();
    expect(visible()).toEqual({
      label: 'Unlock',
      shortcut: '⌘L',
      anchor: lock.box,
    });
    lock.box = rect(100, 60, 32, 32);
    controller.refresh();
    expect(visible()?.anchor.top).toBe(60);
    lock.isConnected = false;
    controller.refresh();
    expect(visible()).toBeNull();
    expect(watched).toEqual([lock, null]);
  });

  it('hides on scroll only when the control moved', () => {
    const { controller, page, visible } = setup();
    const button = new FakeElement(page, { 'data-tip': 'Delete selected' });
    button.focusVisible = true;
    // Focus scrolls a control into view before the tooltip measures it.
    controller.focusIn(asTarget(button));
    controller.scrolled();
    expect(visible()?.label).toBe('Delete selected');
    button.box = rect(100, 80, 32, 32);
    controller.scrolled();
    expect(visible()).toBeNull();
  });

  it('never shows two tooltips at once', () => {
    const slot = createTooltipSlot();
    const a = setup(slot);
    const b = setup(slot);
    const button = new FakeElement(a.page, { 'data-tip': 'Zoom in' });
    const other = new FakeElement(b.page, { 'data-tip': 'Zoom out' });
    other.focusVisible = true;
    a.hover(button);
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS);
    expect(a.visible()?.label).toBe('Zoom in');
    b.controller.focusIn(asTarget(other));
    expect(b.visible()?.label).toBe('Zoom out');
    expect(a.visible()).toBeNull();
    expect(slot.owner).not.toBeNull();
    b.controller.focusOut(asTarget(other));
    expect(slot.owner).toBeNull();
  });

  it('clears everything when disposed', () => {
    const { controller, page, hover, shown } = setup();
    hover(new FakeElement(page, { 'data-tip': 'Undo' }));
    controller.dispose();
    vi.advanceTimersByTime(TOOLTIP_DELAY_MS * 2);
    expect(shown).toEqual([]);
  });
});
