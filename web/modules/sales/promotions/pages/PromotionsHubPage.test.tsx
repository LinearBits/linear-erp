// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { addDays, dayShortLabel, localIsoDay } from '@erp/kit/days';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const today = localIsoDay();
const hub = {
  rows: [
    {
      id: 'p1',
      name: 'Winter sale',
      promotion_type: 'percentage',
      status: 'active',
      discount_value: 15,
      ends_at: addDays(today, 2),
      current_uses: 4,
      max_uses: 10,
    },
    {
      id: 'p2',
      name: 'Spring launch',
      promotion_type: 'fixed_amount',
      status: 'draft',
      discount_value: 5,
      starts_at: addDays(today, 20),
      current_uses: 0,
    },
  ],
  total: 40,
  counts: { draft: 1, active: 1, paused: 0, expired: 0, cancelled: 0 },
};

const reload = vi.fn();
const read: { data: unknown; error: string | null } = {
  data: hub,
  error: null,
};
const callErpFunction = vi.fn();
const denied = new Set<string>();
const announce = vi.hoisted(() => vi.fn());

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    ...read,
    loading: false,
    reload,
    updatedAt: read.data ? Date.now() - 60_000 : null,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
  listEntities: vi.fn(),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ entity, onChange }: { entity: string; onChange: (id: string) => void }) =>
    entity === 'Product' ? (
      <button tabIndex={0} type="button" onClick={() => onChange('product-1')}>
        Choose product
      </button>
    ) : null,
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () => new Map([['promo-1', 'Winter sale']]),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import PromotionsHubPage from './PromotionsHubPage';

