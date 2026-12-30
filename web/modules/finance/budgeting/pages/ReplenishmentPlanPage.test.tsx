// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { ReplenishmentItem, ReplenishmentPlan } from '../lib/replenishment';

const item = (patch: Partial<ReplenishmentItem>): ReplenishmentItem => ({
  model_id: 'm1',
  model_name: 'Rice demand',
  product_id: 'p1',
  product_name: 'Basmati rice',
  sku: 'R-1',
  warehouse_id: '',
  supplier_id: 'v1',
  unit_cost: 2.5,
  lead_time_days: 5,
  lead_time_set: true,
  stale: false,
  spread_unknown: false,
  urgency: 'order_now',
  suggested_quantity: 32,
  suggested_value: 80,
  expedite: false,
  capped: false,
  on_hand: 11,
  reserved: 1,
  available: 10,
  on_order: 0,
  on_order_share: 1,
  overdue_on_order: 0,
  undated_on_order: 0,
  position: 10,
  daily_demand: 1,
  safety_stock: 0,
  reorder_point: 12,
  order_up_to: 42,
  cover_days: 10,
  buffer_breach: '2026-09-11',
  stockout: '2026-09-11',
  order_by: '2026-09-06',
  projection: [
    {
      period_start: '2026-09-01',
      period_end: '2026-09-30',
      label: '2026-09',
      opening: 10,
      demand: 30,
      receipts: 0,
      closing: -20,
    },
  ],
  ...patch,
});

const plan: ReplenishmentPlan = {
  as_of: '2026-09-01',
  service_level: 95,
  review_days: 7,
  cycle_days: 30,
  unpublished: 2,
  outdated: 0,
  truncated: false,
  items: [
    item({}),
    item({
      model_id: 'm2',
      product_id: 'p2',
      product_name: 'Flour',
      sku: 'F-1',
      supplier_id: 'v2',
      suggested_quantity: 100,
      suggested_value: 150,
      unit_cost: 1.5,
      lead_time_days: 0,
      lead_time_set: false,
    }),
    item({
      model_id: 'm3',
      product_id: 'p3',
      product_name: 'Olive oil',
      sku: 'O-1',
      urgency: 'covered',
      suggested_quantity: 0,
      suggested_value: 0,
      cover_days: null,
      order_by: null,
      stockout: null,
    }),
  ],
};

const state = vi.hoisted(() => ({
  plan: null as unknown,
  keys: [] as (string | null)[],
  mayDraft: true,
  error: null as string | null,
  create: vi.fn(),
  invalidate: vi.fn(),
  toast: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: state.invalidate,
  useErpResource: (key: string | null) => {
    state.keys.push(key);
    return {
      data: key?.startsWith('refs:') ? null : state.plan,
      loading: false,
      error: key?.startsWith('refs:') ? null : state.error,
      reload: vi.fn(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  createEntity: state.create,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => state.mayDraft || permission !== 'purchaseorder:create',
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () =>
    new Map([
      ['v1', 'Delta Mills'],
      ['v2', 'Nile Flour Co'],
    ]),
}));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: state.toast }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    children,
    actions,
  }: {
    readonly title: string;
    readonly children: ReactNode;
    readonly actions?: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));

import ReplenishmentPlanPage from './ReplenishmentPlanPage';

const show = () =>
  render(
    <MemoryRouter>
      <ReplenishmentPlanPage />
    </MemoryRouter>,
  );

const table = () => screen.getByRole('table', { name: 'Replenishment plan' });

