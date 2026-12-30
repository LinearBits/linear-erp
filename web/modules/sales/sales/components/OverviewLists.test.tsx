// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { setCompanyTimeZone } from '@erp/kit/days';
import { LatestDocuments, PastDueList } from './OverviewLists';
import { overdueAging } from '../lib/overview';

afterEach(cleanup);

describe('LatestDocuments', () => {
  it('offers a quiet retry when a read failed, since the page already raised it', () => {
    const retry = vi.fn();
    render(
      <MemoryRouter>
        <LatestDocuments items={[]} currency="USD" loading={false} onRetry={retry} canCompose />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByRole('status').textContent).toContain('Sales documents did not load');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(retry).toHaveBeenCalledOnce();
  });

  it('dates each document with its full day as the tooltip, and keeps the column when a date is missing', () => {
    render(
      <MemoryRouter>
        <LatestDocuments
          items={[
            {
              kind: 'invoice',
              row: { id: 'i1', invoice_number: 'INV-1', total: 5 },
              at: '2026-11-30T22:00:00Z',
            },
            { kind: 'quotation', row: { id: 'q1', quotation_number: 'Q-1', total: 5 }, at: '' },
          ]}
          currency="USD"
          loading={false}
          onRetry={undefined}
          canCompose
        />
      </MemoryRouter>,
    );
    const [dated, undated] = screen.getAllByRole('link');
    const time = dated?.querySelector('time');
    expect(time?.getAttribute('dateTime')).toBe('2026-11-30');
    expect(time?.getAttribute('title')).toBeTruthy();
    expect(undated?.querySelector('time')).toBeNull();
    expect(undated?.children).toHaveLength(dated?.children.length ?? 0);
  });

  it('invites a first document when nothing failed and there are none', () => {
    render(
      <MemoryRouter>
        <LatestDocuments items={[]} currency="USD" loading={false} onRetry={undefined} canCompose />
      </MemoryRouter>,
    );
    expect(screen.getByText('No sales documents yet')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'New document' })).toBeTruthy();
  });
});

describe('PastDueList', () => {
  it('drills into an aging bucket and clears it', () => {
    const rows = [
      { id: 'i1', invoice_number: 'INV-1', due_at: '2026-11-01', balance_due: 12 },
      { id: 'i2', invoice_number: 'INV-2', due_at: '2026-12-01', balance_due: 18 },
    ];
    const today = '2026-12-21';
    render(
      <MemoryRouter>
        <PastDueList
          aging={overdueAging(rows, today)}
          rows={rows}
          today={today}
          currency="USD"
          compact={String}
        />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: /^31–60 days/ }));
    expect(screen.getByText('INV-1')).toBeTruthy();
    expect(screen.queryByText('INV-2')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'All overdue invoices' }));
    expect(screen.getByText('INV-2')).toBeTruthy();
  });
  it('counts days late from the due day of the company', () => {
    setCompanyTimeZone('Africa/Cairo');
    try {
      render(
        <MemoryRouter>
          <PastDueList
            aging={[]}
            rows={[{ id: 'i1', invoice_number: 'INV-1', due_at: '2026-12-20T22:30:00Z' }]}
            today="2026-12-22"
            currency="EGP"
            compact={String}
          />
        </MemoryRouter>,
      );
      expect(screen.getByText('1d late')).toBeTruthy();
    } finally {
      setCompanyTimeZone(undefined);
    }
  });
});
