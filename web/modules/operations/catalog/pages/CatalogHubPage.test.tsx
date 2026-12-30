/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => ({
  failing: new Set<string>(),
  stale: new Set<string>(),
  denied: new Set<string>(),
  refused: new Set<string>(),
  keys: new Set<string>(),
  reloads: new Map<string, () => void>(),
  stockCovered: null as string[] | null,
  noProducts: false,
  lowStock: { count: 0 } as { count: number; items?: Record<string, unknown>[] },
  /** Products ever added, archived ones too; null while the answer is on its way. */
  everAdded: 0 as number | null,
}));

const PRODUCTS = [
  {
    id: 'p1',
    name: 'Linen shirt',
    sku: 'LS-1',
    price: 40,
    is_active: true,
    category_id: 'c1',
    reorder_level: 7,
  },
  { id: 'p2', name: 'Wool scarf', sku: 'WS-2', price: 25, is_active: false },
];

const answers: Record<string, (key: string) => unknown> = {
  'entity:Product:count:all': () => 2,
  'entity:Product:count:active': () => 1,
  'entity:Category:count': () => 1,
  'entity:StockLevel:low-stock:catalog': () => mocks.lowStock,
  'entity:Category:catalog-filter': () => ({ items: [{ id: 'c1', name: 'Shirts' }], total: 1 }),
  'entity:Product:grid:': (key) =>
    mocks.noProducts || key.startsWith('entity:Product:grid:zzz:')
      ? { items: [], total: 0 }
      : { items: PRODUCTS, total: 2 },
  'entity:Product:catalog-hub:ever': () =>
    mocks.everAdded === null ? undefined : { items: [], total: mocks.everAdded },
  'entity:StockLevel:grid:': () => ({
    items: [{ product_id: 'p1', quantity_on_hand: 7 }],
    complete: mocks.stockCovered === null,
    covered: new Set(mocks.stockCovered ?? ['p1', 'p2']),
  }),
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key) mocks.keys.add(key);
    const name = Object.keys(answers).find((prefix) => key?.startsWith(prefix));
    const refused = name !== undefined && mocks.refused.has(name);
    const failed = name !== undefined && mocks.failing.has(name);
    const stale = name !== undefined && mocks.stale.has(name);
    const reload = vi.fn();
    if (name) mocks.reloads.set(name, reload);
    return {
      data: name && key && !failed ? answers[name]?.(key) : undefined,
      error: refused ? 'Forbidden' : failed || stale ? 'Offline' : null,
      errorStatus: refused ? 403 : null,
      loading: false,
      reload,
      updatedAt: name && !failed ? Date.now() : null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn(), callErpFunction: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCurrency: () => 'USD',
  useErpBootstrap: () => ({ data: { enabledModules: new Set<string>() } }),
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

import CatalogHubPage from './CatalogHubPage';

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderHub(entry = '/erp/catalog') {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <CatalogHubPage />
      <Where />
    </MemoryRouter>,
  );
}

const location = () => screen.getByRole('status', { name: 'Location' }).textContent;

