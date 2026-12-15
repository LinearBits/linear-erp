// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { dayMediumLabel } from '@erp/kit/days';

const read: { data: unknown; errorStatus: number | null } = { data: null, errorStatus: null };
const reload = vi.fn();
const keys: (string | null)[] = [];
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    keys.push(key);
    return {
      data: key ? read.data : null,
      loading: false,
      errorStatus: read.errorStatus,
      error: read.errorStatus ? 'Unavailable' : null,
      reload,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));

import { DeferredRevenue } from './DeferredRevenue';

afterEach(() => {
  cleanup();
  keys.length = 0;
  read.data = null;
  read.errorStatus = null;
  reload.mockClear();
});

const schedule = {
  currency: 'USD',
  deferred: 1000,
  recognized: 200,
  cancelled: 0,
  lines: [
    {
      id: 'l3',
      invoice_id: 'inv-1',
      source_type: 'invoice',
      period_start: '2027-03-01',
      period_end: '2027-03-31',
      recognition_date: '2027-03-31',
      amount: 100,
      status: 'pending',
    },
    {
      id: 'l2',
      invoice_id: 'inv-1',
      source_type: 'invoice',
      period_start: '2027-02-01',
      period_end: '2027-02-28',
      recognition_date: '2027-02-28',
      amount: 100,
      status: 'recognized',
    },
  ],
};

describe('DeferredRevenue', () => {
  it('allows retry after a failed server read, while hiding refused snapshots', () => {
    read.errorStatus = 503;
    const view = render(<DeferredRevenue enabled />);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledOnce();
    read.data = schedule;
    read.errorStatus = 403;
    view.rerender(<DeferredRevenue enabled />);
    expect(view.container.textContent).toBe('');
  });

  it('shows recognised and deferred revenue and the next month ends', () => {
    read.data = schedule;
    render(<DeferredRevenue enabled />);
    const section = screen.getByText('Deferred revenue').closest('section') as HTMLElement;
    expect(within(section).getByText(/200\.00 recognised/)).toBeTruthy();
    expect(within(section).getByText(/1,000\.00 billed ahead of the service/)).toBeTruthy();
    expect(within(section).getByText(dayMediumLabel('2027-03-31'))).toBeTruthy();
    expect(within(section).queryByText(dayMediumLabel('2027-02-28'))).toBeNull();
  });

  it('reads nothing and shows nothing when off, or when no plan spreads its revenue', () => {
    read.data = schedule;
    const { container } = render(<DeferredRevenue enabled={false} />);
    expect(keys).toEqual([null]);
    expect(container.textContent).toBe('');
    cleanup();
    read.data = { ...schedule, deferred: 0, recognized: 0, lines: [] };
    expect(render(<DeferredRevenue enabled />).container.textContent).toBe('');
  });
});
