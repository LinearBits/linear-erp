/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { OpenBills, type OpenItem } from './SupplierInspector';

afterEach(cleanup);

function renderBills(items: readonly OpenItem[]) {
  render(
    <MemoryRouter>
      <OpenBills items={items} error={null} onRetry={vi.fn()} today="2026-12-02" currency="USD" />
    </MemoryRouter>,
  );
  return screen.getByRole('list', { name: 'Open bills, credit notes and payments' });
}

describe('OpenBills', () => {
  it('says a bill is overdue by its calendar due day', () => {
    const list = renderBills([
      { id: 'b1', number: 'BILL-1', due_date: '2026-11-30T00:00:00Z', amount: 120 },
      { id: 'b2', number: 'BILL-2', due_date: '2026-12-20', amount: 80 },
    ]);
    const [late, onTime] = within(list).getAllByRole('listitem');
    expect(late?.textContent).toContain('Overdue · due');
    expect(late?.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-30');
    expect(onTime?.textContent).not.toContain('Overdue');
    expect(onTime?.querySelector('time')?.getAttribute('dateTime')).toBe('2026-12-20');
  });

  it('falls back to the bill’s date, or a dash, when the due day is not a day', () => {
    const list = renderBills([
      { id: 'b1', number: 'BILL-1', due_date: 'on receipt', date: '2026-11-02', amount: 120 },
      { id: 'b2', number: 'BILL-2', due_date: 'on receipt', amount: 80 },
    ]);
    const [dated, undated] = within(list).getAllByRole('listitem');
    expect(dated?.textContent).not.toContain('due');
    expect(dated?.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-02');
    expect(undated?.textContent).not.toContain('due');
    expect(undated?.querySelector('time')).toBeNull();
    expect(undated?.textContent).toContain('—');
  });
});
