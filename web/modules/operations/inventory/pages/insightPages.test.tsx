// @vitest-environment happy-dom
import type { ComponentType, ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { addDays, localIsoDay } from '@erp/kit/days';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { usePageShortcuts } from '@erp/components/pageKeys';

type Read = { data: unknown; error: string | null; loading?: boolean; errorStatus?: number };

const today = localIsoDay();
const recent = new Date(Date.now() - 5 * 60_000).toISOString();

const fixtures = (): Record<string, Read> => ({
  'entity:StockLevel:hub:': {
    data: {
      total_products: 12,
      low_stock_count: 2,
      out_of_stock_count: 1,
      total_value: 500,
    },
    error: null,
  },
  'entity:Warehouse:dashboard': {
    data: {
      items: [
        { id: 'w1', name: 'Main' },
        { id: 'w2', name: 'Annex' },
      ],
    },
    error: null,
  },
  'entity:StockMovement:dashboard:': {
    data: {
      items: [
        {
          id: 'm1',
          product_id: 'p1',
          product_name: 'Bolt',
          movement_type: 'sale',
          quantity: -2,
          warehouse_id: 'w1',
          warehouse_name: 'Main',
          moved_at: recent,
        },
      ],
      total: 1,
    },
    error: null,
  },
  'entity:StockLevel:low-stock:dashboard': {
    data: {
      count: 1,
      items: [{ product_id: 'p1', name: 'Bolt', sku: 'B', on_hand: 1, threshold: 5 }],
    },
    error: null,
  },
  'entity:Warehouse:matrix': {
    data: {
      items: [
        { id: 'w1', name: 'Main', code: 'MAIN' },
        { id: 'w2', name: 'Annex', code: 'ANX' },
      ],
    },
    error: null,
  },
  'entity:Product:matrix:': {
    data: {
      items: [
        { id: 'p1', name: 'Bolt', sku: 'B-1', reorder_level: 5 },
        { id: 'p2', name: 'Nut', sku: 'N-1', reorder_level: 0 },
      ],
      total: 2,
    },
    error: null,
  },
  'entity:StockLevel:matrix:': {
    data: {
      items: [
        { product_id: 'p1', warehouse_id: 'w1', quantity_on_hand: 3 },
        { product_id: 'p2', warehouse_id: 'w2', quantity_on_hand: 7 },
      ],
      complete: true,
    },
    error: null,
  },
  'entity:Warehouse:inventory-overview': {
    data: {
      items: [
        {
          id: 'w1',
          name: 'Main',
          code: 'MAIN',
          warehouse_type: 'main',
          city: 'Cairo',
        },
        { id: 'w2', name: 'Annex', code: 'ANX', warehouse_type: 'branch' },
      ],
    },
    error: null,
  },
  'entity:StockLevel:inventory-warehouse-overview': {
    data: {
      items: [
        {
          id: 's1',
          warehouse_id: 'w1',
          product_id: 'p1',
          quantity_on_hand: 3,
          quantity_reserved: 1,
        },
        {
          id: 's2',
          warehouse_id: 'w2',
          product_id: 'p2',
          quantity_on_hand: 9,
          quantity_reserved: 0,
        },
      ],
      complete: true,
    },
    error: null,
  },
  'entity:StockLevel:valuation': {
    data: {
      rows: [
        {
          productId: 'p1',
          productName: 'Bolt',
          warehouseId: 'w1',
          warehouseName: 'Main',
          quantity: 3,
          unitCost: 2,
          value: 6,
          status: 'valued',
        },
        {
          productId: 'p2',
          productName: 'Nut',
          warehouseId: 'w2',
          warehouseName: 'Annex',
          quantity: 9,
          unitCost: 0,
          value: 0,
          status: 'no_cost',
        },
      ],
      total: 6,
      method: 'weighted_average',
      incomplete: false,
    },
    error: null,
  },
  'entity:StockMovement:inventory-flow:': {
    data: {
      items: [
        {
          id: 'f1',
          product_id: 'p1',
          movement_type: 'goods_receipt',
          quantity: 5,
          moved_at: `${today}T08:00:00Z`,
        },
        {
          id: 'f2',
          product_id: 'p1',
          movement_type: 'sale',
          quantity: -2,
          moved_at: `${today}T09:00:00Z`,
        },
      ],
      total: 2,
    },
    error: null,
  },
  'entity:Batch:inventory-expiry': {
    data: {
      items: [
        {
          id: 'b1',
          batch_number: 'L-1',
          product_id: 'p1',
          quantity: 4,
          expiry_date: addDays(today, 3),
        },
        {
          id: 'b2',
          batch_number: 'L-2',
          status: 'on_hold',
          product_id: 'p1',
          quantity: 2,
          expiry_date: addDays(today, 10),
        },
      ],
      complete: true,
      names: new Map([['p1', { id: 'p1', name: 'Milk', sku: 'MLK-1' }]]),
      places: new Map([
        [
          'b1',
          [
            {
              batch_id: 'b1',
              warehouse_id: 'w1',
              warehouse_name: 'Main',
              variant_id: '',
              quantity: 3,
            },
            {
              batch_id: 'b1',
              warehouse_id: 'w2',
              warehouse_name: 'Annex',
              variant_id: '',
              quantity: 1,
            },
          ],
        ],
        [
          'b2',
          [
            {
              batch_id: 'b2',
              warehouse_id: 'w1',
              warehouse_name: 'Main',
              variant_id: '',
              quantity: 2,
            },
          ],
        ],
      ]),
    },
    error: null,
  },
  'entity:StockLevel:low-stock': {
    data: {
      count: 2,
      product_count: 2,
      item_count: 3,
      items: [
        {
          product_id: 'p1',
          name: 'Bolt',
          sku: 'B',
          on_hand: 4,
          threshold: 5,
          low_items: 1,
        },
        {
          product_id: 'p2',
          variant_id: 'v1',
          name: 'Nut',
          variant_name: 'M6',
          sku: 'N',
          on_hand: 0,
          threshold: 8,
          low_items: 2,
        },
      ],
    },
    error: null,
  },
  'entity:StockLevel:low-stock:items': {
    data: {
      count: 3,
      product_count: 2,
      item_count: 3,
      items: [
        { product_id: 'p1', name: 'Bolt', sku: 'B', on_hand: 4, threshold: 5 },
        {
          product_id: 'p2',
          variant_id: 'v1',
          name: 'Nut',
          variant_name: 'M6',
          sku: 'N-6',
          on_hand: 0,
          threshold: 8,
        },
        {
          product_id: 'p2',
          variant_id: 'v2',
          name: 'Nut',
          variant_name: 'M8',
          sku: 'N-8',
          on_hand: 1,
          threshold: 8,
          warehouse_id: 'w2',
          warehouse_name: 'Annex',
        },
      ],
    },
    error: null,
  },
  'entity:StockMovement:cogs:': {
    data: {
      rows: [
        {
          productId: 'p1',
          name: 'Bolt',
          sku: 'B',
          category: 'Hardware',
          units: 3,
          cogs: 30,
          avgUnitCost: 10,
        },
        {
          productId: 'p2',
          name: 'Glue',
          sku: 'G',
          category: 'Chemicals',
          units: 1,
          cogs: 4,
          avgUnitCost: 4,
        },
      ],
      total: 34,
      truncated: false,
    },
    error: null,
  },
  'entity:LandedCost:page': {
    data: {
      items: [
        {
          id: 'lc1',
          goods_receipt_id: 'r1',
          total_cost: 50,
          status: 'allocated',
          bill_reference: 'BL-7',
          raw_payload: {
            method: 'by_value',
            costs: [
              { cost_type: 'freight', amount: 30 },
              { cost_type: 'duty', amount: 20 },
            ],
            allocations: [],
          },
          created_at: '2026-11-20T10:00:00Z',
        },
        {
          id: 'lc2',
          goods_receipt_id: 'r3',
          total_cost: 25,
          status: 'reversed',
          reversed_at: '2026-11-23T10:00:00Z',
          reversal_reason: 'Wrong receipt',
          raw_payload: { method: 'by_quantity', costs: [], allocations: [] },
          created_at: '2026-11-22T10:00:00Z',
        },
      ],
      total: 2,
    },
    error: null,
  },
  'entity:GoodsReceipt:landed': {
    data: {
      items: [
        {
          id: 'r1',
          receipt_number: 'GR-1',
          supplier_name: 'Acme',
          received_at: '2026-11-19',
        },
        {
          id: 'r2',
          receipt_number: 'GR-2',
          supplier_name: 'Beta',
          received_at: '2026-11-21',
        },
        {
          id: 'r3',
          receipt_number: 'GR-3',
          supplier_name: 'Core',
          received_at: '2026-11-21',
        },
      ],
      total: 3,
      costs: new Map([['r1', { count: 1, total: 50 }]]),
    },
    error: null,
  },
  'entity:SerialNumber:trace-recent': {
    data: {
      items: [{ id: 's1', serial: 'SN-1', status: 'available', created_at: recent }],
    },
    error: null,
  },
  'entity:SerialNumber:trace:': { data: { items: [] }, error: null },
  'entity:StockCount:review:': {
    data: {
      id: 'c1',
      count_number: 'CNT-1',
      warehouse_id: 'w1',
      count_type: 'full_count',
      status: 'completed',
      counted_at: '2026-11-30T09:00:00Z',
    },
    error: null,
  },
  'entity:ApprovalWorkflow:stock-count:': { data: false, error: null },
  'entity:StockCount:review-lines:': {
    data: [
      {
        id: 'l1',
        name: 'Bolt',
        variant: '',
        sku: 'B',
        expected: 5,
        counted: 3,
        variance: -2,
        cost: 2,
        added: false,
        units: ['Missing: S1, S2'],
      },
      {
        id: 'l2',
        name: 'Nut',
        variant: '',
        sku: 'N',
        expected: 4,
        counted: 4,
        variance: 0,
        cost: 1,
        added: false,
        units: [],
      },
    ],
    error: null,
  },
});

let reads = fixtures();
const reload = vi.fn();
const callErpFunction = vi.fn();
const readKeys: (string | null)[] = [];
const announce = vi.hoisted(() => vi.fn());
const toast = vi.hoisted(() => vi.fn());
const denied = vi.hoisted(() => new Set<string>());

function readFor(key: string | null): Read | null {
  if (key === null) return null;
  const prefix = Object.keys(reads)
    .filter((p) => key.startsWith(p))
    .sort((a, b) => b.length - a.length)[0];
  return prefix === undefined ? null : (reads[prefix] ?? null);
}

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    readKeys.push(key);
    const read = readFor(key);
    return {
      data: read?.data,
      error: read?.error ?? null,
      errorStatus: read?.errorStatus ?? null,
      loading: read?.loading ?? false,
      reload,
      updatedAt: read?.data ? Date.now() - 60_000 : null,
    };
  },
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
  listEntities: vi.fn(),
  fetchEntitiesById: vi.fn(),
}));
let heldRoles: { role: string; name: string; warehouseIds: string[] }[] = [];
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpBootstrap: () => ({
    data: { enabledModules: new Set(['inventory', 'reports']), roles: heldRoles },
  }),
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
      <h1>{title}</h1>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    entity,
    value,
    onChange,
  }: {
    readonly label?: string;
    readonly entity: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => (
    <input aria-label={label ?? entity} value={value} onChange={(e) => onChange(e.target.value)} />
  ),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
  announce,
}));

