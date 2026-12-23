/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpUndoProvider, useErpUndo } from './useErpUndo';

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function Trigger({
  onUndo,
  onRedo,
}: {
  readonly onUndo: () => Promise<void> | void;
  readonly onRedo?: () => Promise<void> | void;
}) {
  const { pushUndo } = useErpUndo();
  return (
    <button
      tabIndex={0}
      type="button"
      onClick={() => pushUndo({ label: 'Moved order to Approved', undo: onUndo, redo: onRedo })}
    >
      Trigger
    </button>
  );
}

describe('ErpUndoProvider', () => {
  it('shows an Undo bar, invokes undo on click, and offers Redo', async () => {
    const undo = vi.fn();
    const redo = vi.fn();
    render(
      <ErpUndoProvider>
        <Trigger onUndo={undo} onRedo={redo} />
      </ErpUndoProvider>,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Trigger' }));
    expect(screen.getByRole('status').textContent).toContain('Moved order to Approved');

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    });
    expect(undo).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('button', { name: 'Redo' })).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Redo' }));
    });
    expect(redo).toHaveBeenCalledTimes(1);
  });

  it('triggers undo via Cmd/Ctrl+Z outside text inputs', async () => {
    const undo = vi.fn();
    render(
      <ErpUndoProvider>
        <Trigger onUndo={undo} />
      </ErpUndoProvider>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Trigger' }));
    await act(async () => {
      window.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true }),
      );
    });
    expect(undo).toHaveBeenCalledTimes(1);
  });
});