afterEach(() => {
  cleanup();
  reload.mockClear();
  callErpFunction.mockReset();
  announce.mockClear();
  read.data = hub;
  read.error = null;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Where() {
  const location = useLocation();
  return <p data-testid="where">{`${location.pathname}${location.search}`}</p>;
}

function renderHub() {
  render(
    <MemoryRouter initialEntries={['/erp/promotions']}>
      <Routes>
        <Route path="*" element={<PromotionsHubPage />} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
}

describe('PromotionsHubPage', () => {
  it('combines coupon search, status, type and remaining uses on the latest offers', () => {
    read.data = {
      ...hub,
      rows: [
        { ...hub.rows[0], coupon_code: 'SNOW', requires_coupon_code: true, current_uses: 9 },
        hub.rows[1],
      ],
    };
    renderHub();
    const latest = within(screen.getByRole('region', { name: /^Latest promotions/ }));
    fireEvent.change(latest.getByRole('searchbox', { name: 'Search promotions' }), {
      target: { value: 'snow' },
    });
    fireEvent.change(latest.getByRole('combobox', { name: 'Promotion status' }), {
      target: { value: 'active' },
    });
    fireEvent.change(latest.getByRole('combobox', { name: 'Rule type' }), {
      target: { value: 'percentage' },
    });
    fireEvent.change(latest.getByRole('combobox', { name: 'Usage limit' }), {
      target: { value: 'low' },
    });
    expect(latest.getByText('1 left')).toBeTruthy();
    expect(latest.queryByText('Spring launch')).toBeNull();
    fireEvent.change(latest.getByRole('combobox', { name: 'Usage limit' }), {
      target: { value: 'exhausted' },
    });
    expect(latest.getByRole('button', { name: /Download promotions/ })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.click(latest.getByRole('button', { name: 'Clear filters' }));
    expect(latest.getByText('Spring launch')).toBeTruthy();
  });

  it('shows more rows of the sample without dropping the filter', () => {
    read.data = {
      ...hub,
      rows: Array.from({ length: 12 }, (_, i) => ({
        ...hub.rows[0],
        id: String(i),
        name: `Deal ${i}`,
      })),
    };
    renderHub();
    const latest = within(screen.getByRole('region', { name: /^Latest promotions/ }));
    fireEvent.change(latest.getByRole('combobox', { name: 'Promotion status' }), {
      target: { value: 'active' },
    });
    const list = latest.getByRole('list', { name: 'Latest promotions' });
    expect(list.children).toHaveLength(10);
    fireEvent.click(latest.getByRole('button', { name: 'Show more promotions' }));
    expect(list.children).toHaveLength(12);
    expect(latest.getByRole('combobox', { name: 'Promotion status' })).toHaveProperty(
      'value',
      'active',
    );
  });

  it('shows what ends this week with its day, and when the figures were read', () => {
    renderHub();
    expect(screen.getByLabelText('Promotion figures')).toBeTruthy();
    const ending = screen.getByRole('list', {
      name: 'Promotions ending this week',
    });
    expect(ending.textContent).toContain('Winter sale');
    const ends = ending.querySelector('time');
    expect(ends?.getAttribute('dateTime')).toBe(addDays(today, 2));
    expect(ends?.textContent).toBe(dayShortLabel(addDays(today, 2)));
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect(screen.getByText('Showing 2 of 40 promotions')).toBeTruthy();
  });

  it('opens a new promotion from the header button or the n key', () => {
    renderHub();
    const create = screen.getByRole('link', { name: 'New promotion' });
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(screen.getByTestId('where').textContent).toBe('/erp/promotions/all?new=1');
  });

  it('tells latest promotions that have all ended apart from having none', () => {
    read.data = {
      ...hub,
      rows: hub.rows.map((row) => ({ ...row, status: 'expired' })),
    };
    renderHub();
    const latest = screen.getByRole('region', { name: /^Latest promotions/ });
    fireEvent.click(within(latest).getByRole('switch', { name: 'Hide ended' }));
    expect(within(latest).getByText('No running promotions')).toBeTruthy();
    expect(
      within(latest).getByText('The latest promotions have all expired or been cancelled.'),
    ).toBeTruthy();
    expect(within(latest).queryByText(/^Showing/)).toBeNull();
    const showEnded = within(latest).getByRole('button', {
      name: 'Show ended',
    });
    showEnded.focus();
    fireEvent.click(showEnded);
    expect(
      within(latest).getAllByRole('link', {
        name: /Winter sale|Spring launch/,
      }),
    ).toHaveLength(2);
    expect(latest.contains(document.activeElement)).toBe(true);
  });

  it('keeps the figures and says so quietly when a refresh fails', () => {
    read.error = 'The server is away.';
    renderHub();
    expect(screen.queryByRole('alert')).toBeNull();
    const failed = screen
      .getAllByRole('status')
      .find((node) => node.textContent?.includes('Could not load promotions.'));
    if (!failed) throw new Error('no refresh failure');
    expect(screen.getByLabelText('Promotion figures')).toBeTruthy();
    expect(announce).toHaveBeenCalledWith(
      'Could not load promotions. The server is away.',
      'polite',
      { merge: true },
    );
    fireEvent.click(within(failed).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('offers a retry instead of empty panels when nothing could be read', () => {
    read.data = undefined;
    read.error = 'The server is away.';
    renderHub();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load promotions.');
    expect(screen.queryByText('Nothing ends this week')).toBeNull();
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('evaluates the test cart when its form is submitted', () => {
    callErpFunction.mockResolvedValue({
      cart_total: 100,
      final_total: 85,
      total_discount: 15,
    });
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: 'Test promotions' }));
    const form = screen.getByRole('form', { name: 'Test cart' });
    fireEvent.click(within(form).getByText('Choose product'));
    fireEvent.change(within(form).getByRole('textbox', { name: 'Coupon code (optional)' }), {
      target: { value: ' SAVE15 ' },
    });
    fireEvent.submit(form);
    expect(callErpFunction).toHaveBeenCalledWith(
      'applyPromotions',
      expect.objectContaining({
        items: [{ product_id: 'product-1', quantity: 1 }],
        coupons: ['SAVE15'],
      }),
    );
  });

  it('offers the test cart only to someone who may ring up a sale', () => {
    denied.add('sale:create');
    try {
      renderHub();
      expect(screen.queryByRole('button', { name: 'Test promotions' })).toBeNull();
    } finally {
      denied.delete('sale:create');
    }
  });
});
