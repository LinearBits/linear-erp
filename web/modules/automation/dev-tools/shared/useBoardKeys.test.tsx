// @vitest-environment happy-dom
import { cleanup, render } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useBoardKeys, type BoardKeyHandlers } from './keys';

function keyFrom(target: HTMLElement, key: string, init: KeyboardEventInit = {}): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init });
  target.dispatchEvent(event);
  return event;
}

function handlers(overrides: Partial<BoardKeyHandlers> = {}) {
  return {
    paletteOpen: false,
    shortcutsOpen: false,
    onEscape: vi.fn(),
    onToggleShortcuts: vi.fn(),
    onTogglePalette: vi.fn(),
    onArrow: vi.fn(),
    letters: { n: vi.fn() },
    ...overrides,
  };
}

function Board({ keys, modal }: { readonly keys: BoardKeyHandlers; readonly modal?: boolean }) {
  useBoardKeys(keys);
  return (
    <>
      <button tabIndex={0} id="board">
        Board
      </button>
      {modal ? (
        <div role="dialog" aria-modal="true">
          <button tabIndex={0} id="inside">
            Close
          </button>
        </div>
      ) : null}
    </>
  );
}

describe('useBoardKeys', () => {
  afterEach(() => {
    cleanup();
    document.body.innerHTML = '';
  });

  it('runs letters, arrows and the palette key on the board', () => {
    const keys = handlers();
    render(<Board keys={keys} />);
    const board = document.getElementById('board') as HTMLElement;
    keyFrom(board, 'N');
    expect(keys.letters.n).toHaveBeenCalledTimes(1);
    expect(keyFrom(board, 'ArrowLeft', { shiftKey: true }).defaultPrevented).toBe(true);
    expect(keys.onArrow).toHaveBeenCalledWith(-1, true);
    expect(keyFrom(board, 'k').defaultPrevented).toBe(true);
    expect(keys.onTogglePalette).toHaveBeenCalledTimes(1);
    keyFrom(board, 'n', { metaKey: true });
    expect(keys.letters.n).toHaveBeenCalledTimes(1);
  });

  it('leaves every key alone behind a modal, except ? and Escape for its own shortcuts list', () => {
    const keys = handlers();
    const { rerender } = render(<Board keys={keys} modal />);
    const inside = document.getElementById('inside') as HTMLElement;
    keyFrom(inside, 'n');
    keyFrom(inside, 'ArrowRight');
    keyFrom(inside, '?');
    keyFrom(inside, 'Escape');
    keyFrom(document.body, 'k');
    expect(keys.letters.n).not.toHaveBeenCalled();
    expect(keys.onArrow).not.toHaveBeenCalled();
    expect(keys.onToggleShortcuts).not.toHaveBeenCalled();
    expect(keys.onEscape).not.toHaveBeenCalled();
    expect(keys.onTogglePalette).not.toHaveBeenCalled();

    const open = handlers({ shortcutsOpen: true });
    rerender(<Board keys={open} modal />);
    keyFrom(inside, 'n');
    keyFrom(inside, '?');
    keyFrom(inside, 'Escape');
    expect(open.letters.n).not.toHaveBeenCalled();
    expect(open.onToggleShortcuts).toHaveBeenCalledTimes(1);
    expect(open.onEscape).toHaveBeenCalledTimes(1);
  });

  it('leaves letters alone behind a native modal dialog with no aria-modal', () => {
    const keys = handlers();
    render(<Board keys={keys} />);
    const dialog = document.createElement('dialog');
    document.body.append(dialog);
    // happy-dom never matches :modal, which a dialog opened with showModal() does in a browser.
    const matches = dialog.matches.bind(dialog);
    vi.spyOn(dialog, 'matches').mockImplementation(
      (selector) => selector === ':modal' || matches(selector),
    );
    dialog.showModal();
    keyFrom(document.body, 'n');
    keyFrom(document.body, 'k');
    expect(keys.letters.n).not.toHaveBeenCalled();
    expect(keys.onTogglePalette).not.toHaveBeenCalled();

    dialog.close();
    keyFrom(document.getElementById('board') as HTMLElement, 'n');
    expect(keys.letters.n).toHaveBeenCalledTimes(1);
  });

  it('gives the open command palette the keyboard', () => {
    const keys = handlers({ paletteOpen: true });
    render(<Board keys={keys} />);
    keyFrom(document.getElementById('board') as HTMLElement, 'n');
    expect(keys.letters.n).not.toHaveBeenCalled();
  });
});
