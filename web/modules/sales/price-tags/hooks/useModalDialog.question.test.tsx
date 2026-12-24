// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useModalDialog } from './useModalDialog';

afterEach(cleanup);

function Dialog({ onClose, asking }: { readonly onClose: () => void; readonly asking: boolean }) {
  const ref = useModalDialog<HTMLDivElement>(true, onClose);
  return (
    <>
      <div ref={ref} role="dialog" aria-modal="true" aria-label="Export">
        <button type="button" tabIndex={0}>
          Export
        </button>
      </div>
      {asking && (
        <div role="alertdialog" aria-modal="true" aria-label="Replace the tags?">
          <button type="button" tabIndex={0}>
            Replace
          </button>
        </div>
      )}
    </>
  );
}

describe('useModalDialog under a question', () => {
  it('leaves Escape to a question asked over it, and closes on Escape again after', () => {
    const onClose = vi.fn();
    const { rerender } = render(<Dialog onClose={onClose} asking />);
    screen.getByRole('button', { name: 'Replace' }).focus();
    expect(fireEvent.keyDown(document.activeElement!, { key: 'Escape' })).toBe(true);
    expect(onClose).not.toHaveBeenCalled();

    rerender(<Dialog onClose={onClose} asking={false} />);
    screen.getByRole('button', { name: 'Export' }).focus();
    fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