beforeEach(() => {
  state.plan = plan;
  state.keys.length = 0;
  state.mayDraft = true;
  state.error = null;
  state.invalidate.mockReset();
  state.toast.mockReset();
  let n = 0;
  state.create.mockReset().mockImplementation((entity: string) => {
    n += 1;
    return Promise.resolve({ id: `${entity}-${n}` });
  });
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('ReplenishmentPlanPage', () => {
  it('lists what needs ordering and hides what is covered until asked', () => {
    show();
    expect(screen.getByText('Value to order')).toBeTruthy();
    expect(screen.getByText('$230.00')).toBeTruthy();
    expect(screen.getByText('Covers 30 days at 95% service')).toBeTruthy();
    expect(screen.getByText(/2 trained forecasts are not published/)).toBeTruthy();

    expect(within(table()).getByText('Basmati rice')).toBeTruthy();
    expect(within(table()).getByText('Delta Mills')).toBeTruthy();
    expect(within(table()).getAllByText('10 days')).toHaveLength(2);
    expect(within(table()).queryByText('Olive oil')).toBeNull();

    fireEvent.click(screen.getByRole('switch', { name: 'Covered products' }));
    expect(within(table()).getByText('Olive oil')).toBeTruthy();
    expect(within(table()).getByText('Beyond the plan')).toBeTruthy();
  });

  it('drafts only visible selections and locks the plan until it refreshes', async () => {
    show();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find products' }), {
      target: { value: 'R-1' },
    });
    expect(within(table()).queryByText('Flour')).toBeNull();
    const draft = screen.getByRole('button', { name: /Draft 1 order/ });
    fireEvent.click(draft);
    await waitFor(() => expect(state.create).toHaveBeenCalledTimes(1));
    expect(state.create.mock.calls[0]?.[1]).toMatchObject({ supplier_id: 'v1' });
    expect(screen.getByRole('button', { name: /Draft 1 order/ })).toHaveProperty('disabled', true);
  });

  it('refuses incomplete plans and skips held-back suggestions', () => {
    state.plan = {
      ...plan,
      truncated: true,
      items: [item({ held_back: true }), item({ model_id: 'other', product_id: 'other' })],
    };
    show();
    expect(screen.getByRole('button', { name: /Draft 1 order/ })).toHaveProperty('disabled', true);
    expect(
      screen.getByRole('button', { name: /Download Replenishment plan .* as CSV/ }),
    ).toHaveProperty('disabled', true);
  });

  it('reads the plan again when its settings change', () => {
    show();
    expect(state.keys).toContain('entity:ForecastModel:replenishment:95:30');
    fireEvent.click(screen.getByRole('button', { name: '99%' }));
    fireEvent.click(screen.getByRole('button', { name: '60 days' }));
    expect(state.keys).toContain('entity:ForecastModel:replenishment:99:60');
  });

  it('drafts one purchase order per supplier from the ticked products', async () => {
    show();
    // Untick the rice: only the flour is ordered.
    const rice = within(table()).getByText('Basmati rice').closest('tr');
    fireEvent.click(within(rice as HTMLElement).getByRole('checkbox'));
    fireEvent.click(screen.getByRole('button', { name: /Draft 1 order/ }));

    await waitFor(() =>
      expect(state.toast).toHaveBeenCalledWith('1 draft order created', 'success'),
    );
    expect(state.create).toHaveBeenCalledTimes(1);
    expect(state.create.mock.calls[0]).toEqual([
      'PurchaseOrder',
      expect.objectContaining({
        supplier_id: 'v2',
        status: 'draft',
        currency: 'USD',
        notes: 'Drafted from the replenishment plan.',
        items: [
          {
            product_id: 'p2',
            description: 'Flour',
            quantity: 100,
            unit_price: 1.5,
          },
        ],
      }),
    ]);
    // The flour has no lead time: the order carries no expected day.
    expect(state.create.mock.calls[0]?.[1]).not.toHaveProperty('expected_at');
    expect(state.create.mock.calls[0]?.[1]).not.toHaveProperty('warehouse_id');
    // A draft counts as on order: the plan and the orders are read again.
    expect(state.invalidate).toHaveBeenCalledWith('entity:ForecastModel:replenishment');
    expect(state.invalidate).toHaveBeenCalledWith('entity:PurchaseOrder');
  });

  it('drafts what one warehouse needs for that warehouse', async () => {
    state.plan = { ...plan, items: [item({ warehouse_id: 'north' })] };
    show();
    fireEvent.click(screen.getByRole('button', { name: /Draft 1 order/ }));
    await waitFor(() => expect(state.create).toHaveBeenCalledTimes(1));
    expect(state.create.mock.calls[0]?.[1]).toMatchObject({ warehouse_id: 'north' });
  });

  it('says how far it got when drafting fails part-way', async () => {
    state.create
      .mockReset()
      .mockImplementation((entity: string) =>
        entity === 'PurchaseOrder' && state.create.mock.calls.length > 1
          ? Promise.reject(new Error('supplier is suspended'))
          : Promise.resolve({ id: 'po-1' }),
      );
    show();
    fireEvent.click(screen.getByRole('button', { name: /Draft 2 orders/ }));
    expect(
      await screen.findByText(
        '1 draft order was created before this failed. supplier is suspended',
      ),
    ).toBeTruthy();
    expect(state.invalidate).toHaveBeenCalledWith('entity:ForecastModel:replenishment');
  });

  it('opens a product to show why, with its projected stock', () => {
    show();
    fireEvent.click(within(table()).getByText('Flour'));
    const sheet = screen.getByRole('dialog');
    expect(within(sheet).getByText(/No lead time on the product/)).toBeTruthy();
    expect(within(sheet).getByText('Reorder point')).toBeTruthy();
    expect(within(sheet).getByText('Short 20')).toBeTruthy();
    expect(
      within(sheet).getByRole('link', { name: 'Open the forecast' }).getAttribute('href'),
    ).toBe('/erp/budgeting/forecast?id=m2');
  });

  it('offers no drafting to someone who cannot create purchase orders', () => {
    state.mayDraft = false;
    show();
    expect(screen.queryByRole('button', { name: /Draft/ })).toBeNull();
    expect(within(table()).queryAllByRole('checkbox')).toHaveLength(0);
  });

  it('does not draft from a plan it failed to read again', () => {
    state.error = 'offline';
    show();
    expect(screen.getByRole('alert').textContent).toContain('Could not re-read the plan (offline)');
    const button = screen.getByRole('button', { name: /^Draft / }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    fireEvent.click(button);
    expect(state.create).not.toHaveBeenCalled();
  });

  it('counts the published forecasts it had to leave out', () => {
    state.plan = { ...plan, outdated: 2 };
    show();
    expect(
      screen.getByText(/2 published forecasts are left out: their product or warehouse changed/),
    ).toBeTruthy();
  });

  it('explains an empty plan', () => {
    state.plan = { ...plan, items: [], unpublished: 0 };
    show();
    expect(screen.getByText('No published forecasts')).toBeTruthy();
    expect(screen.getAllByRole('link', { name: 'Forecast models' }).length).toBeGreaterThan(0);
  });
});
