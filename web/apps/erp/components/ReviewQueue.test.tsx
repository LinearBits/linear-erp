/** @vitest-environment happy-dom */
import { useState } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { ReviewQueue } from './ReviewQueue';

const rows = ['Order 1', 'Order 2', 'Order 3'];

function Orders() {
  const [activeIndex, setActiveIndex] = useState(0);
  return (
    <div dir="rtl">
      <ReviewQueue
        label="Orders"
        items={rows}
        itemKey={(row) => row}
        activeIndex={activeIndex}
        onSelect={setActiveIndex}
        summary={(row) => ({
          title: row,
          subtitle: 'Pending',
          meta: '١٢٣٤٥٦٧٨٩٠٫٠٠ ر.س',
        })}
        leading={(row) => <input type="checkbox" aria-label={`Tick ${row}`} />}
      >
        {(row) => (
          <button tabIndex={0} type="button">
            Open {row}
          </button>
        )}
      </ReviewQueue>
    </div>
  );
}

afterEach(cleanup);

describe('ReviewQueue', () => {
  it('moves focus back to an already selected row without changing bulk selection', () => {
    render(<Orders />);
    const list = within(screen.getByRole('list', { name: 'Orders' }));
    const tick = list.getByRole('checkbox', { name: 'Tick Order 2' }) as HTMLInputElement;
    fireEvent.click(tick);
    const first = list.getByRole('button', { name: /^Order 1/ });
    const second = list.getByRole('button', { name: /^Order 2/ });
    second.focus();
    fireEvent.keyDown(second, { key: 'ArrowUp' });
    expect(document.activeElement).toBe(first);
    expect(first.getAttribute('aria-pressed')).toBe('true');
    expect(tick.checked).toBe(true);
    expect(first.querySelector('bdi')?.textContent).toBe('١٢٣٤٥٦٧٨٩٠٫٠٠ ر.س');
  });

  it('keeps the focused row and detail in sync at either end, preserving modified shortcuts', () => {
    render(<Orders />);
    const list = within(screen.getByRole('list', { name: 'Orders' }));
    const first = list.getByRole('button', { name: /^Order 1/ });
    const last = list.getByRole('button', { name: /^Order 3/ });
    first.focus();
    expect(fireEvent.keyDown(first, { key: 'End', ctrlKey: true })).toBe(true);
    expect(document.activeElement).toBe(first);
    fireEvent.keyDown(first, { key: 'End' });
    expect(document.activeElement).toBe(last);
    expect(screen.getByRole('region', { name: 'Order 3' }).id).toBe(
      last.getAttribute('aria-controls'),
    );
    fireEvent.keyDown(last, { key: 'Home' });
    expect(document.activeElement).toBe(first);
    expect(screen.getByRole('region', { name: 'Order 1' }).id).toBe(
      first.getAttribute('aria-controls'),
    );
  });
});
