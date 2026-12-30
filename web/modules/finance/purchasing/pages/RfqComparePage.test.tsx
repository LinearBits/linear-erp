/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import RfqComparePage from './RfqComparePage';

const mocks = vi.hoisted(() => ({
  createEntity: vi.fn(),
  callErpFunction: vi.fn(),
  rfqStatus: 'sent',
  rfqError: null as string | null,
  quotes: [] as Record<string, unknown>[],
  denied: new Set<string>(),
  keys: [] as string[],
}));

const RFQ = {
  id: 'r1',
  rfq_number: 'RFQ-1',
  title: 'Office chairs',
  status: 'sent',
  due_date: '2026-12-10',
  items: [{ product_id: 'p1', quantity: 10 }],
  supplier_ids: ['s1', 's2'],
};
const QUOTE = {
  id: 'q1',
  quote_number: 'Q-1',
  supplier_id: 's1',
  supplier_name: 'Acme Supplies',
  total_amount: 500,
  lead_time_days: 5,
  valid_until: '2026-12-31',
  status: 'received',
  items: [{ product_id: 'p1', unit_price: 50 }],
};

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.callErpFunction,
  createEntity: mocks.createEntity,
  fetchEntitiesById: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const base = { error: null, loading: false, reload: vi.fn(), updatedAt: Date.now() - 60_000 };
    if (key === null) return { ...base, data: undefined, updatedAt: null };
    mocks.keys.push(key);
    if (key.startsWith('entity:RFQ:compare:'))
      return { ...base, data: { ...RFQ, status: mocks.rfqStatus }, error: mocks.rfqError };
    if (key.startsWith('entity:VendorQuotation:compare:'))
      return { ...base, data: { items: mocks.quotes, total: mocks.quotes.length } };
    if (key.startsWith('entity:Product:')) return { ...base, data: new Map([['p1', 'Chair']]) };
    return {
      ...base,
      data: new Map([
        ['s1', 'Acme Supplies'],
        ['s2', 'Zenith Parts'],
      ]),
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      {actions}
      {children}
    </main>
  ),
}));

const page = () => (
  <MemoryRouter initialEntries={['/erp/purchasing/rfqs/r1']}>
    <Routes>
      <Route path="/erp/purchasing/rfqs/:id" element={<RfqComparePage />} />
    </Routes>
  </MemoryRouter>
);

function renderPage() {
  const view = render(page());
  return () => view.rerender(page());
}

function leaving(): boolean {
  const event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
}

