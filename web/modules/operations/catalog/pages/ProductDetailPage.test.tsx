/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => ({
  failing: new Set<string>(),
  stale: new Set<string>(),
  reloads: new Map<string, () => void>(),
  levels: [] as Record<string, unknown>[],
  lowStock: undefined as Record<string, unknown>[] | undefined,
  variants: null as Record<string, unknown>[] | null,
  denied: new Set<string>(),
  tax: {} as Record<string, unknown>,
  history: [
    {
      id: 'h1',
      at: '2026-11-18T10:00:00Z',
      by: 'Ana',
      reason: '',
      fields: ['price'],
      variant: false,
      rollback: false,
    },
  ] as Record<string, unknown>[],
  call: vi.fn(),
  hidden: {} as Record<string, string[]>,
}));

const PRODUCT = {
  id: 'p1',
  name: 'Linen shirt',
  sku: 'LS-1',
  price: 40,
  cost_price: 20,
  is_active: true,
  product_type: 'variant',
  track_inventory: true,
  unit_of_measure: 'pcs',
  category_id: 'c1',
};

const VARIANTS = [
  { id: 'v1', name: 'Linen shirt - M', sku: 'LS-1-M', pricing_mode: 'fixed', price: 45 },
  { id: 'v2', name: 'Linen shirt - S', sku: 'LS-1-S', pricing_mode: 'same' },
];

const answers: Record<string, () => unknown> = {
  'entity:Product:detail:p1': () => ({ ...PRODUCT, ...mocks.tax }),
  'entity:PriceHistory:product:p1': () => ({
    items: [
      {
        id: 'h1',
        old_price: 30,
        new_price: 40,
        old_cost_price: 15,
        new_cost_price: 20,
        reason: 'Spring revision',
      },
      { id: 'h2', variant_id: 'v1', old_price: 40, new_price: 45, reason: 'Size change' },
      {
        id: 'h3',
        old_price: 30,
        new_price: 30,
        old_cost_price: 10,
        new_cost_price: 15,
        reason: 'Supplier change',
      },
    ],
    total: 3,
  }),
  'entity:Product:stats:p1': () => ({ stockQty: 4, forecastedQty: 4, soldQty: 2 }),
  'entity:Product:nav:p1': () => ({ previous_id: 'p0', next_id: 'p2', position: 2, total: 3 }),
  'entity:ProductVariant:count:of:p1': () => VARIANTS.length,
  'refs:product:': () => new Map([['Category', 'Shirts']]),
  'entity:Product:history:p1': () => ({ entries: mocks.history, total: mocks.history.length }),
  'entity:StockLevel:low-stock:product:p1': () => ({ items: mocks.lowStock }),
  'entity:StockLevel:product:p1': () => ({ items: mocks.levels, total: mocks.levels.length }),
  'entity:Warehouse:labels:': () => new Map([['w1', 'Main']]),
  'entity:StockMovement:product:p1:': () => ({ items: [], total: 0 }),
  'entity:ProductVariant:of:p1:detail': () => {
    const items = mocks.variants ?? VARIANTS;
    return { items, total: items.length };
  },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const name = Object.keys(answers).find((prefix) => key?.startsWith(prefix));
    const failed = name !== undefined && mocks.failing.has(name);
    const stale = name !== undefined && mocks.stale.has(name);
    const reload = vi.fn();
    if (name) mocks.reloads.set(name, reload);
    return {
      data: name && !failed ? answers[name]?.() : undefined,
      error: failed || stale ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      reload,
      updatedAt: name && !failed ? Date.now() : null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(),
  callErpFunction: mocks.call,
  fetchEntitiesById: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCurrency: () => 'USD',
  useErpBootstrap: () => ({
    data: { enabledModules: new Set<string>(), hiddenFields: mocks.hidden },
  }),
}));
vi.mock('@erp/components/StockFlowChart', () => ({
  StockFlowChart: ({ title }: { readonly title: string }) => <figure aria-label={title} />,
}));
vi.mock('@erp/components/ErpPage', async (importOriginal) => {
  const original = await importOriginal<typeof import('@erp/components/ErpPage')>();
  return {
    ...original,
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
  };
});

import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import ProductDetailPage from './ProductDetailPage';

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderProduct(entry = '/erp/catalog/products/p1') {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <Routes>
        <Route path="/erp/catalog/products/:id" element={<ProductDetailPage />} />
        <Route path="*" element={null} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
}

const location = () => screen.getByRole('status', { name: 'Location' }).textContent;

