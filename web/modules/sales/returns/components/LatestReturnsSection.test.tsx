// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { LatestReturnsSection } from './LatestReturnsSection';

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

const money = (value: number) => `USD ${value}`;

function renderSection(
  rows: readonly ErpRecord[],
  extra: { readonly count?: number; readonly showVoided?: boolean } = {},
) {
  const onShowVoided = vi.fn();
  render(
    <MemoryRouter>
      <LatestReturnsSection
        rows={rows}
        count={extra.count ?? rows.length}
        loading={false}
        money={money}
        showVoided={extra.showVoided ?? true}
        onShowVoided={onShowVoided}
      />
    </MemoryRouter>,
  );
  return { onShowVoided };
}

function Where() {
  const location = useLocation();
  return <p data-testid="where">{`${location.pathname}${location.search}`}</p>;
}

const dayIn = (row: HTMLElement | undefined) => row?.querySelector('time') ?? null;
const latest = () => screen.getByRole('list', { name: 'Latest returns' });

describe('LatestReturnsSection', () => {
  it('shows a plain day as that calendar day, with the full date as its tooltip', () => {
    renderSection([{ id: 'r1', return_number: 'R-1', return_date: '2026-11-18', total: 12 }]);
    const time = dayIn(latest());
    expect(time?.getAttribute('dateTime')).toBe('2026-11-18');
    expect(time?.textContent).toContain('18');
    expect(time?.getAttribute('title')).toContain('2026');
  });

  it('keeps a plain day on its calendar day west of Greenwich', () => {
    vi.stubEnv('TZ', 'America/Los_Angeles');
    const local = new Intl.DateTimeFormat('en', { month: 'short', day: 'numeric' });
    expect(local.format(new Date('2026-11-18'))).toBe('Nov 17');
    renderSection([{ id: 'r1', return_number: 'R-1', return_date: '2026-11-18', total: 12 }]);
    expect(dayIn(latest())?.textContent).toContain('18');
  });

  it('dates a return by when it was recorded, and leaves an undated one blank', () => {
    renderSection([
      { id: 'r1', return_number: 'R-1', created_at: '2026-11-18T12:00:00Z', total: 12 },
      { id: 'r2', return_number: 'R-2', total: 5 },
    ]);
    const [first, second] = within(latest()).getAllByRole('listitem');
    expect(dayIn(first)?.getAttribute('dateTime')).toBe('2026-11-18T12:00:00.000Z');
    expect(dayIn(second)).toBeNull();
  });

  it('says how many of the window it shows, and lists them as a table too', () => {
    const rows = Array.from({ length: 12 }, (_, i) => ({
      id: `r${i}`,
      return_number: `R-${i}`,
      return_date: '2026-11-18',
      total: 10,
    }));
    renderSection(rows, { count: 30 });
    expect(screen.getByText('Showing 10 of 30 returns')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Older' }));
    expect(within(latest()).getByText('R-10')).toBeTruthy();
    expect(within(latest()).queryByText('R-0')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Newer' }));
    expect(within(latest()).getByText('R-0')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    const table = screen.getByRole('table', { name: 'Latest returns' });
    expect(table.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-18');
  });

  it('opens a return when its table row is activated', () => {
    render(
      <MemoryRouter initialEntries={['/erp/returns']}>
        <LatestReturnsSection
          rows={[{ id: 'r 1', return_number: 'R-1', return_date: '2026-11-18', total: 12 }]}
          count={1}
          loading={false}
          money={money}
          showVoided
          onShowVoided={vi.fn()}
        />
        <Where />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    const row = screen.getByRole('table', { name: 'Latest returns' }).querySelector('tbody tr');
    if (!(row instanceof HTMLElement)) throw new Error('no row');
    fireEvent.click(within(row).getByText('USD 12'));
    expect(screen.getByTestId('where').textContent).toBe('/erp/returns/refunds?record=r%201');
  });

  it('tells a voided-only window apart from an empty one', () => {
    const { onShowVoided } = renderSection(
      [{ id: 'r1', return_number: 'R-1', voided: true, total: 12 }],
      { showVoided: false },
    );
    expect(screen.getByText('No standing returns in this window')).toBeTruthy();
    expect(screen.getByText('Every return in this window was voided.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show voided returns' }));
    expect(onShowVoided).toHaveBeenCalledWith(true);
  });

  it('searches the loaded window before paging and formats the receipt in its original currency', () => {
    const rows = Array.from({ length: 16 }, (_, i) => ({
      id: `r${i}`,
      return_number: `R-${i}`,
      invoice_number: `INV-${i}`,
      customer_id: `c${i}`,
      customer_name: i === 15 ? 'Mona' : 'Sam',
      total: 5,
      raw_payload: { currency: 'EUR' },
    }));
    renderSection(rows);
    const search = screen.getByRole('searchbox', { name: 'Search latest returns' });
    fireEvent.change(search, { target: { value: 'mona' } });
    expect(within(latest()).getByText('R-15')).toBeTruthy();
    expect(within(latest()).getByText('€5.00')).toBeTruthy();
    fireEvent.change(search, { target: { value: 'INV-14' } });
    expect(within(latest()).getByText('R-14')).toBeTruthy();
    fireEvent.change(search, { target: { value: 'R-11' } });
    expect(within(latest()).getByText('R-11')).toBeTruthy();
  });

  it('keeps focus in the section once the voided returns are shown', () => {
    function Toggled() {
      const [showVoided, setShowVoided] = useState(false);
      return (
        <MemoryRouter>
          <LatestReturnsSection
            rows={[{ id: 'r1', return_number: 'R-1', voided: true, total: 12 }]}
            count={1}
            loading={false}
            money={money}
            showVoided={showVoided}
            onShowVoided={setShowVoided}
          />
        </MemoryRouter>
      );
    }
    render(<Toggled />);
    const show = screen.getByRole('button', { name: 'Show voided returns' });
    show.focus();
    fireEvent.click(show);
    expect(within(latest()).getByText('R-1')).toBeTruthy();
    const section = screen.getByRole('region', { name: /^Latest returns/ });
    expect(section.contains(document.activeElement)).toBe(true);
  });
});
