/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanCellText, useCellCopyShortcut } from './useCellCopyShortcut';

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function TableHarness({ onCopied }: { readonly onCopied: (t: string) => void }) {
  const { onMouseOver, onMouseLeave } = useCellCopyShortcut(onCopied);
  return (
    <div onMouseOver={onMouseOver} onMouseLeave={onMouseLeave}>
      <table>
        <tbody>
          <tr>
            <td data-testid="cell">INV-0042{'\u200B'}</td>
          </tr>
        </tbody>
      </table>
    </div>
  );
}

describe('useCellCopyShortcut', () => {
  it('strips zero-width and nbsp formatting artifacts', () => {
    expect(cleanCellText('  Hello\u200B\u00A0World  ')).toBe('Hello World');
  });

  it('copies the hovered cell on Cmd/Ctrl+C when nothing is selected', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    const onCopied = vi.fn();

    const { getByTestId } = render(<TableHarness onCopied={onCopied} />);
    fireEvent.mouseOver(getByTestId('cell'));
    fireEvent.keyDown(window, { key: 'c', ctrlKey: true, bubbles: true, cancelable: true });

    await waitFor(() => expect(writeText).toHaveBeenCalledWith('INV-0042'));
    expect(onCopied).toHaveBeenCalledWith('INV-0042');
  });
});
