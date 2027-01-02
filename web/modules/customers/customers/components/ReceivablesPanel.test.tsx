/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { StatementAging } from '../lib/timeline';
import { ReceivablesPanel } from './ReceivablesPanel';

const mocks = vi.hoisted(() => ({
  statement: null as StatementAging | null,
  credit: null as unknown,
  creditError: null as string | null,
  reloadCredit: vi.fn(),
  can: true,
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key?.startsWith('finance:refundable-credit:')
      ? mocks.credit
      : key?.startsWith('entity:Account:')
        ? { items: [] }
        : mocks.statement,
    error: key?.startsWith('finance:refundable-credit:') ? mocks.creditError : null,
    errorStatus: null,
    loading: false,
    reload: key?.startsWith('finance:refundable-credit:') ? mocks.reloadCredit : vi.fn(),
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => mocks.can,
  useErpCurrency: () => 'USD',
}));

const statement = (balance: number, currency: string): StatementAging => ({
  balance,
  currency,
  from: '2026-09-01',
  to: '2026-11-30',
  buckets: [{ key: 'current', label: 'Not yet due', amount: balance }],
});

const prefilled = () =>
  new URL(
    screen.getByRole('link', { name: 'Record payment' }).getAttribute('href') ?? '',
    'http://erp.test',
  ).searchParams.get('amount');

afterEach(() => {
  cleanup();
  mocks.credit = null;
  mocks.creditError = null;
  mocks.reloadCredit.mockClear();
  mocks.can = true;
});

describe('ReceivablesPanel', () => {
  it('prefills the payment to the statement currency’s decimals', () => {
    mocks.statement = statement(12.3456, 'KWD');
    render(
      <MemoryRouter>
        <ReceivablesPanel customerId="c1" />
      </MemoryRouter>,
    );
    expect(prefilled()).toBe('12.346');
  });

  it('rounds a two-decimal currency to cents and a whole-unit one to units', () => {
    mocks.statement = statement(12.3456, 'USD');
    const { unmount } = render(
      <MemoryRouter>
        <ReceivablesPanel customerId="c1" />
      </MemoryRouter>,
    );
    expect(prefilled()).toBe('12.35');
    unmount();
    mocks.statement = statement(1234.5, 'JPY');
    render(
      <MemoryRouter>
        <ReceivablesPanel customerId="c1" />
      </MemoryRouter>,
    );
    expect(prefilled()).toBe('1235');
  });

  it('offers "Refund credit" only while the customer has credit', () => {
    mocks.statement = statement(-150, 'USD');
    mocks.credit = { currencies: [{ currency: 'USD', available: 0 }] };
    const { unmount } = render(
      <MemoryRouter>
        <ReceivablesPanel customerId="c1" />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('button', { name: 'Refund credit' })).toBeNull();
    unmount();
    mocks.credit = { currencies: [{ currency: 'USD', available: 150, sources: [] }] };
    render(
      <MemoryRouter>
        <ReceivablesPanel customerId="c1" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Refund credit' }));
    expect(screen.getByRole('dialog', { name: /Refund credit/ })).toBeTruthy();
    expect(screen.getByText(/has \$150\.00 of credit/)).toBeTruthy();
  });

  it('shows a failed credit preview and retries without offering a stale balance', () => {
    mocks.statement = statement(-150, 'USD');
    mocks.credit = { currencies: [{ currency: 'USD', available: 150 }] };
    mocks.creditError = 'Refunds support up to 10000 open payments per customer or supplier.';
    render(
      <MemoryRouter>
        <ReceivablesPanel customerId="c1" />
      </MemoryRouter>,
    );
    expect(screen.getByRole('alert').textContent).toContain(mocks.creditError);
    expect(screen.queryByRole('button', { name: 'Refund credit' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reloadCredit).toHaveBeenCalledOnce();
  });

  it('hides "Refund credit" from someone who cannot record payments', () => {
    mocks.statement = statement(-150, 'USD');
    mocks.credit = { currencies: [{ currency: 'USD', available: 150 }] };
    mocks.can = false;
    render(
      <MemoryRouter>
        <ReceivablesPanel customerId="c1" />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('button', { name: 'Refund credit' })).toBeNull();
  });
});