afterEach(() => {
  cleanup();
  mocks.failing.clear();
  mocks.stale.clear();
  mocks.denied.clear();
  mocks.refused.clear();
  mocks.keys.clear();
  mocks.reloads.clear();
  mocks.stockCovered = null;
  mocks.noProducts = false;
  mocks.lowStock = { count: 0 };
  mocks.everAdded = 0;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('CatalogHubPage', () => {
  it('filters by till availability or inventory tracking and resets pagination', () => {
    mocks.noProducts = true;
    renderHub('/erp/catalog?page=2&status=active');
    const picker = screen.getByRole('combobox', { name: 'Product availability' });
    fireEvent.change(picker, { target: { value: 'pos' } });
    expect(location()).toBe('/erp/catalog?status=active&availability=pos');
    expect([...mocks.keys].some((key) => key.includes('"available_in_pos":true'))).toBe(true);
    fireEvent.change(picker, { target: { value: 'tracked' } });
    expect([...mocks.keys].some((key) => key.includes('"track_inventory":true'))).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(location()).toBe('/erp/catalog');
  });

  it('opens category and low-stock lists and toggles active products from the summary', () => {
    renderHub();
    const summary = within(screen.getByRole('region', { name: 'Catalog summary' }));
    expect(summary.getByRole('link', { name: /Categories/ }).getAttribute('href')).toBe(
      '/erp/catalog/categories',
    );
    expect(summary.getByRole('link', { name: /Low or out/ }).getAttribute('href')).toBe(
      '/erp/inventory/low-stock',
    );
    const active = summary.getByRole('button', { name: /Active/ });
    fireEvent.click(active);
    expect(location()).toBe('/erp/catalog?status=active');
    fireEvent.click(active);
    expect(location()).toBe('/erp/catalog');
    fireEvent.click(screen.getByRole('button', { name: /Refresh/ }));
    expect(mocks.reloads.get('entity:Category:catalog-filter')).toHaveBeenCalled();
  });

  it('hides category and stock reads and controls when the permissions are missing', () => {
    mocks.denied.add('stocklevel:view');
    mocks.denied.add('category:view');
    renderHub('/erp/catalog?category=c1&availability=tracked');
    expect(
      [...mocks.keys].some((key) => /Category|StockLevel|category_id|track_inventory/.test(key)),
    ).toBe(false);
    expect(screen.queryByRole('link', { name: /Categories|Low or out/ })).toBeNull();
    expect(screen.queryByRole('option', { name: 'Inventory tracking on' })).toBeNull();
  });

  it('keeps failed stock counts unknown and suppresses bulk edits on a stale product page', () => {
    mocks.stale.add('entity:StockLevel:low-stock:catalog');
    mocks.stale.add('entity:StockLevel:grid:');
    mocks.stale.add('entity:Product:grid:');
    renderHub();
    expect(screen.queryByText('Healthy')).toBeNull();
    expect(screen.getByText('Unavailable')).toBeTruthy();
    expect(screen.queryByText('Out of stock')).toBeNull();
    expect(screen.getByRole('button', { name: /Bulk edit/ }).hasAttribute('disabled')).toBe(true);
  });

  it('discards refused product snapshots and their bulk actions', () => {
    mocks.refused.add('entity:Product:grid:');
    renderHub();
    expect(screen.queryByRole('link', { name: 'Linen shirt' })).toBeNull();
    expect(screen.queryByRole('button', { name: /Bulk edit/ })).toBeNull();
    expect(screen.getByText('Could not load products.')).toBeTruthy();
  });

  it('shows the products as cards, how many, and when they were read', () => {
    renderHub();
    const cards = screen.getByRole('list', { name: 'Products' });
    expect(cards.querySelectorAll('li')).toHaveLength(2);
    expect(screen.getByRole('link', { name: 'Wool scarf (inactive)' })).toBeTruthy();
    expect(screen.getByText('2 products')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('says a product with no stock rows is out of stock only when every row was read', () => {
    renderHub();
    expect(screen.getByRole('link', { name: 'Linen shirt' }).textContent).toContain('7');
    expect(screen.getByRole('link', { name: 'Wool scarf (inactive)' }).textContent).toContain(
      'Out of stock',
    );
    cleanup();

    mocks.stockCovered = ['p1'];
    renderHub();
    expect(screen.getByRole('link', { name: 'Linen shirt' }).textContent).toContain('7');
    const scarf = screen.getByRole('link', { name: 'Wool scarf (inactive)' });
    expect(scarf.textContent).not.toContain('Out of stock');
    expect(scarf.textContent).toContain('Stock not counted here');
  });

  it('calls a product low when the low stock list has it, by its own level only when it cannot tell', () => {
    const chip = () => {
      renderHub();
      const text = within(screen.getByRole('link', { name: 'Linen shirt' })).getByText('7');
      const seen = [
        text.className.match(/design-chip--(good|warn)/)?.[1],
        text.parentElement?.title,
      ];
      cleanup();
      return seen;
    };
    expect(chip()).toEqual(['warn', '']);
    mocks.lowStock = { count: 0, items: [] };
    expect(chip()).toEqual(['good', '']);
    mocks.lowStock = { count: 501, items: [{ product_id: 'p9', on_hand: 0, threshold: 1 }] };
    expect(chip()).toEqual(['warn', '']);
    mocks.lowStock = {
      count: 1,
      items: [
        { product_id: 'p1', variant_name: 'M', warehouse_name: 'Main', on_hand: 3, threshold: 5 },
      ],
    };
    expect(chip()).toEqual(['warn', 'M in Main has 3, reorder at 5']);
  });

  it('creates a product from the primary action or the n key', () => {
    renderHub();
    const create = screen.getByRole('link', { name: 'New product' });
    expect(create.getAttribute('href')).toBe('/erp/catalog/products?new=1');
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(location()).toBe('/erp/catalog/products?new=1');
  });

  it('offers a first product only when none was ever added', () => {
    mocks.noProducts = true;
    mocks.everAdded = null;
    renderHub();
    expect(screen.queryByText('Add your first product')).toBeNull();
    expect(screen.queryByText('All products are archived')).toBeNull();
    cleanup();

    mocks.everAdded = 0;
    renderHub();
    expect(screen.getByText('Add your first product')).toBeTruthy();
  });

  it('says every product is archived and opens the list that shows them', () => {
    mocks.noProducts = true;
    mocks.everAdded = 3;
    renderHub();
    expect(screen.getByRole('heading', { name: 'All products are archived' })).toBeTruthy();
    expect(screen.queryByText('Add your first product')).toBeNull();
    expect(screen.getByRole('link', { name: 'Show archived' }).getAttribute('href')).toBe(
      '/erp/catalog/products?archived=1',
    );
  });

  it('says no product matches the filters and clears them, keeping the sort', () => {
    renderHub('/erp/catalog?q=zzz&status=active&sort=-created_at');
    expect(screen.getByText('No matches for “zzz”')).toBeTruthy();
    expect(screen.queryByText('Add your first product')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(location()).toBe('/erp/catalog?sort=-created_at');
  });

  it('keeps a filter picked while the search waits to apply, and starts again at page one', async () => {
    renderHub('/erp/catalog?page=2');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search products' }), {
      target: { value: 'shirt' },
    });
    expect(location()).toBe('/erp/catalog');
    fireEvent.click(
      within(screen.getByRole('group', { name: 'Status' })).getByRole('button', {
        name: 'Active',
      }),
    );
    await waitFor(() => expect(location()).toBe('/erp/catalog?status=active&q=shirt'));
    expect(
      (screen.getByRole('searchbox', { name: 'Search products' }) as HTMLInputElement).value,
    ).toBe('shirt');
  });

  it('leaves a page past the last one (emptied by a bulk update) for the last page', async () => {
    renderHub('/erp/catalog?status=active&page=3');
    await waitFor(() => expect(location()).toBe('/erp/catalog?status=active'));
    expect(screen.getByText('Linen shirt')).toBeTruthy();
  });

  it('keeps the products on screen when a refresh fails, saying so without taking focus', () => {
    mocks.stale.add('entity:Product:grid:');
    renderHub();
    expect(screen.getByRole('list', { name: 'Products' })).toBeTruthy();
    const note = screen
      .getAllByRole('status')
      .find((node) => node.textContent?.includes('Could not load the latest products.'));
    expect(note).toBeTruthy();
    expect(screen.queryByText('Could not load products.')).toBeNull();
    expect(document.activeElement).toBe(document.body);
  });

  it('opens a product from the list with the keyboard cursor', () => {
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    fireEvent.keyDown(document.body, { key: 'j' });
    const table = screen.getByRole('table', { name: 'Products' });
    expect(table.querySelector('tr[data-active="true"]')?.getAttribute('data-row-key')).toBe('p1');
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(location()).toBe('/erp/catalog/products/p1');
  });

  it('offers a retry when the products do not load', () => {
    mocks.failing.add('entity:Product:grid:');
    renderHub();
    const alert = screen
      .getAllByRole('alert')
      .find((node) => node.textContent?.includes('Could not load products.'));
    expect(alert).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reloads.get('entity:Product:grid:')).toHaveBeenCalled();
  });
});
