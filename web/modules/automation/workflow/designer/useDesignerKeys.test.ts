// @vitest-environment happy-dom
import { cleanup, fireEvent, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { designerKeyAction, useDesignerKeys } from './useDesignerKeys';

const press = (
  key: string,
  mods: Partial<Record<'meta' | 'ctrl' | 'alt' | 'shift', boolean>> = {},
) => ({
  key,
  metaKey: mods.meta ?? false,
  ctrlKey: mods.ctrl ?? false,
  altKey: mods.alt ?? false,
  shiftKey: mods.shift ?? false,
  defaultPrevented: false,
});

const idle = { editable: true, typing: false, modalOpen: false };

describe('designerKeyAction', () => {
  it('saves with ⌘S or Ctrl S, even from a field', () => {
    expect(designerKeyAction(press('s', { meta: true }), idle)).toBe('save');
    expect(designerKeyAction(press('S', { ctrl: true }), { ...idle, typing: true })).toBe('save');
  });

  it('undoes and redoes outside fields, only when editable', () => {
    expect(designerKeyAction(press('z', { meta: true }), idle)).toBe('undo');
    expect(designerKeyAction(press('z', { meta: true, shift: true }), idle)).toBe('redo');
    expect(designerKeyAction(press('z', { meta: true }), { ...idle, typing: true })).toBeNull();
    expect(designerKeyAction(press('z', { meta: true }), { ...idle, editable: false })).toBeNull();
  });

  it('takes single keys only with no field focused and no dialog open', () => {
    expect(designerKeyAction(press('Escape'), idle)).toBe('close');
    expect(designerKeyAction(press('F'), idle)).toBe('fit');
    expect(designerKeyAction(press('f'), { ...idle, typing: true })).toBeNull();
    expect(designerKeyAction(press('Escape'), { ...idle, modalOpen: true })).toBeNull();
    expect(designerKeyAction(press('f'), { ...idle, modalOpen: true })).toBeNull();
    expect(designerKeyAction(press('f', { alt: true }), idle)).toBeNull();
    expect(designerKeyAction(press('x'), idle)).toBeNull();
  });

  it('leaves ? to the page, which opens the designer sheet through usePageKeys', () => {
    expect(designerKeyAction(press('?'), idle)).toBeNull();
  });

  it('leaves Shift F to the ERP focus mode', () => {
    expect(designerKeyAction(press('F', { shift: true }), idle)).toBeNull();
  });

  it('ignores key events without a key, as autofill sends them', () => {
    const autofill = { ...press(''), key: undefined as unknown as string };
    expect(designerKeyAction(autofill, idle)).toBeNull();
  });
});

describe('useDesignerKeys', () => {
  const handlers = {
    editable: true,
    save: vi.fn(),
    undo: vi.fn(),
    redo: vi.fn(),
    close: vi.fn(),
    fit: vi.fn(),
  };

  const mount = () => renderHook(() => useDesignerKeys(handlers));

  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it('listens in the bubble phase only, so an earlier window listener sees ⌘S unhandled', () => {
    const earlier = vi.fn((event: KeyboardEvent) => event.defaultPrevented);
    window.addEventListener('keydown', earlier);
    try {
      mount();
      fireEvent.keyDown(document.body, { key: 's', metaKey: true });
      expect(handlers.save).toHaveBeenCalledTimes(1);
      expect(earlier.mock.results[0]?.value).toBe(false);
    } finally {
      window.removeEventListener('keydown', earlier);
    }
  });

  it('leaves an Escape that a popup already handled', () => {
    mount();
    const popup = document.createElement('div');
    popup.tabIndex = -1;
    popup.addEventListener('keydown', (event) => event.preventDefault());
    document.body.append(popup);
    fireEvent.keyDown(popup, { key: 'Escape' });
    expect(handlers.close).not.toHaveBeenCalled();
    fireEvent.keyDown(document.body, { key: 'Escape' });
    expect(handlers.close).toHaveBeenCalledTimes(1);
    popup.remove();
  });

  it('stands still behind a modal dialog', () => {
    mount();
    const dialog = document.createElement('div');
    dialog.setAttribute('role', 'dialog');
    dialog.setAttribute('aria-modal', 'true');
    document.body.append(dialog);
    fireEvent.keyDown(document.body, { key: 'f' });
    expect(handlers.fit).not.toHaveBeenCalled();
    dialog.remove();
    fireEvent.keyDown(document.body, { key: 'f' });
    expect(handlers.fit).toHaveBeenCalledTimes(1);
  });
});