beforeEach(() => {
  mocks.rfqStatus = 'sent';
  mocks.rfqError = null;
  mocks.quotes = [QUOTE];
  mocks.denied.clear();
  mocks.keys = [];
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('RfqComparePage', () => {
  it('retains the request details without reading protected quote or vendor records', () => {
    mocks.denied.add('vendorquotation:view');
    renderPage();
    expect(screen.getByText('Quote access required')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open record' })).toBeTruthy();
    expect(screen.queryByText('Acme Supplies')).toBeNull();
    expect(screen.queryByRole('table')).toBeNull();
    expect(mocks.keys.some((key) => /^entity:(Vendor|VendorQuotation|Product):/.test(key))).toBe(
      false,
    );
  });

  it('narrows the comparison to one quote, keeping ranks from the complete set', () => {
    mocks.quotes.push({
      ...QUOTE,
      id: 'q2',
      quote_number: 'Q-2',
      supplier_id: 's2',
      supplier_name: 'Zenith Parts',
      total_amount: 620,
      items: [{ product_id: 'p1', unit_price: 62 }],
      valid_until: '2099-12-31',
    });
    mocks.quotes[0] = { ...QUOTE, valid_until: '2099-12-31' };
    const rerender = renderPage();
    const region = screen.getByRole('region', { name: 'Supplier quote comparison' });
    const table = within(region).getByRole('table');
    expect(region.tabIndex).toBe(0);
    expect(within(table).getByText('Lowest')).toBeTruthy();
    const filter = screen.getByRole('combobox', { name: 'Show supplier quote' });
    fireEvent.change(filter, { target: { value: 'q2' } });
    expect(within(table).getByText('Zenith Parts')).toBeTruthy();
    expect(within(table).queryByText('Acme Supplies')).toBeNull();
    expect(within(table).queryByText('Lowest')).toBeNull();
    expect(within(table).getByRole('button', { name: 'Award to Zenith Parts' })).toBeTruthy();
    mocks.quotes = [QUOTE];
    rerender();
    expect(screen.queryByRole('combobox', { name: 'Show supplier quote' })).toBeNull();
    expect(within(table).getByText('Acme Supplies')).toBeTruthy();
  });

  it('sorts current complete quotes by price or lead time and shows the difference and supplier notes', () => {
    const first = { ...QUOTE, valid_until: '2099-12-31' };
    const second = {
      ...first,
      id: 'q2',
      supplier_name: 'Zenith Parts',
      total_amount: 420,
      lead_time_days: 10,
      notes: 'Includes shipping',
      items: [{ product_id: 'p1', unit_price: 42 }],
    };
    mocks.quotes = [
      first,
      second,
      { ...first, id: 'q3', supplier_name: 'Expired offer', valid_until: '2001-01-01' },
    ];
    renderPage();
    const table = within(screen.getByRole('region', { name: 'Supplier quote comparison' }));
    const sort = screen.getByRole('combobox', { name: 'Sort supplier quotes' });
    fireEvent.change(sort, { target: { value: 'total' } });
    expect(table.getAllByRole('columnheader')[1]?.textContent).toContain('Zenith Parts');
    expect(table.getByText('$80.00 above lowest')).toBeTruthy();
    expect(table.getByText('Includes shipping')).toBeTruthy();
    fireEvent.change(sort, { target: { value: 'lead' } });
    expect(table.getAllByRole('columnheader')[1]?.textContent).toContain('Acme Supplies');
    fireEvent.click(screen.getByRole('switch', { name: 'Current, complete only' }));
    expect(table.queryByText('Expired offer')).toBeNull();
    expect(table.getAllByRole('columnheader')).toHaveLength(3);
  });

  it('dismisses a confirmation when a refresh replaces the selected quote', () => {
    const rerender = renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Award to Acme Supplies' }));
    expect(screen.getByRole('alertdialog')).toBeTruthy();
    mocks.quotes = [{ ...QUOTE, total_amount: 990 }];
    rerender();
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByText(/The quote changed/)).toBeTruthy();
    expect(mocks.callErpFunction).not.toHaveBeenCalled();
  });

  it('lines the quotes up side by side and says when they were read', () => {
    renderPage();
    const table = screen.getByRole('table', { name: 'Unit prices and line totals per supplier' });
    expect(table.textContent).toContain('Acme Supplies');
    expect(table.querySelector('time[datetime="2026-12-31"]')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Award to Acme Supplies' })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('marks a line left without a price on the line itself and focuses it', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Log quote' }));
    const price = screen.getByRole('spinbutton', { name: 'Unit price of Chair' });
    expect(price.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(price);
    const message = document.getElementById(price.getAttribute('aria-describedby') ?? '');
    expect(message?.textContent).toBe('Enter the unit price they quoted.');
    expect(mocks.createEntity).not.toHaveBeenCalled();
    fireEvent.change(price, { target: { value: '45' } });
    expect(price.getAttribute('aria-invalid')).toBeNull();
  });

  it('asks before the tab closes with a quote half typed, and not once it is logged', async () => {
    mocks.createEntity.mockResolvedValueOnce({ id: 'q2' });
    renderPage();
    expect(leaving()).toBe(false);
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Unit price of Chair' }), {
      target: { value: '45' },
    });
    expect(leaving()).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Log quote' }));
    await waitFor(() => expect(mocks.createEntity).toHaveBeenCalledOnce());
    await waitFor(() => expect(leaving()).toBe(false));
    expect(mocks.createEntity.mock.calls[0]?.[1]).toMatchObject({
      rfq_id: 'r1',
      supplier_id: 's2',
      items: [{ product_id: 'p1', unit_price: 45 }],
    });
  });
  it('asks whose prices these are when someone else logs that supplier first', async () => {
    mocks.quotes = [];
    const rerender = renderPage();
    const price = screen.getByRole<HTMLInputElement>('spinbutton', {
      name: 'Unit price of Chair',
    });
    fireEvent.change(price, { target: { value: '45' } });
    mocks.quotes = [QUOTE];
    rerender();
    const supplier = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Supplier' });
    expect(supplier.value).toBe('');
    expect(price.value).toBe('45');
    expect(screen.getByText(/Acme Supplies already has a quote/)).toBeTruthy();
    fireEvent.submit(price.closest('form')!);
    expect(mocks.createEntity).not.toHaveBeenCalled();
    fireEvent.change(supplier, { target: { value: 's2' } });
    expect(screen.queryByText(/already has a quote/)).toBeNull();
    mocks.createEntity.mockResolvedValueOnce({ id: 'q2' });
    fireEvent.submit(price.closest('form')!);
    await waitFor(() => expect(mocks.createEntity).toHaveBeenCalledOnce());
    expect(mocks.createEntity.mock.calls[0]?.[1]).toMatchObject({ supplier_id: 's2' });
    await waitFor(() => expect(leaving()).toBe(false));
  });

  it('focuses the line without a price again on every failed submit', () => {
    renderPage();
    const submit = screen.getByRole('button', { name: 'Log quote' });
    fireEvent.click(submit);
    const price = screen.getByRole('spinbutton', { name: 'Unit price of Chair' });
    expect(document.activeElement).toBe(price);
    screen.getByRole('textbox', { name: 'Their quote number' }).focus();
    fireEvent.click(submit);
    expect(document.activeElement).toBe(price);
    expect(mocks.createEntity).not.toHaveBeenCalled();
  });

  it('moves focus to the closing note once the last supplier has quoted', async () => {
    mocks.createEntity.mockResolvedValueOnce({ id: 'q2' });
    const rerender = renderPage();
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Unit price of Chair' }), {
      target: { value: '45' },
    });
    const submit = screen.getByRole('button', { name: 'Log quote' });
    submit.focus();
    fireEvent.click(submit);
    await waitFor(() => expect(leaving()).toBe(false));
    mocks.quotes = [
      QUOTE,
      { ...QUOTE, id: 'q2', supplier_id: 's2', supplier_name: 'Zenith Parts' },
    ];
    rerender();
    expect(screen.queryByRole('button', { name: 'Log quote' })).toBeNull();
    expect(document.activeElement?.textContent).toContain('Every supplier asked has quoted.');
  });

  it('moves focus to the award note once the Award buttons are gone', async () => {
    mocks.callErpFunction.mockResolvedValueOnce({
      purchase_order_id: 'po-7',
      order_number: 'PO-7',
    });
    const rerender = renderPage();
    const award = screen.getByRole('button', { name: 'Award to Acme Supplies' });
    award.focus();
    fireEvent.click(award);
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', {
        name: 'Award and raise order',
      }),
    );
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
    expect(document.activeElement).toBe(award);
    expect(mocks.callErpFunction).toHaveBeenCalledWith('awardRfq', {
      rfq_id: 'r1',
      quotation_id: 'q1',
    });
    mocks.rfqStatus = 'awarded';
    rerender();
    expect(screen.queryByRole('button', { name: 'Award to Acme Supplies' })).toBeNull();
    expect(document.activeElement?.textContent).toContain('Draft purchase order PO-7');
  });

  it('keeps focus on Log quote while the quote saves', async () => {
    let save: (value: unknown) => void = () => undefined;
    mocks.createEntity.mockReturnValueOnce(
      new Promise((resolve) => {
        save = resolve;
      }),
    );
    renderPage();
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Unit price of Chair' }), {
      target: { value: '45' },
    });
    const submit = screen.getByRole('button', { name: 'Log quote' });
    submit.focus();
    fireEvent.click(submit);
    await waitFor(() => expect(submit.getAttribute('aria-disabled')).toBe('true'));
    expect(document.activeElement).toBe(submit);
    fireEvent.click(submit);
    expect(mocks.createEntity).toHaveBeenCalledOnce();
    save({ id: 'q2' });
    await waitFor(() => expect(submit.getAttribute('aria-disabled')).toBeNull());
    expect(document.activeElement).toBe(submit);
  });

  it('moves focus to the closing note after the last quote is sent from a price with Enter', async () => {
    mocks.createEntity.mockResolvedValueOnce({ id: 'q2' });
    const rerender = renderPage();
    const price = screen.getByRole('spinbutton', { name: 'Unit price of Chair' });
    fireEvent.change(price, { target: { value: '45' } });
    price.focus();
    const form = price.closest('form');
    expect(form?.classList.contains('erp-stack')).toBe(true);
    fireEvent.submit(form!);
    await waitFor(() => expect(mocks.createEntity).toHaveBeenCalledOnce());
    await waitFor(() => expect(leaving()).toBe(false));
    expect(document.activeElement).toBe(price);
    mocks.quotes = [
      QUOTE,
      { ...QUOTE, id: 'q2', supplier_id: 's2', supplier_name: 'Zenith Parts' },
    ];
    rerender();
    expect(document.activeElement?.textContent).toContain('Every supplier asked has quoted.');
  });

  it('keeps the comparison under a quiet notice when a refresh of the RFQ fails', () => {
    mocks.rfqError = 'Server unavailable';
    renderPage();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen.getByText(/Could not load the latest RFQ\./);
    expect(notice.closest('[role="status"]')).toBeTruthy();
    expect(
      screen.getByRole('table', { name: 'Unit prices and line totals per supplier' }),
    ).toBeTruthy();
  });

  it('keeps the quote form off paper without a wrapper', () => {
    renderPage();
    const section = document.getElementById('log-quote');
    expect(section?.tagName).toBe('SECTION');
    expect(section?.getAttribute('data-print')).toBe('hide');
    expect(section?.parentElement?.closest('[data-print]')).toBeNull();
  });
});