afterEach(() => {
  cleanup();
  mocks.failing.clear();
  mocks.stale.clear();
  mocks.reloads.clear();
  mocks.levels = [];
  mocks.lowStock = undefined;
  mocks.variants = null;
  mocks.denied.clear();
  mocks.hidden = {};
  mocks.tax = {};
  answers['entity:Product:stats:p1'] = () => ({ stockQty: 4, forecastedQty: 4, soldQty: 2 });
  mocks.history = mocks.history.map((h) => ({ ...h, rollback: false }));
  mocks.call.mockReset();
  vi.mocked(invalidateErpResources).mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('ProductDetailPage', () => {
  it('shows the product, its figures, and its latest edit with its time', () => {
    renderProduct();
    expect(screen.getByRole('region', { name: 'Linen shirt' })).toBeTruthy();
    expect(screen.getByRole('region', { name: 'Summary' }).textContent).toContain('Shirts');
    const edits = screen.getByRole('list', { name: 'Edits, newest first' });
    expect(edits.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-18T10:00:00.000Z');
    expect(edits.textContent).toContain('Ana');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('leaves the cost out for a role that does not see it', () => {
    renderProduct();
    expect(screen.getByText('Cost')).toBeTruthy();
    cleanup();
    mocks.hidden = { product: ['cost_price'] };
    renderProduct('/erp/catalog/products/p1');
    expect(screen.queryByText('Cost')).toBeNull();
    cleanup();
    renderProduct('/erp/catalog/products/p1?tab=pricing');
    const prices = screen.getByText('Selling price').closest('dl');
    expect(prices?.textContent).toContain('Tax rate');
    expect(prices?.textContent).not.toMatch(/Cost|Margin/);
    expect(screen.queryByText('Margin')).toBeNull();
    expect(screen.queryByText('Gross profit per unit')).toBeNull();
    expect(screen.queryByRole('spinbutton', { name: 'Target margin (%)' })).toBeNull();
    expect(screen.getByRole('list', { name: 'Variant prices' }).textContent).not.toContain(
      'margin',
    );
    const history = screen.getByRole('list', { name: 'Price changes, newest first' });
    expect(history.textContent).not.toMatch(/cost|Supplier change/);
  });

  it('previews unit profit, flags a floor violation and calculates a target price without saving', () => {
    mocks.tax = { min_price: 25 };
    renderProduct('/erp/catalog/products/p1?tab=pricing');
    const price = screen.getByRole('spinbutton', { name: 'Proposed price' });
    fireEvent.change(price, { target: { value: '22' } });
    expect(screen.getByText(/^Below the minimum price/)).toBeTruthy();
    expect(screen.getByText('Gross profit per unit').closest('div')?.textContent).toContain('2');
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Target margin (%)' }), {
      target: { value: '40' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Use target' }));
    expect(price).toHaveProperty('value', '33.34');
    expect(screen.queryByText(/^Below the minimum price/)).toBeNull();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('scopes price history to the product or one variant', () => {
    renderProduct('/erp/catalog/products/p1?tab=pricing');
    const history = screen.getByRole('list', { name: 'Price changes, newest first' });
    const item = screen.getByRole('combobox', { name: 'Price history item' });
    fireEvent.change(item, { target: { value: 'v1' } });
    expect(history.textContent).toContain('Size change');
    expect(history.textContent).not.toContain('Spring revision');
    fireEvent.change(item, { target: { value: 'product' } });
    expect(history.textContent).toContain('Spring revision');
    expect(history.textContent).not.toContain('Size change');
    expect(screen.getByRole('button', { name: /Download changes/ })).toHaveProperty(
      'disabled',
      false,
    );
  });

  it('shows somebody held to some locations their own stock and no company totals', () => {
    answers['entity:Product:stats:p1'] = () => ({ stockQty: 3, branches_only: true });
    renderProduct();
    expect(screen.getByText('In your locations')).toBeTruthy();
    expect(screen.queryByText('Sold')).toBeNull();
    expect(screen.queryByText('Include this product')).toBeNull();
  });

  it('keeps the tab in the URL and sorts and opens variants', () => {
    renderProduct();
    fireEvent.click(
      within(screen.getByRole('group', { name: 'Product sections' })).getByRole('button', {
        name: /^Variants/,
      }),
    );
    expect(location()).toBe('/erp/catalog/products/p1?tab=variants');
    const table = screen.getByRole('table', { name: 'Variants' });
    fireEvent.click(within(table).getByRole('button', { name: /Price/ }));
    const first = () => table.querySelector('tbody tr')?.getAttribute('data-row-key');
    expect(first()).toBe('v2');
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(location()).toBe('/erp/catalog/variants?record=v2');
  });

  it('clears the in-stock filter from its no-matches state and totals each warehouse', () => {
    mocks.levels = [
      { id: 'l1', product_variant_id: 'v1', warehouse_id: 'w1', quantity_on_hand: 0 },
      { id: 'l2', product_variant_id: 'v2', warehouse_id: 'w1', quantity_on_hand: 0 },
    ];
    renderProduct('/erp/catalog/products/p1?tab=stock');
    const grid = () => screen.getByRole('table', { name: /On hand of each variant/ });
    expect(within(grid()).getByRole('rowheader', { name: 'Total' })).toBeTruthy();
    const inStockOnly = screen.getByRole('switch', { name: 'Only variants in stock' });
    fireEvent.click(inStockOnly);
    expect(screen.getByText('No variant is in stock')).toBeTruthy();
    expect(
      screen.getByText('Turn off “Only variants in stock” to see every variant.'),
    ).toBeTruthy();
    const showAll = screen.getByRole('button', { name: 'Show every variant' });
    showAll.focus();
    fireEvent.click(showAll);
    expect(grid()).toBeTruthy();
    expect(inStockOnly.getAttribute('aria-checked')).toBe('false');
    expect(document.activeElement).toBe(inStockOnly);
  });

  it('says what the low stock list says: which variant is low, where, and by which level', () => {
    mocks.levels = [
      { id: 'l1', product_variant_id: 'v1', warehouse_id: 'w1', quantity_on_hand: 3 },
      { id: 'l2', product_variant_id: 'v2', warehouse_id: 'w1', quantity_on_hand: 1 },
    ];
    mocks.lowStock = [
      {
        product_id: 'p1',
        variant_id: 'v1',
        variant_name: 'M',
        warehouse_id: 'w1',
        warehouse_name: 'Main',
        on_hand: 3,
        threshold: 5,
      },
    ];
    renderProduct('/erp/catalog/products/p1?tab=stock');
    expect(within(screen.getByRole('region', { name: 'Summary' })).getByText('Low')).toBeTruthy();
    expect(screen.getByText('Low stock: M in Main has 3, reorder at 5.')).toBeTruthy();
    const total = (variant: string) => {
      const row = screen.getByRole('rowheader', { name: variant }).closest('tr');
      return row?.querySelector('.design-chip')?.className;
    };
    expect(total('Linen shirt - M')).toContain('design-chip--warn');
    expect(total('Linen shirt - S')).toContain('design-chip--good');
    cleanup();

    mocks.lowStock = [];
    renderProduct('/erp/catalog/products/p1?tab=variants');
    expect(
      within(screen.getByRole('region', { name: 'Summary' })).getByText('In stock'),
    ).toBeTruthy();
    const table = screen.getByRole('table', { name: 'Variants' });
    expect(within(table).getByText('3').className).toContain('design-chip--good');
  });

  it('re-reads the open tab on Refresh, so its stock agrees with the figures above', () => {
    renderProduct('/erp/catalog/products/p1?tab=stock');
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(mocks.reloads.get('entity:Product:stats:p1')).toHaveBeenCalled();
    for (const prefix of [
      'entity:StockLevel:product:p1',
      'entity:StockLevel:low-stock:product:p1',
      'entity:StockMovement:product:p1:',
    ]) {
      expect(invalidateErpResources).toHaveBeenCalledWith(prefix);
    }
  });

  it('keeps the product on screen when a refresh fails, saying so without taking focus', () => {
    mocks.stale.add('entity:Product:detail:p1');
    renderProduct();
    expect(screen.getByRole('region', { name: 'Linen shirt' })).toBeTruthy();
    const note = screen
      .getAllByRole('status')
      .find((node) => node.textContent?.includes('Could not load the latest product details.'));
    expect(note).toBeTruthy();
    expect(document.activeElement).toBe(document.body);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reloads.get('entity:Product:detail:p1')).toHaveBeenCalled();
  });

  it('raises a figures failure with no figures to show, and keeps it quiet over stale ones', () => {
    const figuresNote = (role: 'alert' | 'status') =>
      screen
        .queryAllByRole(role)
        .find((node) => node.textContent?.includes("Could not load the product's figures."));
    mocks.failing.add('entity:Product:stats:p1');
    renderProduct();
    expect(figuresNote('alert')).toBeTruthy();
    expect(document.activeElement).toBe(figuresNote('alert'));
    cleanup();
    mocks.failing.clear();
    mocks.stale.add('entity:Product:stats:p1');
    renderProduct();
    expect(figuresNote('status')).toBeTruthy();
    expect(figuresNote('alert')).toBeUndefined();
    expect(document.activeElement).toBe(document.body);
  });

  it('hides movements from a role that may see stock but not stock movements', () => {
    renderProduct();
    const sections = () => screen.getByRole('group', { name: 'Product sections' });
    expect(within(sections()).getByRole('button', { name: /^Movements/ })).toBeTruthy();
    expect(screen.getByRole('figure', { name: /over the last 30 days/ })).toBeTruthy();
    cleanup();

    mocks.denied.add('stockmovement:view');
    renderProduct('/erp/catalog/products/p1?tab=movements');
    expect(within(sections()).queryByRole('button', { name: /^Movements/ })).toBeNull();
    expect(within(sections()).getByRole('button', { name: /^Stock/ })).toBeTruthy();
    expect(screen.queryByRole('figure', { name: /over the last 30 days/ })).toBeNull();
    expect(screen.queryByText('Last 30 days')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Every movement' })).toBeNull();
    expect(screen.getByRole('list', { name: 'Edits, newest first' })).toBeTruthy();
  });

  it('rolls an edit back after asking, then re-reads the product and its history', async () => {
    mocks.call.mockResolvedValue({ id: 'h2' });
    renderProduct();
    fireEvent.click(screen.getByRole('button', { name: 'Roll back to before this change' }));
    expect(screen.getByText('Roll back this change?')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Roll back' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('productEditHistory', {
        action: 'rollback',
        history_id: 'h1',
      }),
    );
    await waitFor(() =>
      expect(invalidateErpResources).toHaveBeenCalledWith('entity:Product:history:p1'),
    );
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:Product:detail:p1');
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:Product:packs:p1');
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:Product:grid:');
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:Product:count:');
  });

  it('offers no rollback of a rollback, nor to a role that may not edit products', () => {
    mocks.history = mocks.history.map((h) => ({ ...h, rollback: true }));
    renderProduct();
    expect(screen.getByText('Rolled back')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Roll back to before this change' })).toBeNull();
    cleanup();

    mocks.history = mocks.history.map((h) => ({ ...h, rollback: false }));
    mocks.denied.add('product:edit');
    renderProduct();
    expect(screen.queryByRole('button', { name: 'Roll back to before this change' })).toBeNull();
  });

  it('lists only variants priced their own way, an imported one without a mode at the product price', () => {
    mocks.variants = [
      ...VARIANTS,
      { id: 'v3', name: 'Linen shirt - L', sku: 'LS-1-L', pricing_mode: '', price: 0 },
      { id: 'v4', name: 'Linen shirt - XL', sku: 'LS-1-XL', pricing_mode: 'fixed', price: 0 },
    ];
    renderProduct('/erp/catalog/products/p1?tab=pricing');
    const list = screen.getByRole('list', { name: 'Variant prices' });
    expect(list.textContent).toContain('Linen shirt - M');
    expect(list.textContent).not.toContain('Linen shirt - L');
    expect(list.textContent).toContain("No own price set, so the product's price");
  });

  it('says how the product is taxed: by the company, at its own rate, or not at all', () => {
    const taxed = (tax: Record<string, unknown>) => {
      mocks.tax = tax;
      renderProduct('/erp/catalog/products/p1?tab=pricing');
      const text = screen.getByText('Selling price').closest('dl')?.textContent ?? '';
      cleanup();
      return text.slice(text.indexOf('Tax category'));
    };
    expect(taxed({})).toBe('Tax category—Tax rateThe company’s tax rates');
    expect(taxed({ tax_category: 'Food', tax_rate: 0 })).toBe('Tax categoryFoodTax rate0%');
    expect(taxed({ tax_rate: 5.5 })).toBe('Tax category—Tax rate5.5%');
    expect(taxed({ tax_category: 'Exempt', tax_rate: 5 })).toBe('Tax categoryExempt (no tax)');
  });

  it('offers a retry when the product does not load', () => {
    mocks.failing.add('entity:Product:detail:p1');
    renderProduct();
    expect(screen.getByRole('alert').textContent).toContain('Could not load this product.');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reloads.get('entity:Product:detail:p1')).toHaveBeenCalled();
  });
});
