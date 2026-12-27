// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeAll, describe, expect, it, vi, beforeEach } from 'vitest';
import { usePageShortcuts } from '@erp/components/pageKeys';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { detectShortcutPlatform } from '../components/editor/editorChrome';
import { emptyDoc, sampleProducts } from '../store/defaults';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { bootStudio } from '../frame/studioSession';
import { useProjectStore } from '../store/projectStore';
import DashboardPage from './DashboardPage';
import EditorPage from './EditorPage';
import ExportPage from './ExportPage';
import LabelsPage from './LabelsPage';
import ProductsPage from './ProductsPage';
import TemplatesPage from './TemplatesPage';

const catalog = vi.hoisted(() => ({
  products: [
    {
      id: 'p1',
      name: 'Full cream milk',
      sku: 'MLK-1',
      barcode: '6281007012345',
      price: 24.5,
      product_type: 'standard',
      category_id: 'c1',
    },
    { id: 'p2', name: 'Oxford shirt', sku: 'SHIRT', price: 300, product_type: 'variant' },
  ],
  variants: [
    { id: 'v1', product_id: 'p2', name: 'S', pricing_mode: 'same', is_active: true },
    { id: 'v2', product_id: 'p2', name: 'XL', pricing_mode: 'extra', price_extra: 50 },
  ],
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(async (entity: string) => {
    const items = entity === 'Product' ? catalog.products : catalog.variants;
    return { items, total: items.length, page: 1, size: 50, hasMore: false };
  }),
  fetchEntitiesById: vi.fn(async (entity: string) =>
    entity === 'Category' ? [{ id: 'c1', name: 'Dairy' }] : [],
  ),
  callErpFunction: vi.fn(
    async (name: string, payload: { items: Array<{ product_id: string; variant_id: string }> }) =>
      name === 'resolveBulkPrices'
        ? {
            items: payload.items.map((item) => ({
              final_price:
                item.product_id === 'p1' ? '22.75' : item.variant_id === 'v2' ? '350' : '300',
            })),
          }
        : null,
  ),
}));

beforeAll(() => {
  window.matchMedia ??= ((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  })) as typeof window.matchMedia;
});

beforeEach(() => window.localStorage.clear());
afterEach(cleanup);

function LocationProbe() {
  return <span data-testid="location">{useLocation().search}</span>;
}

const locationSearch = () => screen.getByTestId('location').textContent;