import InventoryDashboardPage from './InventoryDashboardPage';
import StockMatrixPage from './StockMatrixPage';
import WarehouseOverviewPage from './WarehouseOverviewPage';
import MovementFlowPage from './MovementFlowPage';
import BatchExpiryPage from './BatchExpiryPage';
import LowStockPage from './LowStockPage';
import ValuationReportPage from './ValuationReportPage';
import { normalizeClosingValuation, normalizeValuation } from '../lib/valuation';
import CogsReportPage from './CogsReportPage';
import LandedCostPage from './LandedCostPage';
import SerialTracePage from './SerialTracePage';
import CountReviewPage from './CountReviewPage';

afterEach(() => {
  denied.clear();
  heldRoles = [];
  cleanup();
  reads = fixtures();
  reload.mockClear();
  callErpFunction.mockReset();
  announce.mockClear();
  toast.mockClear();
  readKeys.length = 0;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Where() {
  const location = useLocation();
  return <output data-testid="where">{`${location.pathname}${location.search}`}</output>;
}

function show(Page: ComponentType, url: string, pattern = '*') {
  return render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route
          path={pattern}
          element={
            <>
              <Page />
              <Where />
            </>
          }
        />
        <Route path="*" element={<Where />} />
      </Routes>
    </MemoryRouter>,
  );
}

const where = () => screen.getByTestId('where').textContent ?? '';
const press = (key: string) => fireEvent.keyDown(document.body, { key });
const failRefresh = (prefix: string) => {
  const read = reads[prefix];
  if (!read) throw new Error(`no fixture ${prefix}`);
  reads[prefix] = { ...read, error: 'Down' };
};
const quietFailure = (text: string) => {
  const row = screen.getByText(text).closest('[role]');
  expect(row?.getAttribute('role')).toBe('status');
  expect(document.activeElement).toBe(document.body);
  expect(announce).toHaveBeenCalledWith(text, 'polite', { merge: true });
};

describe('InventoryDashboardPage', () => {
  it('offers one stock adjustment action and one set of shortcuts', () => {
    show(InventoryDashboardPage, '/erp/inventory?warehouse=w1');
    const adjust = screen.getByRole('button', { name: 'Adjust stock' });
    expect(adjust.getAttribute('aria-haspopup')).toBe('dialog');
    fireEvent.click(screen.getByRole('button', { name: /^\+\d+ more$/ }));
    expect(screen.queryByRole('link', { name: 'Adjust stock' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Count stock' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Receive an order' })).toBeTruthy();
  });

  it('opens the movement record and shows the actionable stock shortage', () => {
    reads['entity:StockLevel:low-stock:dashboard'] = {
      data: {
        count: 1,
        items: [
          {
            product_id: 'p1',
            name: 'Bolt',
            on_hand: 1,
            threshold: 5,
            warehouse_id: 'w1',
            warehouse_name: 'Main',
            suggested_quantity: 8,
          },
        ],
      },
      error: null,
    };
    show(InventoryDashboardPage, '/erp/inventory?warehouse=w1');
    const latest = within(screen.getByRole('list', { name: 'Latest stock movements' }));
    expect(latest.getByRole('link', { name: /Bolt/ }).getAttribute('href')).toBe(
      '/erp/inventory/movements?record=m1&f.product_id=p1&f.warehouse_id=w1',
    );
    expect(screen.getByText('Main · Short by 4 · Suggested order 8')).toBeTruthy();
    expect(
      screen.getByRole('link', { name: 'View warehouse shortages' }).getAttribute('href'),
    ).toBe('/erp/inventory/low-stock?warehouse=w1');
    expect(
      within(screen.getByRole('navigation', { name: 'Inventory shortcuts' }))
        .getByRole('link', { name: 'Stock by warehouse' })
        .getAttribute('href'),
    ).toBe('/erp/inventory/matrix?warehouse=w1');
  });

  it('clears refused stock snapshots and hides movements without permission', () => {
    denied.add('stockmovement:view');
    for (const key of ['entity:StockLevel:hub:', 'entity:StockLevel:low-stock:dashboard']) {
      reads[key] = { data: reads[key]?.data, error: 'Denied', errorStatus: 403 };
    }
    show(InventoryDashboardPage, '/erp/inventory');
    expect(screen.queryByLabelText('Stock figures')).toBeNull();
    expect(screen.queryByRole('list', { name: 'Latest stock movements' })).toBeNull();
    expect(screen.queryByText('Bolt')).toBeNull();
    expect(screen.getByText(/Could not load low stock/)).toBeTruthy();
  });

  it('does not load a warehouse outside the assigned scope from a dashboard link', () => {
    heldRoles = [{ role: 'manager', name: '', warehouseIds: ['w1'] }];
    show(InventoryDashboardPage, '/erp/inventory?warehouse=w2');
    const picker = screen.getByRole('combobox', { name: 'Warehouse' });
    expect(picker).toHaveProperty('value', 'w1');
    expect(within(picker).queryByRole('option', { name: 'Annex' })).toBeNull();
    expect(readKeys).toContain('entity:StockLevel:hub:w1');
    expect(readKeys).not.toContain('entity:StockLevel:hub:w2');
  });

  it('shows the figures, when they were read, and the latest movements with their time', () => {
    show(InventoryDashboardPage, '/erp/inventory');
    expect(screen.getByLabelText('Stock figures')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    const latest = screen.getByRole('list', { name: 'Latest stock movements' });
    expect(within(latest).getByText('Bolt')).toBeTruthy();
    expect(latest.querySelector('time')?.getAttribute('dateTime')).toBe(recent);
  });

  it('swaps the figures skeleton for a retry row when they cannot be read', () => {
    reads['entity:StockLevel:hub:'] = { data: undefined, error: 'Down' };
    show(InventoryDashboardPage, '/erp/inventory');
    const row = screen.getByText('Could not load the inventory figures. Down').closest('[role]');
    expect(row?.getAttribute('role')).toBe('alert');
    expect(screen.queryByRole('status', { name: 'Loading figures' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(reload).toHaveBeenCalled();
  });

  it('keeps the figures and reports a failed refresh without taking focus', () => {
    failRefresh('entity:StockLevel:hub:');
    show(InventoryDashboardPage, '/erp/inventory');
    quietFailure('Could not load the inventory figures. Down');
    expect(screen.getByLabelText('Stock figures')).toBeTruthy();
  });

  it('keeps the chosen warehouse in the address', () => {
    show(InventoryDashboardPage, '/erp/inventory');
    fireEvent.change(screen.getByRole('combobox', { name: 'Warehouse' }), {
      target: { value: 'w2' },
    });
    expect(where()).toBe('/erp/inventory?warehouse=w2');
  });

  it('totals one of their branches at a time for somebody held to several', () => {
    heldRoles = [{ role: 'manager', name: '', warehouseIds: ['w2', 'w1'] }];
    show(InventoryDashboardPage, '/erp/inventory');
    const pick = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Warehouse' });
    expect(pick.value).toBe('w2');
    expect(within(pick).queryByRole('option', { name: 'All warehouses' })).toBeNull();
    expect(readKeys).toContain('entity:StockLevel:hub:w2');
    expect(readKeys).not.toContain('entity:StockLevel:hub:');
    expect(readKeys).not.toContain('inventory:refused-stock-postings');
  });

  it('keeps warehouse and period in stock drill-through and labels company-wide reorder alerts', () => {
    show(InventoryDashboardPage, '/erp/inventory?warehouse=w2');
    const links = screen.getByRole('navigation', {
      name: 'Inventory shortcuts',
    });
    expect(within(links).getByRole('link', { name: 'Stock flow' }).getAttribute('href')).toBe(
      '/erp/inventory/flow?range=14&warehouse=w2',
    );
    expect(within(links).getAllByRole('link')).toHaveLength(4);
    fireEvent.click(screen.getByRole('button', { name: /^\+\d+ more$/ }));
    expect(within(links).getByRole('link', { name: 'New transfer' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show fewer' }));
    // The movement days are the company's calendar days, not UTC ones.
    expect(screen.getByRole('heading', { name: 'Movement' }).nextElementSibling?.textContent).toBe(
      'Annex',
    );
    expect(screen.queryByText(/UTC/)).toBeNull();
    expect(screen.getByText('Reorder alerts across all warehouses')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Full stock flow' }).getAttribute('href')).toBe(
      '/erp/inventory/flow?range=14&warehouse=w2',
    );
    expect(screen.getByRole('link', { name: 'Stock ledger' }).getAttribute('href')).toBe(
      '/erp/inventory/movements?f.warehouse_id=w2',
    );
    expect(
      readKeys.some(
        (key) => key?.startsWith('entity:StockMovement:dashboard:') && key.endsWith(':w2'),
      ),
    ).toBe(true);
  });

  it('does not show incomplete counts or valuation as zero', () => {
    reads['entity:StockLevel:hub:'] = {
      data: {
        total_products: 0,
        low_stock_count: 0,
        out_of_stock_count: 0,
        total_value: 0,
        stats_incomplete: true,
        valuation_incomplete: true,
      },
      error: null,
    };
    show(InventoryDashboardPage, '/erp/inventory');
    expect(within(screen.getByLabelText('Stock figures')).getAllByText('—')).toHaveLength(4);
  });

  it('leaves focus on the warehouse picker when that warehouse’s figures fail', () => {
    reads['entity:StockLevel:hub:w2'] = { data: undefined, error: 'Down' };
    show(InventoryDashboardPage, '/erp/inventory');
    const picker = screen.getByRole('combobox', { name: 'Warehouse' });
    picker.focus();
    fireEvent.change(picker, { target: { value: 'w2' } });
    const row = screen.getByText('Could not load the inventory figures. Down').closest('[role]');
    expect(row?.getAttribute('role')).toBe('status');
    expect(document.activeElement).toBe(picker);
    expect(announce).toHaveBeenCalledWith('Could not load the inventory figures. Down', 'polite', {
      merge: true,
    });
  });
});

describe('StockMatrixPage', () => {
  it('focuses a warehouse without changing totals and opens the matching movements', () => {
    show(StockMatrixPage, '/erp/inventory/matrix?view=table');
    fireEvent.change(screen.getByRole('combobox', { name: 'Warehouse columns' }), {
      target: { value: 'w1' },
    });
    expect(where()).toContain('warehouse=w1');
    expect(screen.queryByRole('columnheader', { name: 'ANX' })).toBeNull();
    expect(screen.getByRole('columnheader', { name: 'All locations' })).toBeTruthy();
    const row = screen.getByText('Nut').closest('tr')!;
    expect(within(row).getByText('7')).toBeTruthy();
    fireEvent.click(screen.getByRole('link', { name: /Stock movements for Bolt at Main/ }));
    expect(where()).toBe('/erp/inventory/movements?f.product_id=p1&f.warehouse_id=w1');
  });

  it('hides mixed-unit totals and movement links when restricted', () => {
    denied.add('stockmovement:view');
    reads['entity:Product:matrix:'] = {
      data: {
        items: [
          { id: 'p1', name: 'Bolt', unit_of_measure: 'pc' },
          { id: 'p2', name: 'Nut', unit_of_measure: 'kg' },
        ],
        total: 2,
      },
      error: null,
    };
    show(StockMatrixPage, '/erp/inventory/matrix?view=table');
    expect(screen.getByText(/items use different units/)).toBeTruthy();
    expect(screen.getByText('kg')).toBeTruthy();
    expect(screen.getByText('pc')).toBeTruthy();
    expect(screen.queryByText('This page (2)')).toBeNull();
    expect(screen.queryByRole('link', { name: /Stock movements for/ })).toBeNull();
  });

  it('explains a variant shortage without treating its threshold as a product threshold', () => {
    reads['entity:StockLevel:low-stock:products'] = {
      data: {
        count: 1,
        items: [
          {
            product_id: 'p1',
            variant_id: 'v1',
            variant_name: 'Small',
            warehouse_id: 'w2',
            warehouse_name: 'Annex',
            on_hand: 1,
            threshold: 9,
            suggested_quantity: 12,
          },
        ],
      },
      error: null,
    };
    show(StockMatrixPage, '/erp/inventory/matrix?view=review&warehouse=w2');
    const panel = within(screen.getByRole('region', { name: 'Bolt' }));
    expect(panel.getByText('Small · Annex')).toBeTruthy();
    expect(panel.getByText(/Short by 8/)).toBeTruthy();
    expect(panel.getByText('Suggested order 12')).toBeTruthy();
    expect(panel.getByText('5')).toBeTruthy();
    expect(panel.queryByRole('link', { name: /^Main/ })).toBeNull();
  });

  it('flags incomplete low-stock results and ignores unavailable warehouse selections', () => {
    reads['entity:StockLevel:low-stock:products'] = { data: undefined, error: 'Failed' };
    show(StockMatrixPage, '/erp/inventory/matrix?view=table&warehouse=missing');
    expect(screen.getByText(/Low stock results are incomplete/)).toBeTruthy();
    expect(screen.getByText(/selected warehouse is unavailable/)).toBeTruthy();
    expect(screen.getByRole('columnheader', { name: 'MAIN' })).toBeTruthy();
    expect(screen.getByRole('columnheader', { name: 'ANX' })).toBeTruthy();
  });

  it('defaults to a product review on a phone and permits an explicit matrix view', () => {
    const native = window.matchMedia.bind(window);
    const media = vi.spyOn(window, 'matchMedia').mockImplementation((query) => {
      const result = native(query);
      if (query === '(max-width: 639px)') Object.defineProperty(result, 'matches', { value: true });
      return result;
    });
    try {
      show(StockMatrixPage, '/erp/inventory/matrix');
      const review = screen.getByRole('region', { name: 'Bolt' });
      const main = within(review).getByRole('link', { name: /^Main/ });
      expect(main.getAttribute('href')).toBe(
        '/erp/inventory/movements?f.product_id=p1&f.warehouse_id=w1',
      );
      expect(within(review).getByText('No stock record')).toBeTruthy();
      press('j');
      expect(screen.getByRole('region', { name: 'Nut' })).toBeTruthy();
      fireEvent.click(screen.getByRole('button', { name: 'Matrix' }));
      expect(where()).toContain('view=table');
      expect(
        screen.getByRole('table', {
          name: 'Stock on hand by item and warehouse',
        }),
      ).toBeTruthy();
    } finally {
      media.mockRestore();
    }
  });

  it('distinguishes zero from an incomplete quantity without linking to restricted screens', () => {
    denied.add('stockmovement:view');
    denied.add('product:view');
    reads['entity:StockLevel:matrix:'] = {
      data: {
        items: [{ product_id: 'p1', warehouse_id: 'w1', quantity_on_hand: 0 }],
        complete: false,
        covered: new Set(['p1']),
      },
      error: null,
    };
    show(StockMatrixPage, '/erp/inventory/matrix?view=review');
    const review = screen.getByRole('region', { name: 'Bolt' });
    const locations = within(review).getByRole('list', {
      name: 'Stock by location',
    });
    expect(within(locations).getByText('0')).toBeTruthy();
    expect(within(locations).getByText('No stock record')).toBeTruthy();
    expect(within(review).getByText('Total on hand')).toBeTruthy();
    expect(within(review).queryByRole('link')).toBeNull();
    press('j');
    const incomplete = screen.getByRole('region', { name: 'Nut' });
    const unknown = within(incomplete).getByRole('list', {
      name: 'Stock by location',
    });
    expect(within(unknown).getAllByText('Unknown')).toHaveLength(2);
    expect(within(incomplete).getByText('Partial stock')).toBeTruthy();
    expect(within(incomplete).getByText('Incomplete records')).toBeTruthy();
    expect(within(incomplete).queryByText('Total on hand')).toBeNull();
    expect(screen.queryByText('Hide empty warehouses')).toBeNull();
    expect(within(incomplete).queryByRole('link')).toBeNull();
  });

  it('avoids empty-stock claims and page totals when the matrix received only some rows', () => {
    reads['entity:StockLevel:matrix:'] = {
      data: { items: [], complete: false, covered: new Set() },
      error: null,
    };
    show(StockMatrixPage, '/erp/inventory/matrix?view=table');
    const table = within(
      screen.getByRole('table', {
        name: 'Stock on hand by item and warehouse',
      }),
    );
    expect(screen.getByText(/Only part of the stock data loaded/)).toBeTruthy();
    expect(table.getByRole('columnheader', { name: 'Total' })).toBeTruthy();
    expect(table.getAllByText('Partial stock')).toHaveLength(2);
    expect(table.getAllByText('Unknown')).toHaveLength(6);
    expect(table.queryByText('This page (2)')).toBeNull();
  });

  it('recovers from an obsolete server page while preserving the stock layout', async () => {
    reads['entity:Product:matrix:all::3'] = {
      data: { items: [], total: 2 },
      error: null,
    };
    show(StockMatrixPage, '/erp/inventory/matrix?view=review&page=3');
    await waitFor(() => expect(where()).toBe('/erp/inventory/matrix?view=review'));
    expect(screen.getByRole('region', { name: 'Bolt' })).toBeTruthy();
    expect(screen.queryByText('Add a product that tracks stock')).toBeNull();
  });

  it('does not label items out of stock before the level read settles', () => {
    reads['entity:StockLevel:matrix:'] = {
      data: undefined,
      error: null,
      loading: true,
    };
    show(StockMatrixPage, '/erp/inventory/matrix?view=review');
    expect(screen.getByRole('status', { name: 'Loading stock levels' })).toBeTruthy();
    expect(screen.queryByRole('list', { name: 'Stock items' })).toBeNull();
  });

  it('lists each item per warehouse with the totals of the page', () => {
    show(StockMatrixPage, '/erp/inventory/matrix');
    const table = screen.getByRole('table', {
      name: 'Stock on hand by item and warehouse',
    });
    expect(within(table).getByText('Bolt')).toBeTruthy();
    expect(within(table).getByText('This page (2)')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('marks every item of the low list low or out, whatever its own reorder level', () => {
    // Nut has no reorder level of its own: the company's level makes it low.
    show(StockMatrixPage, '/erp/inventory/matrix?mode=low');
    const table = screen.getByRole('table', {
      name: 'Stock on hand by item and warehouse',
    });
    const nut = within(table).getByText('Nut').closest('tr');
    if (!nut) throw new Error('no Nut row');
    expect(within(nut).getByText('Low')).toBeTruthy();
    expect(within(table).queryByText('In stock')).toBeNull();
  });

  it('has every item as the low stock list has it, with the level it is low by', () => {
    // Bolt is at its own level, but the company's reorder rule holds it back.
    reads['entity:StockLevel:low-stock:products'] = {
      data: {
        count: 1,
        items: [{ product_id: 'p2', name: 'Nut', sku: 'N-1', on_hand: 7, threshold: 9 }],
      },
      error: null,
    };
    show(StockMatrixPage, '/erp/inventory/matrix');
    const row = (name: string) => screen.getByText(name).closest('tr')?.textContent;
    expect(row('Nut')).toMatch(/9Low$/);
    expect(row('Bolt')).toMatch(/5In stock$/);
  });

  it('re-reads which items are listed on Refresh, not only their stock', () => {
    show(StockMatrixPage, '/erp/inventory/matrix?mode=low');
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(reload).toHaveBeenCalledTimes(2);
  });

  it('opens the item under the j/k cursor with Enter', () => {
    show(StockMatrixPage, '/erp/inventory/matrix');
    press('j');
    press('Enter');
    expect(where()).toBe('/erp/catalog/products/p1');
  });

  it('says nothing matches a search and clears it', () => {
    reads['entity:Product:matrix:'] = {
      data: { items: [], total: 0 },
      error: null,
    };
    show(StockMatrixPage, '/erp/inventory/matrix?mode=low&q=zzz');
    expect(screen.getByText('No low item matches “zzz”')).toBeTruthy();
    expect(screen.queryByText('Add a product that tracks stock')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/erp/inventory/matrix');
  });

  it('starts a new search on the first page and writes it once typing rests', async () => {
    show(StockMatrixPage, '/erp/inventory/matrix?page=2');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search items' }), {
      target: { value: 'bo' },
    });
    expect(where()).toBe('/erp/inventory/matrix?page=2');
    await waitFor(() => expect(where()).toBe('/erp/inventory/matrix?q=bo'));
    expect(readKeys).toContain('entity:Product:matrix:all:bo:1');
    expect(readKeys).not.toContain('entity:Product:matrix:all::1');
  });

  it('returns a low-stock search to the first page on the first key', () => {
    show(StockMatrixPage, '/erp/inventory/matrix?mode=low&page=2');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search items' }), {
      target: { value: 'bo' },
    });
    expect(where()).toBe('/erp/inventory/matrix?mode=low');
  });

  it('prints the search once, as a parameter', () => {
    show(StockMatrixPage, '/erp/inventory/matrix?q=bo');
    const search = screen.getByRole('searchbox', {
      name: 'Search items',
    }).parentElement;
    expect(search?.getAttribute('data-print-text')).toBe('Search: “bo”');
    expect(screen.queryByText(/“bo”/)).toBeNull();
  });
});

describe('WarehouseOverviewPage', () => {
  it('hides export for viewers who cannot export inventory reports', () => {
    denied.add('inventory_reports:export');
    show(WarehouseOverviewPage, '/erp/inventory/warehouse-overview');
    expect(screen.getByRole('list', { name: 'Warehouses' })).toBeTruthy();
    expect(
      screen.queryByRole('button', { name: /Download Warehouses at a glance as CSV/ }),
    ).toBeNull();
  });

  it('suspends stock filters on incomplete rows even when selected in the URL', () => {
    reads['entity:StockLevel:inventory-warehouse-overview'] = {
      data: { items: [], complete: false },
      error: null,
    };
    show(WarehouseOverviewPage, '/erp/inventory/warehouse-overview?status=negative');
    expect(screen.getByRole('option', { name: 'Negative stock' })).toHaveProperty('disabled', true);
    expect(screen.getByRole('option', { name: 'Reserved stock' })).toHaveProperty('disabled', true);
    expect(screen.getByText(/stock filter needs complete data/)).toBeTruthy();
    expect(screen.getByText('Main')).toBeTruthy();
    expect(screen.queryByText('No matching warehouses')).toBeNull();
  });

  it('filters by location and reservations and keeps negative stock visible', () => {
    const key = 'entity:StockLevel:inventory-warehouse-overview';
    reads[key] = {
      data: {
        items: [
          {
            id: 's1',
            warehouse_id: 'w1',
            product_id: 'p1',
            quantity_on_hand: 3,
            quantity_reserved: 1,
          },
          { id: 's2', warehouse_id: 'w2', product_id: 'p2', quantity_on_hand: -1 },
        ],
        complete: true,
      },
      error: null,
    };
    show(WarehouseOverviewPage, '/erp/inventory/warehouse-overview');
    fireEvent.click(screen.getByRole('switch', { name: 'Hide empty warehouses' }));
    expect(screen.getByText('Annex')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Warehouse status'), { target: { value: 'reserved' } });
    expect(screen.queryByText('Annex')).toBeNull();
    fireEvent.change(screen.getByLabelText('Find warehouses'), { target: { value: 'Cairo' } });
    expect(screen.getByText('Main')).toBeTruthy();
    expect(
      screen.getByRole('button', { name: /Download Warehouses at a glance as CSV/ }),
    ).toHaveProperty('disabled', false);
    fireEvent.click(screen.getByRole('switch', { name: 'Hide empty warehouses' }));
  });

  it('blocks downloads of partial stock data', () => {
    reads['entity:StockLevel:inventory-warehouse-overview'] = {
      data: { items: [], complete: false },
      error: null,
    };
    show(WarehouseOverviewPage, '/erp/inventory/warehouse-overview');
    expect(
      screen.getByRole('button', { name: /Download Warehouses at a glance as CSV/ }),
    ).toHaveProperty('disabled', true);
  });

  it('shows every warehouse as a card and, as a table, sorts and totals them', () => {
    show(WarehouseOverviewPage, '/erp/inventory/warehouse-overview');
    expect(screen.getByRole('list', { name: 'Warehouses' })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    const table = screen.getByRole('table', { name: 'Warehouses' });
    expect(within(table).getByText('All warehouses')).toBeTruthy();
    fireEvent.click(within(table).getByRole('button', { name: 'Units' }));
    const header = within(table).getByRole('columnheader', { name: 'Units' });
    expect(header.getAttribute('aria-sort')).toBe('ascending');
    const names = within(table)
      .getAllByRole('row')
      .slice(1, 3)
      .map((row) => row.textContent ?? '');
    expect(names[0]).toContain('Main');
    expect(names[1]).toContain('Annex');
  });

  it('marks the stock figures unknown, not loading, once the stock lines fail', () => {
    reads['entity:StockLevel:inventory-warehouse-overview'] = {
      data: undefined,
      error: 'Down',
    };
    show(WarehouseOverviewPage, '/erp/inventory/warehouse-overview');
    expect(screen.getByText('Could not load the stock lines')).toBeTruthy();
    const cards = screen.getByRole('list', { name: 'Warehouses' });
    expect(within(cards).queryByText('…')).toBeNull();
    expect(within(cards).getAllByText('—').length).toBeGreaterThan(0);
    expect(within(cards).queryByText('0%')).toBeNull();
  });

  it('keeps the figures and reports a failed refresh without taking focus', () => {
    failRefresh('entity:StockLevel:inventory-warehouse-overview');
    show(WarehouseOverviewPage, '/erp/inventory/warehouse-overview');
    quietFailure('Could not load the latest stock. Down');
    expect(screen.getByLabelText('All warehouses')).toBeTruthy();
  });

  it('raises a stock value that could not be read as an alert', () => {
    reads['entity:StockLevel:valuation'] = { data: undefined, error: 'Down' };
    show(WarehouseOverviewPage, '/erp/inventory/warehouse-overview');
    const row = screen.getByText('Could not load the stock value. Down').closest('[role]');
    expect(row?.getAttribute('role')).toBe('alert');
  });
});

describe('MovementFlowPage', () => {
  it('hides export without the inventory report export permission', () => {
    denied.add('inventory_reports:export');
    show(MovementFlowPage, '/erp/inventory/flow');
    expect(screen.getByLabelText('Flow')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Download Stock flow .* as CSV/ })).toBeNull();
  });

  it('filters incoming and outgoing movements and retains type in the ledger link', () => {
    show(MovementFlowPage, '/erp/inventory/flow?type=sale');
    expect(screen.getByRole('link', { name: 'Stock ledger' }).getAttribute('href')).toContain(
      'f.movement_type=sale',
    );
    fireEvent.change(screen.getByLabelText('Movement direction'), { target: { value: 'in' } });
    expect(screen.getByText('No matching movements')).toBeTruthy();
    expect(screen.getByRole('button', { name: /Download Stock flow .* as CSV/ })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.change(screen.getByLabelText('Movement direction'), { target: { value: 'out' } });
    expect(screen.getByLabelText('Flow').textContent).toContain('Net change-2');
    expect(screen.getByRole('button', { name: /Download Stock flow .* as CSV/ })).toHaveProperty(
      'disabled',
      false,
    );
  });

  it('shows the flow figures and when they were read', () => {
    show(MovementFlowPage, '/erp/inventory/flow');
    expect(screen.getByLabelText('Flow')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect(screen.queryByText(/UTC/)).toBeNull();
  });

  it('offers every product back when one product moved nothing', () => {
    reads['entity:StockMovement:inventory-flow:'] = {
      data: { items: [], total: 0 },
      error: null,
    };
    show(MovementFlowPage, '/erp/inventory/flow?range=90&product=p1');
    fireEvent.click(screen.getByRole('button', { name: 'Show every product' }));
    expect(where()).toBe('/erp/inventory/flow?range=90');
  });
});

describe('BatchExpiryPage', () => {
  it('reveals batches beyond the first 200 and resets the visible range on search', () => {
    reads['entity:Batch:inventory-expiry'] = {
      data: {
        items: Array.from({ length: 201 }, (_, index) => ({
          id: String(index),
          batch_number: `L-${index}`,
          quantity: 1,
          expiry_date: addDays(today, 3),
        })),
        complete: true,
      },
      error: null,
    };
    show(BatchExpiryPage, '/erp/inventory/expiry');
    expect(screen.queryByText('L-200')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show more batches' }));
    expect(screen.getByText('L-200')).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search batches' }), {
      target: { value: 'L-' },
    });
    expect(screen.queryByText('L-200')).toBeNull();
  });

  it('counts both expiry windows in the 30-day total and combines held stock with batch and SKU search', () => {
    show(BatchExpiryPage, '/erp/inventory/expiry');
    expect(
      screen.getByText('Within 30 days').closest('dt')?.nextElementSibling?.textContent,
    ).toContain('6');
    const search = screen.getByRole('searchbox', { name: 'Search batches' });
    fireEvent.change(search, { target: { value: 'mlk-1' } });
    expect(screen.getByText('L-1')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: /On hold only/ }));
    expect(screen.queryByText('L-1')).toBeNull();
    expect(screen.getByText('L-2')).toBeTruthy();
    fireEvent.change(search, { target: { value: 'L-1' } });
    expect(screen.getByText('No matching batches')).toBeTruthy();
    expect(screen.getByRole('button', { name: /Download batches/ })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Show all batches' }));
    expect(screen.getByText('L-1')).toBeTruthy();
    expect(screen.getByText('L-2')).toBeTruthy();
  });

  it('lists the batches expiring first and opens one from the keyboard', () => {
    show(BatchExpiryPage, '/erp/inventory/expiry');
    const table = screen.getByRole('table', { name: 'Batches' });
    expect(within(table).getByText('L-1')).toBeTruthy();
    expect(screen.getAllByText('2 batches').length).toBeGreaterThan(0);
    press('j');
    press('Enter');
    expect(where()).toBe('/erp/inventory/batches?record=b1');
  });

  it('keeps All batches as an empty window in the address and prints the window', () => {
    show(BatchExpiryPage, '/erp/inventory/expiry?window=');
    expect(screen.getByRole('button', { name: /^All batches/, pressed: true })).toBeTruthy();
    expect(screen.getByRole('group', { name: 'Batch filters' }).getAttribute('data-print')).toBe(
      'params',
    );
    fireEvent.click(screen.getByRole('button', { name: /^Expired or within 30 days/ }));
    expect(where()).toBe('/erp/inventory/expiry');
    fireEvent.click(screen.getByRole('button', { name: /^All batches/ }));
    expect(where()).toBe('/erp/inventory/expiry?window=');
  });

  it('says where each batch is and counts one warehouse on request', () => {
    show(BatchExpiryPage, '/erp/inventory/expiry');
    const table = screen.getByRole('table', { name: 'Batches' });
    expect(within(table).getByText('Main 3, Annex 1')).toBeTruthy();
    expect(within(table).getAllByRole('link', { name: 'Trace' })[0]?.getAttribute('href')).toBe(
      '/erp/inventory/batch-trace?id=b1',
    );
    fireEvent.change(screen.getByRole('combobox', { name: 'Warehouse' }), {
      target: { value: 'w2' },
    });
    expect(where()).toBe('/erp/inventory/expiry?warehouse=w2');
    const rows = within(screen.getByRole('table', { name: 'Batches' })).getAllByRole('row');
    expect(rows).toHaveLength(2);
    expect(rows[1]?.textContent).toContain('L-1');
    expect(rows[1]?.textContent).toContain('Annex');
    expect(rows[1]?.textContent).not.toContain('Main');
  });

  it('keeps the batches on screen when a refresh fails', () => {
    failRefresh('entity:Batch:inventory-expiry');
    show(BatchExpiryPage, '/erp/inventory/expiry');
    quietFailure('Could not load batches. Down');
    expect(within(screen.getByRole('table', { name: 'Batches' })).getByText('L-1')).toBeTruthy();
  });
});

describe('LowStockPage', () => {
  it('combines a SKU search with a warehouse and clears unmatched filters', () => {
    show(LowStockPage, '/erp/inventory/low-stock?q=N-8');
    fireEvent.click(screen.getByRole('button', { name: /By item/ }));
    fireEvent.change(screen.getByLabelText('Low stock warehouse'), { target: { value: 'w2' } });
    const table = screen.getByRole('table', { name: 'Low stock items' });
    expect(within(table).getAllByRole('row')).toHaveLength(2);
    expect(table.textContent).toContain('Nut · M8');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search low stock' }), {
      target: { value: 'N-6' },
    });
    expect(screen.getByText('No matching low stock')).toBeTruthy();
    expect(screen.getByRole('button', { name: /Download low stock/ })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(
      within(screen.getByRole('table', { name: 'Low stock items' })).getAllByRole('row'),
    ).toHaveLength(4);
  });

  it('lists the products the low-stock figure counts, and each low item on request', () => {
    show(LowStockPage, '/erp/inventory/low-stock');
    expect(readKeys).toContain('entity:StockLevel:low-stock:products');
    expect(
      screen.getByText('2 products have stock at or below the reorder level (3 items).'),
    ).toBeTruthy();
    const products = screen.getByRole('table', { name: 'Low stock products' });
    expect(within(products).getAllByRole('row')).toHaveLength(3);
    expect(products.textContent).toContain('Nut · M6 and 1 more item low');

    fireEvent.click(screen.getByRole('button', { name: /By item/ }));
    expect(readKeys).toContain('entity:StockLevel:low-stock:items');
    expect(
      screen.getByText('3 items are at or below the reorder level in 2 products.'),
    ).toBeTruthy();
    const items = screen.getByRole('table', { name: 'Low stock items' });
    expect(within(items).getAllByRole('row')).toHaveLength(4);
    expect(items.textContent).toContain('Nut · M8');
    expect(within(items).getByRole('row', { name: /Nut · M8.*Annex/ })).toBeTruthy();
    expect(
      within(items).getByRole('row', { name: /Nut · M6.*All warehouses together/ }),
    ).toBeTruthy();
  });

  it('says what the company’s own reorder rule wants ordered', () => {
    show(LowStockPage, '/erp/inventory/low-stock');
    expect(screen.queryByRole('columnheader', { name: 'To order' })).toBeNull();
    cleanup();
    const read = reads['entity:StockLevel:low-stock'];
    const data = read?.data as { readonly items: readonly object[] };
    reads['entity:StockLevel:low-stock'] = {
      data: {
        ...data,
        items: [
          { ...data.items[0], suggested_quantity: 24, priority: 'urgent' },
          { ...data.items[1], priority: 'normal' },
        ],
      },
      error: null,
    };
    show(LowStockPage, '/erp/inventory/low-stock');
    const table = screen.getByRole('table', { name: 'Low stock products' });
    expect(within(table).getByRole('columnheader', { name: 'To order' })).toBeTruthy();
    expect(within(table).getByRole('row', { name: /Bolt.*Urgent.*24/ })).toBeTruthy();
    expect(within(table).getByRole('row', { name: /Nut.*—/ }).textContent).not.toContain('Normal');
  });

  it('sorts the products by how short they are and opens one', () => {
    show(LowStockPage, '/erp/inventory/low-stock');
    const table = screen.getByRole('table', { name: 'Low stock products' });
    fireEvent.click(within(table).getByRole('button', { name: 'Short by' }));
    fireEvent.click(within(table).getByRole('button', { name: 'Short by' }));
    const first = within(table).getAllByRole('row')[1];
    expect(first?.textContent).toContain('Nut');
    if (!first) throw new Error('no row');
    fireEvent.click(first);
    expect(where()).toBe('/erp/catalog/products/p2');
  });

  it('prints its view and keeps the list when a refresh fails', () => {
    failRefresh('entity:StockLevel:low-stock');
    show(LowStockPage, '/erp/inventory/low-stock');
    quietFailure('Could not load low stock. Down');
    expect(screen.getByRole('group', { name: 'Low stock view' }).getAttribute('data-print')).toBe(
      'params',
    );
    expect(screen.getByRole('table', { name: 'Low stock products' }).textContent).toContain('Nut');
  });
});

describe('ValuationReportPage', () => {
  it('distinguishes recorded free stock from unknown cost and displays four-decimal rates', () => {
    reads['entity:StockLevel:valuation'] = {
      data: normalizeValuation({
        rows: [
          {
            product_id: 'p1',
            product_name: 'Free',
            quantity: 2,
            unit_cost: 0,
            cost_unknown: false,
          },
          {
            product_id: 'p2',
            product_name: 'Bulk',
            quantity: 1000.0123,
            unit_cost: 0.004,
            total_value: 4,
            cost_unknown: false,
          },
          { product_id: 'p3', product_name: 'Legacy', quantity: 1, unit_cost: 0 },
        ],
      }),
      error: null,
    };
    show(ValuationReportPage, '/erp/inventory/valuation');
    const table = screen.getByRole('table', { name: /Stock valuation/ });
    expect(within(table).getByText('Unknown')).toBeTruthy();
    expect(within(table).getByText('$0.004')).toBeTruthy();
    expect(within(table).getByText('1,000.0123')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Review stock'), { target: { value: 'cost' } });
    expect(within(table).getByText('Legacy')).toBeTruthy();
    expect(within(table).queryByText('Free')).toBeNull();
  });

  it('finds missing costs even on negative lines and focuses the same product across warehouses', () => {
    reads['entity:StockLevel:valuation'] = {
      data: normalizeValuation({
        rows: [
          {
            product_id: 'p1',
            product_name: 'Bolt',
            warehouse_id: 'w1',
            warehouse_name: 'Main',
            quantity: -2,
            cost_unknown: true,
          },
          {
            product_id: 'p1',
            product_name: 'Bolt',
            warehouse_id: 'w2',
            warehouse_name: 'Annex',
            quantity: 5,
            unit_cost: 2,
            total_value: 10,
          },
          {
            product_id: 'p2',
            product_name: 'Nut',
            warehouse_id: 'w2',
            warehouse_name: 'Annex',
            quantity: 4,
            unit_cost: 1,
            product_deleted: true,
          },
        ],
      }),
      error: null,
    };
    show(ValuationReportPage, '/erp/inventory/valuation?issue=cost&warehouse=w1');
    const table = screen.getByRole('table', { name: /Stock valuation/ });
    expect(within(table).getByText('Unknown')).toBeTruthy();
    expect(within(table).getByText('Negative stock')).toBeTruthy();
    fireEvent.click(within(table).getByRole('button', { name: 'Show Bolt across warehouses' }));
    expect(where()).toBe('/erp/inventory/valuation?product=p1');
    expect(within(table).getByText('Annex')).toBeTruthy();
    expect(within(table).getByText('$10.00', { selector: 'tfoot td' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /All products · Bolt/ }));
    fireEvent.change(screen.getByLabelText('Review stock'), { target: { value: 'deleted' } });
    expect(within(table).getByText('Nut', { exact: false })).toBeTruthy();
    expect(within(table).queryByText('Bolt')).toBeNull();
  });

  it('does not silently substitute current stock for an invalid closing date', () => {
    show(ValuationReportPage, '/erp/inventory/valuation?as_of=9999-12-31');
    expect(screen.getByText('Choose a valid date through today.')).toBeTruthy();
    expect(screen.queryByRole('table', { name: /Stock valuation/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show stock now' }));
    expect(screen.getByRole('table', { name: /Stock valuation/ })).toBeTruthy();
  });

  it('values the stock and keeps a search in the address until it is cleared', async () => {
    show(ValuationReportPage, '/erp/inventory/valuation');
    expect(screen.getByLabelText('Valuation')).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search products' }), {
      target: { value: 'zzz' },
    });
    expect(screen.getByRole('searchbox', { name: 'Search products' })).toHaveProperty(
      'value',
      'zzz',
    );
    await waitFor(() => expect(where()).toBe('/erp/inventory/valuation?q=zzz'));
    expect(screen.getByText('No line matches “zzz”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/erp/inventory/valuation');
    expect(screen.getByRole('table', { name: /Stock valuation/ }).textContent).toContain('Bolt');
  });

  it('shows what stock was worth when a day ended, beside the inventory accounts', () => {
    reads['entity:StockMovement:valuation:2026-11-30'] = {
      data: normalizeClosingValuation({
        as_of: '2026-11-30',
        rows: [
          {
            product_id: 'p1',
            product_name: 'Bolt',
            warehouse_id: 'w1',
            warehouse_name: 'Main',
            quantity: 4,
            unit_cost: 2,
            total_value: 8,
          },
        ],
        total_value: 8,
        estimated: true,
        valued_at: '2026-12-02T08:00:00Z',
        in_transit_value: 3,
        late_entries: { count: 1, quantity: 2, value: 4 },
        closing_value: 15,
        accounts: [
          {
            account_id: 'a1',
            account_code: '1200',
            account_name: 'Inventory',
            stock_value: 15,
            ledger_balance: 12,
            difference: 3,
          },
        ],
      }),
      error: null,
    };
    show(ValuationReportPage, '/erp/inventory/valuation?as_of=2026-11-30');
    const closing = screen.getByText('Closing value').closest('dl')!;
    expect(closing.textContent).toContain('On the way between warehouses$3.00');
    expect(closing.textContent).toContain('Entered after the day closed (1 movement)$4.00');
    expect(closing.textContent).toContain('Closing value$15.00');
    expect(screen.getByText(/^Estimated\. No closing value was recorded/)).toBeTruthy();
    const accounts = screen.getByRole('table', { name: /inventory accounts/ });
    expect(accounts.textContent).toContain('1200 Inventory$15.00$12.00$3.00');
    fireEvent.click(screen.getByRole('button', { name: 'Show stock now' }));
    expect(where()).toBe('/erp/inventory/valuation');
    expect(screen.queryByText('Closing value')).toBeNull();
  });

  it('prints the search once, as a parameter', () => {
    show(ValuationReportPage, '/erp/inventory/valuation?q=bolt');
    const search = screen.getByRole('searchbox', {
      name: 'Search products',
    }).parentElement;
    expect(search?.getAttribute('data-print-text')).toBe('Search: “bolt”');
    expect(screen.queryByText(/“bolt”/)).toBeNull();
  });
});

describe('CogsReportPage', () => {
  it('compares all products using server totals even with a filter and truncated detail', () => {
    const current = reads['entity:StockMovement:cogs:']?.data as Record<string, unknown>;
    reads['entity:StockMovement:cogs:2026-01-01:2026-01-31'] = {
      data: { ...current, total: 60, truncated: true },
      error: null,
    };
    reads['entity:StockMovement:cogs:2025-12-01:2025-12-31'] = {
      data: { ...current, total: 40 },
      error: null,
    };
    show(CogsReportPage, '/erp/inventory/cogs?range=custom&from=2026-01-01&to=2026-01-31&q=bolt');
    fireEvent.click(screen.getByRole('switch', { name: /Compare previous period/ }));
    expect(where()).toContain('compare=previous');
    expect(screen.getByText(/Previous period/).textContent).toMatch(/40\.00.*20\.00.*\+50%/);
    expect(screen.getByText(/Period total/).textContent).toContain('60.00');
    expect(screen.queryByText(/of period/)).toBeNull();
  });

  it('uses true category shares and supports toggling a category from its breakdown', () => {
    show(CogsReportPage, '/erp/inventory/cogs');
    const hardware = screen.getByRole('button', { name: /Hardware/ });
    expect(hardware.textContent).toContain('88.2% of period');
    fireEvent.click(hardware);
    expect(where()).toContain('category=Hardware');
    expect(screen.queryByText('Glue')).toBeNull();
    fireEvent.click(hardware);
    expect(screen.getByText('Glue')).toBeTruthy();
  });

  it('filters net returns and zero-unit adjustments without inventing average costs', () => {
    reads['entity:StockMovement:cogs:'] = {
      data: {
        rows: [
          {
            productId: 'a',
            name: 'Adjustment',
            category: 'Hardware',
            units: 0,
            cogs: 10,
            avgUnitCost: 0,
          },
          {
            productId: 'b',
            name: 'Refund',
            category: 'Chemicals',
            units: -1,
            cogs: -4,
            avgUnitCost: 4,
          },
        ],
        total: 6,
        truncated: false,
      },
      error: null,
    };
    show(CogsReportPage, '/erp/inventory/cogs?kind=returns');
    expect(screen.getByText('Refund')).toBeTruthy();
    expect(screen.queryByText('Adjustment')).toBeNull();
    expect(screen.queryByText(/of period/)).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Product activity' }), {
      target: { value: 'zero-units' },
    });
    expect(screen.getByText('No net units')).toBeTruthy();
    expect(screen.getByText('Adjustment').closest('tr')?.textContent).toContain('—');
    expect(screen.queryByText('Refund')).toBeNull();
  });

  it('does not widen an invalid custom date into an unbounded report', () => {
    show(CogsReportPage, '/erp/inventory/cogs?range=custom&from=2026-02-30&to=2026-03-01');
    expect(screen.getByText('Enter valid dates for the report.')).toBeTruthy();
    expect(readKeys.some((key) => key?.startsWith('entity:StockMovement:cogs:'))).toBe(false);
    expect(screen.getByRole('button', { name: 'Export CSV' })).toHaveProperty('disabled', true);
  });

  it('reads a category filter from the address and clears search and category together', () => {
    show(CogsReportPage, '/erp/inventory/cogs?category=Hardware&q=glue');
    expect(screen.getByText('No product matches “glue”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/erp/inventory/cogs');
    const table = screen.getByRole('table', {
      name: 'Cost of goods sold by product',
    });
    expect(within(table).getByText('Glue')).toBeTruthy();
    expect(within(table).getByText('Total shown')).toBeTruthy();
  });

  it('prints the search once, as a parameter', () => {
    show(CogsReportPage, '/erp/inventory/cogs?q=bolt');
    const search = screen.getByRole('searchbox', {
      name: 'Search products',
    }).parentElement;
    expect(search?.getAttribute('data-print-text')).toBe('Search: “bolt”');
    expect(screen.queryByText(/“bolt”/)).toBeNull();
  });

  it('drops a custom period from the address together with its dates', () => {
    show(CogsReportPage, '/erp/inventory/cogs?range=custom&from=2026-01-01&to=2026-01-31&q=bolt');
    fireEvent.click(screen.getByRole('button', { name: '30 days' }));
    expect(where()).toBe('/erp/inventory/cogs?q=bolt');
  });

  it('shows the custom dates of the address after Back, not the ones typed before it', () => {
    const custom = (from: string, to: string) =>
      `/erp/inventory/cogs?range=custom&from=${from}&to=${to}`;
    function Back() {
      const navigate = useNavigate();
      return (
        <button tabIndex={0} onClick={() => void navigate(-1)}>
          Back
        </button>
      );
    }
    render(
      <MemoryRouter
        initialEntries={[custom('2026-01-01', '2026-01-31'), custom('2026-02-01', '2026-02-28')]}
        initialIndex={1}
      >
        <CogsReportPage />
        <Back />
      </MemoryRouter>,
    );
    const from = () => screen.getByLabelText('From');
    fireEvent.change(from(), { target: { value: '2026-02-10' } });
    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    expect(from()).toHaveProperty('value', '2026-01-01');
    expect(screen.getByLabelText('To')).toHaveProperty('value', '2026-01-31');
  });

  it('says why a cut-off report cannot be exported', () => {
    const read = reads['entity:StockMovement:cogs:'];
    reads['entity:StockMovement:cogs:'] = {
      data: { ...(read?.data as Record<string, unknown>), truncated: true },
      error: null,
    };
    show(CogsReportPage, '/erp/inventory/cogs');
    const button = screen.getByRole('button', { name: 'Export CSV' });
    expect(button).toHaveProperty('disabled', true);
    expect(button.getAttribute('title')).toBe(
      'The report hit its row limit; narrow the dates to export.',
    );
  });
});

describe('LandedCostPage', () => {
  it('filters allocation history by bill and status and clears both filters', () => {
    show(LandedCostPage, '/erp/inventory/landed-costs?q=bl-7');
    const table = within(screen.getByRole('table', { name: 'Landed cost allocations' }));
    expect(table.getByText('GR-1')).toBeTruthy();
    expect(table.queryByText('GR-3')).toBeNull();
    expect(table.getByText('Total shown')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Reversed' }));
    expect(where()).toContain('status=reversed');
    expect(screen.getByText('No matching allocations')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/erp/inventory/landed-costs');
    expect(table.getByText('GR-3')).toBeTruthy();
  });

  it('projects receipt costs and requires acknowledgement of a repeated bill', async () => {
    show(LandedCostPage, '/erp/inventory/landed-costs?receipt=r1');
    const sheet = within(screen.getByRole('dialog', { name: 'Allocate landed costs' }));
    fireEvent.change(sheet.getByLabelText(/Bill number/), { target: { value: ' bl-7 ' } });
    fireEvent.click(sheet.getByRole('button', { name: /Next: Cost Lines/ }));
    fireEvent.change(sheet.getByRole('spinbutton', { name: 'Cost 1 amount' }), {
      target: { value: '1.005' },
    });
    expect(sheet.getByText('$51.01')).toBeTruthy();
    const form = sheet.getByRole('spinbutton', { name: 'Cost 1 amount' }).closest('form')!;
    fireEvent.submit(form);
    expect(callErpFunction).not.toHaveBeenCalled();
    fireEvent.click(sheet.getByRole('button', { name: 'Back' }));
    fireEvent.click(sheet.getByRole('checkbox', { name: /another charge/ }));
    callErpFunction.mockResolvedValueOnce({
      total_cost: 1.02,
      method: 'by_value',
      allocations: [],
    });
    fireEvent.submit(form);
    fireEvent.submit(form);
    expect(await screen.findByText(/\$1\.02 spread over/)).toBeTruthy();
    expect(callErpFunction).toHaveBeenCalledTimes(1);
  });

  it('does not open a posting sheet from a direct link without permission', () => {
    denied.add('landedcost:create');
    show(LandedCostPage, '/erp/inventory/landed-costs?receipt=r1');
    expect(screen.queryByRole('dialog', { name: 'Allocate landed costs' })).toBeNull();
  });

  it('does not treat receipts as uncosted when allocations are incomplete', () => {
    const read = reads['entity:GoodsReceipt:landed'];
    reads['entity:GoodsReceipt:landed'] = {
      data: { ...(read?.data as Record<string, unknown>), incomplete: true },
      error: null,
    };
    show(LandedCostPage, '/erp/inventory/landed-costs');
    expect(
      screen.queryByRole('list', { name: 'Received deliveries without landed costs' }),
    ).toBeNull();
    expect(screen.getByRole('button', { name: 'Allocate costs' })).toHaveProperty('disabled', true);
  });

  it('lists the allocations with their total and opens the form with n', () => {
    show(LandedCostPage, '/erp/inventory/landed-costs');
    const table = screen.getByRole('table', {
      name: 'Landed cost allocations',
    });
    expect(within(table).getByText('Total landed')).toBeTruthy();
    expect(within(table).getByText(/Freight.*Duty/)).toBeTruthy();
    const allocate = screen.getByRole('button', { name: 'Allocate costs' });
    expect(allocate.getAttribute('aria-keyshortcuts')).toBe('n');
    press('n');
    expect(screen.getByRole('dialog', { name: 'Allocate landed costs' })).toBeTruthy();
  });

  it('does not offer a receipt whose costs are older than the allocations listed', () => {
    const read = reads['entity:GoodsReceipt:landed'];
    reads['entity:GoodsReceipt:landed'] = {
      data: {
        ...(read?.data as Record<string, unknown>),
        costs: new Map(['r1', 'r2', 'r3'].map((id) => [id, { count: 1, total: 5 }])),
      },
      error: null,
    };
    show(LandedCostPage, '/erp/inventory/landed-costs');
    expect(
      screen.queryByRole('list', {
        name: 'Received deliveries without landed costs',
      }),
    ).toBeNull();
  });

  it('adds a later bill to a receipt that has one, under one id for its retries', async () => {
    callErpFunction.mockRejectedValueOnce(new Error('Connection lost'));
    show(LandedCostPage, '/erp/inventory/landed-costs');
    fireEvent.click(screen.getByText('GR-1'));
    fireEvent.click(
      within(screen.getByRole('dialog', { name: 'GR-1' })).getByRole('button', {
        name: 'Add another cost',
      }),
    );
    const sheet = screen.getByRole('dialog', { name: 'Allocate landed costs' });
    expect(within(sheet).getByText(/already carries 1 landed cost, \$50\.00 in all/)).toBeTruthy();
    fireEvent.change(within(sheet).getByLabelText(/Bill number/), { target: { value: 'C-9' } });
    fireEvent.click(within(sheet).getByRole('button', { name: /Next: Cost Lines/ }));
    fireEvent.change(within(sheet).getByRole('spinbutton', { name: 'Cost 1 amount' }), {
      target: { value: '12' },
    });
    const form = sheet.querySelector('form');
    if (!form) throw new Error('no form');
    fireEvent.submit(form);
    await within(sheet).findByText('Connection lost');
    callErpFunction.mockResolvedValueOnce({ method: 'by_value', costs: [], allocations: [] });
    fireEvent.submit(form);
    await waitFor(() => expect(callErpFunction).toHaveBeenCalledTimes(2));
    const [first, second] = callErpFunction.mock.calls;
    expect(first).toEqual(second);
    expect(first?.[1]).toMatchObject({ goods_receipt_id: 'r1', bill_reference: 'C-9' });
    expect(first?.[1]).toHaveProperty('id', expect.stringMatching(/^[0-9a-f-]{36}$/));
  });

  it('reverses a landed cost with a reason', async () => {
    callErpFunction.mockResolvedValueOnce({ from_stock: 30, from_cost_of_sales: 20 });
    show(LandedCostPage, '/erp/inventory/landed-costs');
    fireEvent.click(screen.getByText('GR-1'));
    const sheet = screen.getByRole('dialog', { name: 'GR-1' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Reverse' }));
    fireEvent.click(within(sheet).getByRole('button', { name: 'Reverse landed cost' }));
    expect(within(sheet).getByText('Say why it is reversed.')).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
    fireEvent.change(within(sheet).getByRole('textbox', { name: /Reason/ }), {
      target: { value: 'Typed twice' },
    });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Reverse landed cost' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('reverseLandedCost', {
        id: 'lc1',
        reason: 'Typed twice',
      }),
    );
  });

  it('keeps a reversed cost in the list, out of the total, and not reversible again', () => {
    show(LandedCostPage, '/erp/inventory/landed-costs');
    const table = screen.getByRole('table', { name: 'Landed cost allocations' });
    expect(within(table).getByText('Reversed')).toBeTruthy();
    expect(screen.getAllByText('$50.00').length).toBeGreaterThan(1);
    expect(screen.queryByText('$75.00')).toBeNull();
    fireEvent.click(within(table).getByText('GR-3'));
    const sheet = screen.getByRole('dialog', { name: 'GR-3' });
    expect(within(sheet).getByText(/Wrong receipt/)).toBeTruthy();
    expect(within(sheet).queryByRole('button', { name: 'Reverse' })).toBeNull();
  });

  it('offers no reversal without the permission', () => {
    denied.add('landedcost:void');
    show(LandedCostPage, '/erp/inventory/landed-costs');
    fireEvent.click(screen.getByText('GR-1'));
    expect(screen.queryByRole('button', { name: 'Reverse' })).toBeNull();
  });

  it('asks before dropping a typed cost', () => {
    show(LandedCostPage, '/erp/inventory/landed-costs');
    fireEvent.click(screen.getByRole('button', { name: 'Allocate costs' }));
    const sheet = screen.getByRole('dialog', { name: 'Allocate landed costs' });
    fireEvent.click(within(sheet).getByRole('button', { name: /Next: Cost Lines/ }));
    fireEvent.change(within(sheet).getByRole('spinbutton', { name: 'Cost 1 amount' }), {
      target: { value: '12' },
    });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('dialog', { name: 'Allocate landed costs' })).toBeNull();
  });

  it('marks the cost without an amount and focuses it', async () => {
    show(LandedCostPage, '/erp/inventory/landed-costs?receipt=r2');
    const sheet = screen.getByRole('dialog', { name: 'Allocate landed costs' });
    fireEvent.click(within(sheet).getByRole('button', { name: /Next: Cost Lines/ }));
    fireEvent.change(within(sheet).getByRole('textbox', { name: 'Cost 1 description' }), {
      target: { value: 'Truck' },
    });
    const form = sheet.querySelector('form');
    if (!form) throw new Error('no form');
    fireEvent.submit(form);
    const amount = within(sheet).getByRole('spinbutton', {
      name: 'Cost 1 amount',
    });
    expect(amount.getAttribute('aria-invalid')).toBe('true');
    await waitFor(() => expect(document.activeElement).toBe(amount));
    expect(callErpFunction).not.toHaveBeenCalled();
  });
});

describe('LandedCostPage results', () => {
  const submitSheet = (amount: string) => {
    const sheet = screen.getByRole('dialog', { name: 'Allocate landed costs' });
    fireEvent.click(within(sheet).getByRole('button', { name: /Next: Cost Lines/ }));
    const field = within(sheet).getByRole('spinbutton', {
      name: 'Cost 1 amount',
    });
    fireEvent.change(field, { target: { value: amount } });
    const form = sheet.querySelector('form');
    if (!form) throw new Error('no form');
    fireEvent.submit(form);
    return field;
  };

  it('marks a cost too small for the currency and focuses it', async () => {
    show(LandedCostPage, '/erp/inventory/landed-costs?receipt=r2');
    const amount = submitSheet('0.001');
    expect(amount.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Amounts must be at least 0.01.')).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(amount));
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('lands focus on what was allocated, with a visible ring', async () => {
    callErpFunction.mockResolvedValue({
      method: 'by_value',
      costs: [{ cost_type: 'freight', amount: 12 }],
      allocations: [],
    });
    show(LandedCostPage, '/erp/inventory/landed-costs?receipt=r2');
    submitSheet('12');
    await waitFor(() => expect(document.activeElement?.textContent).toContain('spread over'));
    expect(document.activeElement?.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('lists its create action under its own wording in the ? sheet', () => {
    function Listed() {
      return (
        <output data-testid="keys">
          {usePageShortcuts()
            .map((s) => `${s.key} ${s.label}`)
            .join('|')}
        </output>
      );
    }
    render(
      <MemoryRouter initialEntries={['/erp/inventory/landed-costs']}>
        <LandedCostPage />
        <Listed />
      </MemoryRouter>,
    );
    expect(screen.getByTestId('keys').textContent).toContain('n Allocate costs');
  });
});

describe('SerialTracePage', () => {
  it('links to the batch and filters the unit history by warehouse and document', () => {
    reads['entity:SerialNumber:trace:'] = {
      data: {
        items: [{ id: 's1', serial: 'SN-1', product_id: 'p1', batch_id: 'b1', created_at: recent }],
      },
      error: null,
    };
    reads['entity:StockMovement:serial-trace:'] = {
      data: {
        items: [
          {
            id: 'm1',
            serial_number: 'SN-1',
            movement_type: 'goods_receipt',
            warehouse_name: 'Main',
            reference_number: 'GR-1',
            moved_at: recent,
          },
          {
            id: 'm2',
            serial_number: 'SN-1',
            movement_type: 'sale',
            warehouse_name: 'Annex',
            reference_number: 'S-1',
            moved_at: recent,
          },
        ],
      },
      error: null,
    };
    show(SerialTracePage, '/erp/inventory/serial-trace?serial=SN-1');
    expect(screen.getByRole('link', { name: 'Trace batch' }).getAttribute('href')).toBe(
      '/erp/inventory/batch-trace?id=b1',
    );
    fireEvent.change(screen.getByRole('combobox', { name: 'Movement warehouse' }), {
      target: { value: 'Main' },
    });
    expect(screen.queryByText(/S-1/)).toBeNull();
    expect(screen.getByText(/GR-1/)).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search movements' }), {
      target: { value: 'S-1' },
    });
    expect(screen.getByText('No matching movements')).toBeTruthy();
    const csv = screen.getByRole('button', { name: /Download movements/ });
    expect(csv).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(csv).toHaveProperty('disabled', false);
    expect(screen.getByText(/S-1/)).toBeTruthy();
  });

  it('lists recent serials and clears a search that found nothing', () => {
    const { unmount } = show(SerialTracePage, '/erp/inventory/serial-trace');
    expect(screen.getByRole('list', { name: 'Recently recorded serial numbers' })).toBeTruthy();
    unmount();
    show(SerialTracePage, '/erp/inventory/serial-trace?serial=XYZ');
    expect(screen.getByText('No unit has the serial XYZ')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }));
    expect(where()).toBe('/erp/inventory/serial-trace');
    expect(screen.getByRole('searchbox', { name: 'Serial number' })).toHaveProperty('value', '');
  });

  it('adds the picked unit to the address when several share a serial', () => {
    reads['entity:SerialNumber:trace:'] = {
      data: {
        items: [
          { id: 's1', serial: 'SN-1', status: 'available', created_at: recent },
          { id: 's2', serial: 'SN-1', status: 'sold', created_at: recent },
        ],
      },
      error: null,
    };
    show(SerialTracePage, '/erp/inventory/serial-trace?serial=SN-1');
    const units = screen.getByRole('list', { name: 'Units with this serial' });
    const second = within(units).getAllByRole('button')[1];
    if (!second) throw new Error('no second unit');
    fireEvent.click(second);
    expect(where()).toBe('/erp/inventory/serial-trace?serial=SN-1&id=s2');
  });

  it('says older movements may be missing when the search for them was cut short', () => {
    const unit = {
      id: 's1',
      serial: 'SN-1',
      product_id: 'p1',
      status: 'sold',
      created_at: recent,
    };
    const sale = {
      id: 'm1',
      movement_type: 'sale',
      quantity: -1,
      serial_number: 'SN-1',
    };
    reads['entity:SerialNumber:trace:'] = {
      data: { items: [unit] },
      error: null,
    };
    reads['entity:StockMovement:serial-trace:'] = {
      data: {
        items: [{ ...sale, moved_at: recent }],
        total: 9000,
        truncated: true,
      },
      error: null,
    };
    const note = /^Older movements may be missing: only the newest 1 that mention this serial/;
    const { unmount } = show(SerialTracePage, '/erp/inventory/serial-trace?serial=SN-1');
    expect(screen.getByText(note)).toBeTruthy();
    unmount();
    reads['entity:StockMovement:serial-trace:'] = {
      data: {
        items: [{ ...sale, moved_at: recent }],
        total: 1,
        truncated: false,
      },
      error: null,
    };
    show(SerialTracePage, '/erp/inventory/serial-trace?serial=SN-1');
    expect(
      screen.getByRole('list', {
        name: 'Movements of this unit, oldest first',
      }),
    ).toBeTruthy();
    expect(screen.queryByText(note)).toBeNull();
  });
});

describe('CountReviewPage', () => {
  const url = '/erp/inventory/counts/c1';
  const pattern = '/erp/inventory/counts/:id';

  it('totals every line and sorts them', () => {
    show(CountReviewPage, url, pattern);
    fireEvent.click(screen.getByRole('button', { name: 'All lines' }));
    const table = screen.getByRole('table', { name: 'Count lines' });
    expect(within(table).getByText('All lines')).toBeTruthy();
    fireEvent.click(within(table).getByRole('button', { name: 'Item' }));
    expect(within(table).getAllByRole('row')[1]?.textContent).toContain('Bolt');
    fireEvent.click(within(table).getByRole('button', { name: 'Item' }));
    expect(within(table).getAllByRole('row')[1]?.textContent).toContain('Nut');
  });

  it('puts focus on the status once the count is approved', async () => {
    callErpFunction.mockImplementation(async () => {
      const read = reads['entity:StockCount:review:'];
      reads['entity:StockCount:review:'] = {
        data: {
          ...(read?.data as Record<string, unknown>),
          status: 'approved',
        },
        error: null,
      };
      return {};
    });
    show(CountReviewPage, url, pattern);
    const approve = screen.getByRole('button', { name: 'Approve and post' });
    approve.focus();
    fireEvent.click(approve);
    const dialog = screen.getByRole('alertdialog', {
      name: 'Approve this count?',
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Approve and post' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('approveStockCount', {
        stock_count_id: 'c1',
      }),
    );
    await waitFor(() => expect(document.activeElement?.tagName).toBe('P'));
    expect(document.activeElement?.textContent).toContain('Approved');
    expect(screen.queryByRole('button', { name: 'Approve and post' })).toBeNull();
    expect(document.activeElement?.className).toContain('focus-visible:ring');
  });

  it('says that a count waits for approval, and why', async () => {
    callErpFunction.mockResolvedValue({
      status: 'pending_approval',
      approval_note: 'Losses over 100 need the manager.',
    });
    show(CountReviewPage, url, pattern);
    fireEvent.click(screen.getByRole('button', { name: 'Approve and post' }));
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Approve and post' }),
    );
    await waitFor(() =>
      expect(toast).toHaveBeenCalledWith(
        'Sent for approval. Losses over 100 need the manager.',
        'info',
      ),
    );
    expect(toast).toHaveBeenCalledTimes(1);
  });

  it('names the units behind a difference and leaves uncounted lines alone', () => {
    const read = reads['entity:StockCount:review-lines:'];
    reads['entity:StockCount:review-lines:'] = {
      data: [
        ...(read?.data as readonly object[]),
        {
          id: 'l3',
          name: 'Washer',
          variant: '',
          sku: '',
          expected: null,
          counted: null,
          variance: null,
          cost: 1,
          added: false,
          units: [],
        },
      ],
      error: null,
    };
    show(CountReviewPage, url, pattern);
    expect(screen.getByText('Missing: S1, S2')).toBeTruthy();
    expect(screen.getByText('1 line not counted; their stock stays')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'All lines' }));
    const washer = screen.getAllByRole('row').find((row) => row.textContent?.includes('Washer'));
    expect(washer?.textContent).toContain('Not counted');
  });

  it('sends a finished count back to counting', async () => {
    callErpFunction.mockResolvedValue({});
    show(CountReviewPage, url, pattern);
    fireEvent.click(screen.getByRole('button', { name: 'Send back to counting' }));
    const dialog = screen.getByRole('alertdialog', {
      name: 'Send this count back to counting?',
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Send back' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('reopenStockCount', { stock_count_id: 'c1' }),
    );
  });

  it('offers to go on with a count that is still counted', () => {
    const read = reads['entity:StockCount:review:'];
    reads['entity:StockCount:review:'] = {
      data: { ...(read?.data as Record<string, unknown>), status: 'in_progress' },
      error: null,
    };
    show(CountReviewPage, url, pattern);
    expect(screen.getByRole('link', { name: 'Continue counting' }).getAttribute('href')).toBe(
      '/erp/inventory/count/c1',
    );
    expect(screen.queryByRole('button', { name: 'Approve and post' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Send back to counting' })).toBeNull();
  });

  it('gives focus back to Cancel count when the count is kept', () => {
    show(CountReviewPage, url, pattern);
    const cancel = screen.getByRole('button', { name: 'Cancel count' });
    cancel.focus();
    fireEvent.click(cancel);
    const dialog = screen.getByRole('alertdialog', {
      name: 'Cancel this count?',
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Keep count' }));
    expect(document.activeElement).toBe(cancel);
  });

  it('words the cancel prompt so keeping the count reads plainly', () => {
    show(CountReviewPage, url, pattern);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel count' }));
    const dialog = screen.getByRole('alertdialog', {
      name: 'Cancel this count?',
    });
    expect(within(dialog).getByRole('button', { name: 'Cancel count' })).toBeTruthy();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Keep count' }));
    expect(screen.queryByRole('alertdialog', { name: 'Cancel this count?' })).toBeNull();
    expect(callErpFunction).not.toHaveBeenCalled();
  });
});
