/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { RuleRefusalContext } from './ruleRefusalContext';
import {
  ErpUndoProvider,
  UNDO_KEY_MAX_AGE_MS,
  UNDO_TOAST_DURATION_MS,
  useErpUndo,
} from './useErpUndo';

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

  it('leads to the rule that refused the undo, for as long as it takes to read', async () => {
    vi.useFakeTimers();
    const refusal = 'An approved order cannot go back to draft.';
    const rule = { key: 'record.salesorder.status', title: 'Approved orders', to: '/rule' };
    render(
      <MemoryRouter>
        <RuleRefusalContext.Provider value={(message) => (message === refusal ? rule : null)}>
          <ErpUndoProvider>
            <Trigger
              onUndo={vi
                .fn()
                .mockRejectedValueOnce(new Error('Timed out'))
                .mockRejectedValue(new Error(refusal))}
            />
          </ErpUndoProvider>
        </RuleRefusalContext.Provider>
      </MemoryRouter>,
    );
    const undo = () =>
      act(async () => {
        fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
      });
    fireEvent.click(screen.getByRole('button', { name: 'Trigger' }));
    await undo();
    expect(screen.getByRole('status').textContent).toContain('Timed out');
    expect(screen.queryByRole('link')).toBeNull();

    await undo();
    expect(screen.getByRole('status').textContent).toContain(refusal);
    expect(screen.getByRole('link', { name: 'See the rule' }).getAttribute('href')).toBe('/rule');
    act(() => vi.advanceTimersByTime(UNDO_TOAST_DURATION_MS * 5));
    expect(screen.getByRole('status')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss undo notice' }));
    expect(screen.queryByRole('status')).toBeNull();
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

  it('leaves an edit made a while ago alone when Cmd/Ctrl+Z is pressed', async () => {
    vi.useFakeTimers();
    const undo = vi.fn();
    render(
      <ErpUndoProvider>
        <Trigger onUndo={undo} />
      </ErpUndoProvider>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Trigger' }));
    act(() => vi.advanceTimersByTime(UNDO_KEY_MAX_AGE_MS + 1));
    await act(async () => {
      fireEvent.keyDown(window, { key: 'z', ctrlKey: true });
    });
    expect(undo).not.toHaveBeenCalled();
  });

  it('keeps the bar while it is pointed at', () => {
    vi.useFakeTimers();
    render(
      <ErpUndoProvider>
        <Trigger onUndo={vi.fn()} />
      </ErpUndoProvider>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Trigger' }));
    fireEvent.pointerEnter(screen.getByRole('status'));
    act(() => vi.advanceTimersByTime(60_000));
    expect(screen.getByRole('button', { name: 'Undo' })).toBeTruthy();
    fireEvent.pointerLeave(screen.getByRole('status'));
    act(() => vi.advanceTimersByTime(60_000));
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('announces why an undo was refused', async () => {
    render(
      <ErpUndoProvider>
        <Trigger onUndo={() => Promise.reject(new Error('Someone else changed it.'))} />
      </ErpUndoProvider>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Trigger' }));
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect((await screen.findByRole('alert')).textContent).toContain('Someone else changed it.');
  });
});
