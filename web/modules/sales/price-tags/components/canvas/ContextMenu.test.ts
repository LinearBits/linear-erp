import { readStudioCss } from '../../test/studioCss';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import {
  activeContextMenu,
  closeContextMenu,
  menuFocusTarget,
  openContextMenu,
  type ContextMenuRequest,
} from './ContextMenu';

class FakeElement {
  isConnected = true;
}

describe('menuFocusTarget', () => {
  const body = {} as Element;
  const opener = { isConnected: true } as HTMLElement;

  it('hands focus back when it went down with the menu', () => {
    expect(menuFocusTarget(null, body, opener)).toBe(opener);
    expect(menuFocusTarget(body, body, opener)).toBe(opener);
  });

  it('keeps focus an item moved on purpose', () => {
    expect(menuFocusTarget({} as Element, body, opener)).toBeNull();
  });

  it('gives up on an opener that is gone', () => {
    const removed = { isConnected: false } as HTMLElement;
    expect(menuFocusTarget(body, body, removed)).toBeNull();
    expect(menuFocusTarget(body, body, null)).toBeNull();
  });
});

describe('openContextMenu', () => {
  let runtime: AppRuntime;
  const request = (label: string): ContextMenuRequest => ({
    x: 10,
    y: 20,
    label,
    items: [{ id: 'copy', label: 'Copy', onSelect: () => {} }],
  });
  const focusOn = (element: unknown) =>
    vi.stubGlobal('document', { activeElement: element, body: {} });

  beforeEach(() => {
    runtime = createAppRuntime();
  });

  afterEach(() => {
    closeContextMenu(runtime);
    vi.unstubAllGlobals();
  });

  it('records the element that had focus when it opened', () => {
    vi.stubGlobal('HTMLElement', FakeElement);
    const opener = new FakeElement();
    focusOn(opener);

    openContextMenu(request('Price element'), runtime);
    expect(activeContextMenu(runtime)?.returnFocus).toBe(opener);
  });

  it('keeps the first opener when one menu replaces another', () => {
    vi.stubGlobal('HTMLElement', FakeElement);
    const opener = new FakeElement();
    focusOn(opener);
    openContextMenu(request('Price element'), runtime);

    focusOn(new FakeElement());
    openContextMenu(request('Flyer design'), runtime);
    expect(activeContextMenu(runtime)?.label).toBe('Flyer design');
    expect(activeContextMenu(runtime)?.returnFocus).toBe(opener);

    closeContextMenu(runtime);
    const next = new FakeElement();
    focusOn(next);
    openContextMenu(request('Flyer design'), runtime);
    expect(activeContextMenu(runtime)?.returnFocus).toBe(next);
  });

  it('records no opener without a DOM or a focused element', () => {
    openContextMenu(request('Price element'), runtime);
    expect(activeContextMenu(runtime)?.returnFocus).toBeNull();

    closeContextMenu(runtime);
    vi.stubGlobal('HTMLElement', FakeElement);
    focusOn(null);
    openContextMenu(request('Price element'), runtime);
    expect(activeContextMenu(runtime)?.returnFocus).toBeNull();
  });

  it('ignores a request with no items', () => {
    openContextMenu({ ...request('Empty'), items: [] }, runtime);
    expect(activeContextMenu(runtime)).toBeNull();
  });
});

describe('context menu key hints', () => {
  it('hides the key hints on touch screens', () => {
    const css = readStudioCss('src/modules/sales/price-tags/components/canvas/contextMenu.css');
    const touch = [...css.matchAll(/@media ([^{]+){((?:[^{}]|{[^{}]*})*)}/g)]
      .filter(([, condition]) => condition!.trim() === '(hover: none)')
      .map(([, , body]) => body)
      .join('\n');
    expect(touch).toMatch(/\.context-menu__hint\s*{\s*display: none;/);
  });
});
