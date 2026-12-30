/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { listEntities } from '@erp-platform/api/client';
import { loadCoupons, loadRedemptions } from '../lib/couponsLoad';
import CouponUsagePage from './CouponUsagePage';

const coupons = {
  items: [
    {
      id: 'c1',
      code: 'SAVE10',
      discount_type: 'percentage',
      discount_value: 10,
      current_uses: 2,
      max_uses: 10,
    },
    {
      id: 'c2',
      code: 'AUTUMN',
      discount_type: 'percentage',
      discount_value: 5,
      current_uses: 1,
      valid_to: '2020-01-01',
    },
  ],
  total: 2,
};
const redemptions = {
  rows: [
    { id: 'r1', coupon_id: 'c1', discount_amount: 4, created_at: new Date().toISOString() },
    { id: 'r2', coupon_id: 'c1', discount_amount: 6, created_at: new Date().toISOString() },
  ],
  total: 2,
  capped: false,
};

const state = vi.hoisted(() => ({ noCoupons: false, everAdded: 0, failed: false }));

vi.mock('@erp-platform/api/client', () => ({ createEntity: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key?.endsWith(':ever')
      ? { items: [], total: state.everAdded }
      : !key?.startsWith('entity:Coupon:')
        ? state.failed
          ? undefined
          : redemptions
        : state.noCoupons
          ? { items: [], total: 0 }
          : coupons,
    error: state.failed && key?.startsWith('entity:CouponRedemption:') ? 'Failed' : null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: Date.now(),
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      <header>{actions}</header>
      {children}
    </main>
  ),
}));
vi.mock('@erp/components/charts/TrendChart', () => ({
  TrendChart: ({ title }: { title: string }) => <figure aria-label={title} />,
}));

function Location() {
  const { pathname, search } = useLocation();
  return <output data-testid="location">{`${pathname}${search}`}</output>;
}

function renderPage(entry = '/erp/sales/coupon-usage') {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <CouponUsagePage />
      <Location />
    </MemoryRouter>,
  );
}

const codes = () =>
  within(screen.getByRole('table', { name: 'Coupons by use' }))
    .getAllByRole('row')
    .slice(1, -1)
    .map((row) => within(row).getAllByRole('cell')[0]?.textContent);

afterEach(() => {
  cleanup();
  state.noCoupons = false;
  state.everAdded = 0;
  state.failed = false;
  coupons.items[0]!.current_uses = 2;
});

describe('CouponUsagePage', () => {
  it('includes coupons beyond the first requested page', async () => {
    vi.mocked(listEntities).mockImplementation(async (_, params) => ({
      items: [{ id: String(params?.page) }],
      total: 2,
      page: params?.page ?? 1,
      size: 1,
      hasMore: params?.page === 1,
    }));
    const result = await loadCoupons(new AbortController().signal);
    expect(result.items).toEqual([{ id: '1' }, { id: '2' }]);
  });

  it('keeps redemption amounts unknown on a failed read', () => {
    state.failed = true;
    renderPage();
    expect(screen.getByText('Redemptions did not load')).toBeTruthy();
    const table = screen.getByRole('table', { name: 'Coupons by use' });
    expect(table.textContent).not.toContain('$0.00');
    expect(within(table).getAllByText('—')).toHaveLength(6);
    expect(screen.queryByRole('switch', { name: 'Only codes redeemed' })).toBeNull();
  });

  it('searches codes, filters by limit and switches to a discount trend', () => {
    coupons.items[0]!.current_uses = 8;
    renderPage();
    fireEvent.change(screen.getByLabelText('Coupon attention'), { target: { value: 'limit' } });
    expect(screen.queryByText('AUTUMN')).toBeNull();
    fireEvent.change(screen.getByLabelText('Find a coupon by code or name'), {
      target: { value: 'AUT' },
    });
    expect(screen.getByText('No matching coupons')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('AUTUMN')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discount' }));
    expect(screen.getByRole('figure', { name: /^Coupon discount per day/ })).toBeTruthy();
  });
  it("reads redemptions from the viewer's midnight on the first day", async () => {
    vi.mocked(listEntities).mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      size: 200,
      hasMore: false,
    });
    await loadRedemptions('2026-11-01', new AbortController().signal);
    expect(vi.mocked(listEntities).mock.lastCall?.[1]?.filter).toEqual({
      created_at: { $gte: new Date(2026, 10, 1).toISOString() },
    });
  });

  it('lists the codes by redemptions with a totals row and when they were read', () => {
    renderPage();
    expect(codes()).toEqual(['SAVE10', 'AUTUMN']);
    const footer = screen.getAllByRole('row').at(-1)!;
    expect(footer.textContent).toContain('2 codes');
    expect(footer.textContent).toContain('$10.00');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('sorts by a column header, and keeps the order in the URL', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /^Code/ }));
    expect(codes()).toEqual(['AUTUMN', 'SAVE10']);
    expect(screen.getByTestId('location').textContent).toBe('/erp/sales/coupon-usage?sort=code');
  });

  it('opens in the order a link names', () => {
    renderPage('/erp/sales/coupon-usage?sort=-code');
    expect(codes()).toEqual(['SAVE10', 'AUTUMN']);
  });

  it('offers a first coupon to a shop that never had one', () => {
    state.noCoupons = true;
    renderPage();
    expect(screen.getByText('Add your first coupon')).toBeTruthy();
    expect(screen.queryByText('All coupons are archived')).toBeNull();
  });

  it('says every coupon is archived and opens the list that shows them', () => {
    state.noCoupons = true;
    state.everAdded = 2;
    renderPage();
    expect(screen.getByRole('heading', { name: 'All coupons are archived' })).toBeTruthy();
    expect(screen.queryByText('Add your first coupon')).toBeNull();
    expect(screen.getByRole('link', { name: 'Show archived' }).getAttribute('href')).toBe(
      '/erp/sales/coupons?archived=1',
    );
    expect(screen.getByRole('link', { name: 'New coupon' })).toBeTruthy();
  });

  it('offers a way out when the filters hide every code, and keeps them in the URL', () => {
    renderPage('/erp/sales/coupon-usage?show=scheduled');
    expect(screen.queryByText('Add your first coupon')).toBeNull();
    expect(screen.getByText('No coupons in this state')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByTestId('location').textContent).toBe('/erp/sales/coupon-usage');
    expect(codes()).toHaveLength(2);
  });

  it('moves a row cursor with j and opens the code with Enter', () => {
    renderPage();
    expect(
      screen.getByRole('button', { name: 'Batch codes' }).getAttribute('aria-keyshortcuts'),
    ).toBe('n');
    act(() => {
      fireEvent.keyDown(document.body, { key: 'j' });
    });
    act(() => {
      fireEvent.keyDown(document.body, { key: 'Enter' });
    });
    expect(screen.getByTestId('location').textContent).toBe('/erp/sales/coupons?record=c1');
  });

  it('opens the batch sheet with n', () => {
    renderPage();
    act(() => {
      fireEvent.keyDown(document.body, { key: 'n' });
    });
    expect(screen.getByRole('dialog', { name: 'Make a batch of codes' })).toBeTruthy();
  });
});
