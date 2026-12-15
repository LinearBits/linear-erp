/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { formatMoney } from '@erp/kit/format';
import { CustomerDocuments, type DocumentKind } from './CustomerDocuments';

const mocks = vi.hoisted(() => ({
  keys: [] as string[],
  reload: vi.fn(),
  read: {
    data: { items: [], total: 45 } as { items: unknown[]; total: number } | undefined,
    error: null as string | null,
  },
}));

vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key) mocks.keys.push(key);
    return { ...mocks.read, loading: false, errorStatus: null, reload: mocks.reload };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));

const wrap = (children: ReactNode) => <MemoryRouter>{children}</MemoryRouter>;
const view = (kind: DocumentKind) =>
  wrap(<CustomerDocuments kind={kind} customerId="c1" name="Ana" />);
const lastKey = (entity: string) =>
  mocks.keys.filter((k) => k.startsWith(`entity:${entity}:`)).at(-1);

beforeEach(() => {
  mocks.keys = [];
  mocks.read.data = { items: [], total: 45 };
  mocks.read.error = null;
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('CustomerDocuments', () => {
  it('starts each kind of document on its first page', () => {
    const { rerender } = render(view('orders'));
    fireEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(lastKey('SalesOrder')).toMatch(/:1$/);

    rerender(view('invoices'));
    expect(lastKey('Invoice')).toMatch(/:0$/);
  });

  it('shows the section failure card, not an empty table, when a list does not load', () => {
    mocks.read.data = undefined;
    mocks.read.error = 'Network down';
    render(view('orders'));
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load sales orders.');
    expect(alert.textContent).toContain('Network down');
    expect(screen.queryByRole('table')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });

  it('keeps the rows read beside a quiet notice when a reload fails', () => {
    mocks.read.data = { items: [{ id: 'o1', order_number: 'SO-1' }], total: 1 };
    mocks.read.error = 'Network down';
    render(view('orders'));
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen.getByText('Could not load sales orders. Network down');
    expect(notice.closest('[role="status"]')).toBeTruthy();
    expect(screen.getByRole('table', { name: 'Sales orders' }).textContent).toContain('SO-1');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });

  it('writes an invoice’s amounts in its own currency, not the company’s', () => {
    mocks.read.data = {
      items: [
        { id: 'i1', invoice_number: 'INV-1', total: 300, balance_due: 100, currency: 'EUR' },
        { id: 'i2', invoice_number: 'INV-2', total: 40, balance_due: 0, currency: '' },
      ],
      total: 2,
    };
    render(view('invoices'));
    const table = screen.getByRole('table', { name: 'Invoices' }).textContent ?? '';
    expect(table).toContain(formatMoney(300, 'EUR'));
    expect(table).toContain(formatMoney(100, 'EUR'));
    expect(table).not.toContain(formatMoney(300, 'USD'));
    expect(table).toContain(formatMoney(40, 'USD'));
  });
});