function addDesign() {
  // The first page of a visit loads the saved project; it must not replace this design.
  bootStudio(currentAppRuntime());
  useProjectStore.getState().addLabel({
    name: 'Test label',
    templateId: 'tpl:blue',
    size: { widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  });
}

function open(url: string) {
  return render(
    <MemoryRouter initialEntries={[url]}>
      <LocationProbe />
      <Routes>
        <Route path="/erp/price-tags" element={<DashboardPage />} />
        <Route path="/erp/price-tags/editor" element={<EditorPage />} />
        <Route path="/erp/price-tags/templates" element={<TemplatesPage />} />
        <Route path="/erp/price-tags/labels" element={<LabelsPage />} />
        <Route path="/erp/price-tags/products" element={<ProductsPage />} />
        <Route path="/erp/price-tags/export" element={<ExportPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('PriceTag Studio pages render without a backend', () => {
  it('dashboard', () => {
    open('/erp/price-tags');
    expect(screen.getByRole('heading', { level: 1, name: 'PriceTag Studio' })).toBeTruthy();
    expect(document.querySelector('.erp-price-tags .dash')).not.toBeNull();
    expect(screen.getAllByText('New design').length).toBeGreaterThan(0);
  });

  it('dashboard blocks can be hidden and shown again', () => {
    open('/erp/price-tags');
    const blocks = within(screen.getByRole('group', { name: 'Show on the dashboard' }));
    const news = () => screen.queryByRole('heading', { level: 2, name: 'What’s new' });
    expect(news()).not.toBeNull();
    try {
      expect(
        blocks.getByRole('switch', { name: 'What’s new', description: 'Recent studio updates' }),
      ).toBeTruthy();
      fireEvent.click(blocks.getByRole('switch', { name: /What’s new/ }));
      expect(news()).toBeNull();
      expect(blocks.getByRole('switch', { name: /What’s new/ })).toHaveProperty('checked', false);
      fireEvent.click(blocks.getByRole('switch', { name: /What’s new/ }));
      expect(news()).not.toBeNull();
    } finally {
      act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
    }
  });

  it('templates and labels galleries', () => {
    open('/erp/price-tags/templates');
    expect(screen.getByText('Start with a retail-ready design')).toBeTruthy();
    cleanup();
    open('/erp/price-tags/labels');
    expect(screen.getByText('Print-ready labels for roll and thermal printers')).toBeTruthy();
  });

  it('studio canvas', () => {
    addDesign();
    open('/erp/price-tags/editor');
    expect(screen.getByRole('heading', { level: 1, name: 'Studio' })).toBeTruthy();
    expect(document.querySelector('.erp-price-tags .editor .toolbar')).not.toBeNull();
  });

  it('leaves no live status in the test probe, so a page status is the only one', () => {
    open('/erp/price-tags/products');
    expect(screen.getByTestId('location').closest('[role="status"], output')).toBeNull();
  });

  it('follows the ERP page-descriptions option in the studio heroes', () => {
    open('/erp/price-tags/templates');
    const root = () => document.querySelector('.erp-price-tags.pt-root');
    expect(root()?.hasAttribute('data-ledes')).toBe(false);
    try {
      act(() => updateErpPrefs((prefs) => ({ ...prefs, showLedes: false })));
      expect(root()?.getAttribute('data-ledes')).toBe('hidden');
    } finally {
      act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
    }
    expect(root()?.hasAttribute('data-ledes')).toBe(false);
  });

  it('centers the scrolling screens, not the canvases, at the ERP centered width', () => {
    const root = () => document.querySelector('.erp-price-tags.pt-root');
    try {
      act(() => updateErpPrefs((prefs) => ({ ...prefs, contentWidth: 'contained' })));
      open('/erp/price-tags/labels');
      expect(root()?.getAttribute('data-width')).toBe('contained');
      cleanup();
      open('/erp/price-tags/export');
      expect(root()?.hasAttribute('data-width')).toBe(false);
    } finally {
      act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
    }
  });

  it('products: "/" jumps to the product search', () => {
    useProjectStore.getState().upsertProducts(sampleProducts());
    open('/erp/price-tags/products');
    const search = screen.getByRole('searchbox', { name: 'Search products' });
    expect(search.getAttribute('aria-keyshortcuts')).toBe('/');
    fireEvent.keyDown(document.body, { key: '/' });
    expect(document.activeElement).toBe(search);
  });

  it('print and export', () => {
    open('/erp/price-tags/export');
    expect(screen.getByRole('heading', { level: 1, name: 'Print & export' })).toBeTruthy();
    expect(screen.getByRole('button', { name: /Export…/ })).toBeTruthy();
    expect(document.querySelector('.erp-price-tags .sheet-preview')).not.toBeNull();
  });
});

describe('Products page', () => {
  it('keeps the product search in the URL once typing rests', async () => {
    useProjectStore.getState().upsertProducts(sampleProducts());
    open('/erp/price-tags/products?q=zzz-nothing');
    const search = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Search products' });
    expect(search.value).toBe('zzz-nothing');
    expect(screen.getByText('No matches for “zzz-nothing”')).toBeTruthy();
    fireEvent.change(search, { target: { value: 'milk' } });
    expect(search.value).toBe('milk');
    await waitFor(() => expect(locationSearch()).toBe('?q=milk'));
    fireEvent.change(search, { target: { value: '' } });
    expect(locationSearch()).toBe('');
  });

  it('lists "n" as Add product for the shortcuts sheet', () => {
    let listed: readonly { key: string; label: string }[] = [];
    function ShortcutsProbe() {
      listed = usePageShortcuts();
      return null;
    }
    open('/erp/price-tags/products');
    render(<ShortcutsProbe />);
    expect(listed).toContainEqual({ key: 'n', label: 'Add product' });
  });

  it('leaves the inline barcode field on the full keyboard, for Code 128 letters', () => {
    open('/erp/price-tags/products');
    fireEvent.keyDown(document.body, { key: 'n' });
    const barcode = screen.getByRole('textbox', { name: 'Barcode' });
    expect(barcode.closest('.product-form')).not.toBeNull();
    expect(barcode.getAttribute('inputmode')).toBeNull();
  });

  it('"n" adds a product and puts the cursor in its name', () => {
    open('/erp/price-tags/products');
    const before = useProjectStore.getState().productOrder.length;
    expect(
      screen.getByRole('button', { name: 'Add product' }).getAttribute('aria-keyshortcuts'),
    ).toBeTruthy();
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(useProjectStore.getState().productOrder.length).toBe(before + 1);
    expect((document.activeElement as HTMLInputElement | null)?.value).toBe('New product');
  });

  it('"n" in the card view opens the new product in the edit dialog', () => {
    window.localStorage.setItem('lb.erp.price-tags.product-view-mode:v1', 'grid');
    try {
      useProjectStore.getState().upsertProducts(sampleProducts());
      open('/erp/price-tags/products');
      const before = useProjectStore.getState().productOrder.length;
      fireEvent.keyDown(document.body, { key: 'n' });
      expect(useProjectStore.getState().productOrder.length).toBe(before + 1);
      expect(screen.getByRole('dialog', { name: 'New product' })).toBeTruthy();
    } finally {
      window.localStorage.removeItem('lb.erp.price-tags.product-view-mode:v1');
    }
  });

  it('hands focus to the next product after a delete from the selection bar', async () => {
    useProjectStore.getState().upsertProducts(sampleProducts());
    open('/erp/price-tags/products');
    const before = useProjectStore.getState().productOrder.length;
    fireEvent.click(screen.getAllByRole('checkbox', { name: /^Select (?!all)/ })[0]!);
    fireEvent.click(screen.getByRole('button', { name: 'Delete 1 selected product' }));
    await act(() => new Promise((resolve) => window.setTimeout(resolve, 50)));
    expect(useProjectStore.getState().productOrder.length).toBe(before - 1);
    expect(document.activeElement).not.toBe(document.body);
    expect(document.activeElement?.closest('.products-panel__rows')).not.toBeNull();
  });

  it('hands focus to "Select all" when the selection bar is cleared', () => {
    useProjectStore.getState().upsertProducts(sampleProducts());
    open('/erp/price-tags/products');
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select all shown products' }));
    fireEvent.click(screen.getByRole('button', { name: 'Clear selection' }));
    expect(screen.queryByRole('button', { name: 'Clear selection' })).toBeNull();
    expect(document.activeElement).toBe(
      screen.getByRole('checkbox', { name: 'Select all shown products' }),
    );
  });
});

describe('Studio page', () => {
  it('claims "?" for its own shortcuts, so the ERP sheet stays shut', async () => {
    let listed: readonly { key: string; label: string }[] = [];
    function ShortcutsProbe() {
      listed = usePageShortcuts();
      return null;
    }
    addDesign();
    open('/erp/price-tags/editor');
    render(<ShortcutsProbe />);
    expect(listed).toContainEqual({ key: '?', label: 'Studio shortcuts' });
    const unclaimed = fireEvent.keyDown(document.body, { key: '?', shiftKey: true });
    expect(unclaimed).toBe(false);
    expect(await screen.findByRole('dialog', { name: 'Keyboard shortcuts' })).toBeTruthy();
    fireEvent.keyDown(document.body, { key: '?', shiftKey: true });
    expect(screen.queryByRole('dialog', { name: 'Keyboard shortcuts' })).toBeNull();
  });

  it('leaves "?" to the field being typed in', () => {
    addDesign();
    open('/erp/price-tags/editor');
    const field = document.createElement('input');
    document.body.append(field);
    try {
      expect(fireEvent.keyDown(field, { key: '?', shiftKey: true })).toBe(true);
      expect(screen.queryByRole('dialog', { name: 'Keyboard shortcuts' })).toBeNull();
    } finally {
      field.remove();
    }
  });
});

describe('Print & export page', () => {
  it('opens a label gallery from the empty sheet without exporting a blank job', () => {
    useProjectStore.getState().loadDoc(emptyDoc('Print setup'));
    open('/erp/price-tags/export');
    const starts = within(screen.getByRole('navigation', { name: 'Start a print job' }));
    expect(screen.getByRole('button', { name: /Export…/ }).hasAttribute('disabled')).toBe(true);
    expect(starts.getByRole('link', { name: 'Browse templates' }).getAttribute('href')).toContain(
      '/price-tags/templates',
    );
    expect(starts.getByRole('link', { name: 'Manage products' }).getAttribute('href')).toContain(
      '/price-tags/products',
    );
    fireEvent.click(starts.getByRole('link', { name: 'Browse label sizes' }));
    expect(screen.getByText('Print-ready labels for roll and thermal printers')).toBeTruthy();
  });

  it('opens Print for the print shortcut instead of printing the preview', async () => {
    addDesign();
    open('/erp/price-tags/export');
    const mac = detectShortcutPlatform() === 'mac';
    const printed = fireEvent.keyDown(document.body, {
      key: 'p',
      code: 'KeyP',
      metaKey: mac,
      ctrlKey: !mac,
    });
    expect(printed).toBe(false);
    expect(await screen.findByRole('dialog', { name: 'Export' })).toBeTruthy();
  });

  it('holds the print shortcut back while the Export dialog is open', async () => {
    addDesign();
    open('/erp/price-tags/export');
    fireEvent.click(screen.getByRole('button', { name: /Export…/ }));
    const dialog = await screen.findByRole('dialog', { name: 'Export' });
    const mac = detectShortcutPlatform() === 'mac';
    const printed = fireEvent.keyDown(dialog, {
      key: 'p',
      code: 'KeyP',
      metaKey: mac,
      ctrlKey: !mac,
    });
    expect(printed).toBe(false);
    expect(screen.getAllByRole('dialog', { name: 'Export' })).toHaveLength(1);
  });
});

describe('Import from Catalog', () => {
  it('pulls the picked Catalog products and the prices the till charges into the project', async () => {
    open('/erp/price-tags/products');
    const before = Object.keys(useProjectStore.getState().products).length;
    fireEvent.click(screen.getAllByRole('button', { name: 'Import from Catalog' })[0]!);
    const dialog = await screen.findByRole('dialog', { name: 'Import from Catalog' });
    expect(await within(dialog).findByText('Full cream milk')).toBeTruthy();
    fireEvent.click(within(dialog).getByRole('checkbox', { name: 'Pick this page' }));
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Import 2 picked' }));
    });
    const { products, settings } = useProjectStore.getState();
    expect(Object.keys(products).length).toBe(before + 3);
    const factor = settings.currency === 'KWD' || settings.currency === 'BHD' ? 1000 : 100;
    expect(products['erp-p1']).toMatchObject({
      name: 'Full cream milk',
      sku: 'MLK-1',
      category: 'Dairy',
      price: 22.75 * factor,
    });
    expect(products['erp-variant-v2']).toMatchObject({
      name: 'Oxford shirt — XL',
      price: 350 * factor,
    });
    expect(screen.queryByRole('dialog', { name: 'Import from Catalog' })).toBeNull();
    expect(screen.getByText(/Imported 3 products from the Catalog\./)).toBeTruthy();
  });

  it('skips a picked product the till does not sell and says so', async () => {
    catalog.products.push({
      ...catalog.products[0]!,
      id: 'p3',
      name: 'Retired kettle',
      is_active: false,
    } as (typeof catalog.products)[number]);
    try {
      open('/erp/price-tags/products');
      fireEvent.click(screen.getAllByRole('button', { name: 'Import from Catalog' })[0]!);
      const dialog = await screen.findByRole('dialog', { name: 'Import from Catalog' });
      fireEvent.change(within(dialog).getByRole('searchbox', { name: 'Search the Catalog' }), {
        target: { value: 'kettle' },
      });
      expect(await within(dialog).findByText('Retired kettle')).toBeTruthy();
      expect(within(dialog).getByText('Not sold at the till')).toBeTruthy();
      fireEvent.click(within(dialog).getByRole('checkbox', { name: 'Pick Retired kettle' }));
      await act(async () => {
        fireEvent.click(within(dialog).getByRole('button', { name: 'Import 1 picked' }));
      });
      expect(within(dialog).getByRole('alert').textContent).toMatch(
        /^Nothing to import\. Skipped 1 product the till does not sell/,
      );
      expect(useProjectStore.getState().products['erp-p3']).toBeUndefined();
    } finally {
      catalog.products.pop();
    }
  });
});
