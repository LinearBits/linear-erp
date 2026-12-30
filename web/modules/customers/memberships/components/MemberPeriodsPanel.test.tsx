// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const read = vi.hoisted(() => ({
  data: undefined as unknown,
  error: null as string | null,
  reload: vi.fn(),
  invoiceAccess: true,
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ ...read, lastError: null, loading: false }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => read.invoiceAccess }));

import { MemberPeriodsPanel } from './MemberPeriodsPanel';

afterEach(() => {
  cleanup();
  read.data = undefined;
  read.error = null;
  read.invoiceAccess = true;
});

const show = () =>
  render(
    <MemoryRouter>
      <MemberPeriodsPanel memberId="m1" />
    </MemoryRouter>,
  );

const period = {
  member_id: 'm1',
  period_id: 'p1',
  starts_on: '2027-01-01',
  ends_on: '2027-12-31',
  price: 120,
  currency: 'USD',
  tier_name: 'Gold',
  invoice_id: 'i1',
  invoice_number: 'INV-9',
  started: true,
  reversed: false,
};

describe('MemberPeriodsPanel', () => {
  it('separates started prices by currency and filters out reversed and pending periods', () => {
    read.data = {
      periods: [
        { ...period, starts_on: '2000-01-01', ends_on: '2000-12-31' },
        {
          ...period,
          period_id: 'p2',
          currency: 'EUR',
          price: 75,
          tier_name: 'Silver',
          starts_on: '2099-01-01',
          ends_on: '2099-12-31',
        },
        { ...period, period_id: 'p3', started: false },
        { ...period, period_id: 'p4', reversed: true },
      ],
    };
    show();
    expect(screen.getByText(/Started periods before tax: \$120\.00 · €75\.00/)).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Period status' }), {
      target: { value: 'Upcoming' },
    });
    expect(screen.getByText(/Silver/)).toBeTruthy();
    expect(screen.queryByText(/Gold/)).toBeNull();
    expect(screen.getByRole('button', { name: /Download periods/ })).toHaveProperty(
      'disabled',
      false,
    );
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a paid period' }), {
      target: { value: 'Gold' },
    });
    expect(screen.getByText('No matching periods.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getAllByRole('listitem')).toHaveLength(4);
  });

  it('keeps private invoice numbers out of search for someone without invoice access', () => {
    read.invoiceAccess = false;
    read.data = { periods: [period] };
    show();
    expect(screen.queryByRole('link', { name: 'Invoice INV-9' })).toBeNull();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a paid period' }), {
      target: { value: 'INV-9' },
    });
    expect(screen.getByText('No matching periods.')).toBeTruthy();
  });

  it('lists each paid period with its invoice, and says what became of it', () => {
    read.data = {
      periods: [
        { ...period, period_id: 'p3', started: false },
        { ...period, period_id: 'p2', reversed: true },
        period,
      ],
    };
    show();
    const links = screen.getAllByRole('link', { name: 'Invoice INV-9' });
    expect(links).toHaveLength(3);
    expect(links[0]?.getAttribute('href')).toContain('/sales/invoices?record=i1');
    expect(screen.getByText('Starts when its invoice is issued')).toBeTruthy();
    expect(screen.getByText('Taken back with its invoice')).toBeTruthy();
  });

  it('says so when nothing was sold, and offers another try when it could not be read', () => {
    read.data = { periods: [] };
    show();
    expect(screen.getByText('Nothing sold yet')).toBeTruthy();
    cleanup();
    read.data = undefined;
    read.error = 'The server is away.';
    show();
    fireEvent.click(screen.getByRole('button', { name: /again|retry/i }));
    expect(read.reload).toHaveBeenCalled();
  });
});
