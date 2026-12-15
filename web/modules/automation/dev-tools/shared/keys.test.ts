// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from 'vitest';
import { inConfirmDialog, isBareKey } from './keys';

function keyFrom(target: HTMLElement, key: string): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { key, bubbles: true });
  target.dispatchEvent(event);
  return event;
}

describe('dev-tools board keys', () => {
  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('reads a bare letter outside text fields and confirm dialogs only', () => {
    document.body.innerHTML = `
      <button id="board">Board</button>
      <input id="field" />
      <div role="alertdialog"><button id="confirm">Clear</button></div>
    `;
    const board = document.getElementById('board') as HTMLElement;
    const field = document.getElementById('field') as HTMLElement;
    const confirm = document.getElementById('confirm') as HTMLElement;

    expect(isBareKey(keyFrom(board, 'K'), 'k')).toBe(true);
    expect(isBareKey(keyFrom(field, 'k'), 'k')).toBe(false);
    expect(isBareKey(keyFrom(confirm, 'k'), 'k')).toBe(false);
    expect(inConfirmDialog(confirm)).toBe(true);
    expect(inConfirmDialog(board)).toBe(false);
    expect(inConfirmDialog(null)).toBe(false);
  });
});
