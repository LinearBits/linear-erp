/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import PriceListItemsPage from './PriceListItemsPage';

const mocks = vi.hoisted(() => ({
  getEntity: vi.fn<(entity: string, id: string) => Promise<Record<string, unknown>>>(),
  updateEntity: vi.fn(async () => ({})),
  reload: vi.fn(),
  list: {
    data: undefined as Record<string, unknown> | undefined,
    error: null as string | null,
  },
}));

const record = {
  id: 'pl-1',
  name: 'Wholesale',
  currency: 'USD',
  updated_at: '2026-12-01T09:00:00Z',
  items: [{ product_id: 'p1', product_name: 'Shirt', sku: 'SH', price: 10 }],
};

vi.mock('@erp-platform/api/client', () => ({
  fetchEntitiesById: vi.fn(async () => []),
  getEntity: mocks.getEntity,
  updateEntity: mocks.updateEntity,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    key?.startsWith('entity:PriceList:')
      ? { ...mocks.list, loading: false, reload: mocks.reload }
      : {
          data:
            key === 'entity:ProductVariant:v1'
              ? { id: 'v1', product_id: 'p1', name: 'Blue', sku: 'BL' }
              : undefined,
          error: null,
          loading: false,
          reload: vi.fn(),
        },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ entity, onChange }: { entity: string; onChange: (id: string) => void }) =>
    entity === 'ProductVariant' ? (
      <button tabIndex={0} type="button" onClick={() => onChange('v1')}>
        Pick variant
      </button>
    ) : (
      <button tabIndex={0} type="button" onClick={() => onChange('p2')}>
        Pick a product
      </button>
    ),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      <header>{actions}</header>
      {children}
    </main>
  ),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

function Location() {
  const { pathname, search } = useLocation();
  return <output data-testid="location">{`${pathname}${search}`}</output>;
}

function renderPage(entry = '/erp/sales/price-list?id=pl-1') {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <PriceListItemsPage />
      <Location />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  mocks.list.data = record;
  mocks.list.error = null;
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('PriceListItemsPage', () => {
  it('copies prices to a variant and saves the variant separately from its product', async () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Add variant price' }));
    fireEvent.click(screen.getByRole('button', { name: 'Pick variant' }));
    fireEvent.click(screen.getByRole('button', { name: 'Copy prices to variant' }));
    expect(screen.getByText('Shirt · Blue')).toBeTruthy();
    fireEvent.change(screen.getAllByLabelText('List price')[1]!, { target: { value: '9' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save prices' }));
    await waitFor(() =>
      expect(mocks.updateEntity).toHaveBeenCalledWith(
        'PriceList',
        'pl-1',
        {
          items: [
            expect.objectContaining({ product_id: 'p1', price: 10 }),
            expect.objectContaining({ product_id: 'p1', variant_id: 'v1', price: 9 }),
          ],
        },
        record.updated_at,
      ),
    );
  });

  it('previews draft quantity breaks and restores a removed row with its edits', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Add a quantity break to Shirt' }));
    fireEvent.change(screen.getByLabelText('Price'), { target: { value: '8' } });
    fireEvent.change(screen.getByLabelText('Preview quantity'), { target: { value: '10' } });
    expect(screen.getByText(/At 10 · .*8.00 per unit/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Remove Shirt' }));
    fireEvent.click(screen.getByRole('button', { name: 'Undo remove' }));
    expect(screen.getByText(/At 10 · .*8.00 per unit/)).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByLabelText('List price'));
  });

  it('saves against the version originally edited after a refresh', async () => {
    const page = () => (
      <MemoryRouter initialEntries={['/erp/sales/price-list?id=pl-1']}>
        <PriceListItemsPage />
      </MemoryRouter>
    );
    const { rerender } = render(page());
    fireEvent.change(screen.getByLabelText('List price'), { target: { value: '12' } });
    mocks.list.data = { ...record, updated_at: '2026-12-01T10:00:00Z', items: [] };
    rerender(page());
    fireEvent.click(screen.getByRole('button', { name: 'Save prices' }));
    await waitFor(() =>
      expect(mocks.updateEntity).toHaveBeenCalledWith(
        'PriceList',
        'pl-1',
        expect.objectContaining({ items: [expect.objectContaining({ price: 12 })] }),
        record.updated_at,
      ),
    );
  });

  it('shows the page-level failure card when the list does not load', () => {
    mocks.list.data = undefined;
    mocks.list.error = 'Network down';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load this price list.');
    expect(alert.textContent).toContain('Network down');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalledOnce();
  });

  it('waits for the pending product before saving edited prices', async () => {
    let resolveProduct: (product: Record<string, unknown>) => void = () => {};
    mocks.getEntity.mockImplementation(() => new Promise((resolve) => (resolveProduct = resolve)));
    renderPage();
    const price = screen.getByLabelText<HTMLInputElement>('List price');
    fireEvent.change(price, { target: { value: '12' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add a product' }));
    const save = screen.getByRole<HTMLButtonElement>('button', { name: 'Save prices' });
    expect(save.disabled).toBe(true);
    fireEvent.submit(price.form!);
    expect(mocks.updateEntity).not.toHaveBeenCalled();
    await act(async () => resolveProduct({ id: 'p2', name: 'Hat', price: 5 }));
    fireEvent.click(save);
    await waitFor(() =>
      expect(mocks.updateEntity).toHaveBeenCalledWith(
        'PriceList',
        'pl-1',
        {
          items: [
            expect.objectContaining({ product_id: 'p1', price: 12 }),
            expect.objectContaining({ product_id: 'p2', price: 5 }),
          ],
        },
        record.updated_at,
      ),
    );
  });

  it('keeps price edits made while an added product is still loading', async () => {
    let resolveProduct: (product: Record<string, unknown>) => void = () => {};
    mocks.getEntity.mockImplementation(() => new Promise((resolve) => (resolveProduct = resolve)));
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Add a product' }));
    fireEvent.change(screen.getByLabelText('List price'), { target: { value: '15' } });
    await act(async () => resolveProduct({ id: 'p2', name: 'Hat', sku: 'HT', price: 5 }));

    const prices = screen.getAllByLabelText<HTMLInputElement>('List price');
    expect(prices.map((input) => input.value)).toEqual(['15', '5']);
  });

  it('keeps the search and the product picker out of the save form', () => {
    renderPage();
    expect(screen.getByLabelText<HTMLInputElement>('List price').form).not.toBeNull();
    expect(screen.getByLabelText<HTMLInputElement>('Find a product on this list').form).toBeNull();
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Add a product' }).form,
    ).toBeNull();
  });

  it('asks which price list to open when the link names none', () => {
    renderPage('/erp/sales/price-list');
    expect(screen.getByRole('heading', { name: 'Open a price list' })).toBeTruthy();
  });

  it('keeps the search in the URL and offers a way out when it matches nothing', () => {
    renderPage('/erp/sales/price-list?id=pl-1&q=zzz');
    const search = screen.getByLabelText<HTMLInputElement>('Find a product on this list');
    expect(search.value).toBe('zzz');
    expect(screen.getByRole('group', { name: 'Price list products' }).dataset['print']).toBe(
      'params',
    );
    expect(search.closest('.erp-search')?.getAttribute('data-print-text')).toBe(
      'Products matching: “zzz”',
    );
    expect(screen.getByText('No product on this list matches')).toBeTruthy();
    expect(screen.getByText('Nothing here is named “zzz” or has that SKU.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.getByTestId('location').textContent).toBe('/erp/sales/price-list?id=pl-1');
    expect(screen.getByRole('list', { name: 'Products on this list' })).toBeTruthy();
  });

  it('puts a refused save on the field to fix and focuses it', async () => {
    renderPage();
    const price = screen.getByLabelText<HTMLInputElement>('List price');
    fireEvent.change(price, { target: { value: '0' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save prices' }));
    await waitFor(() => expect(document.activeElement).toBe(price));
    expect(price.getAttribute('aria-invalid')).toBe('true');
    const message = document.getElementById(price.getAttribute('aria-describedby') ?? '');
    expect(message?.textContent).toBe('Row 1 needs a price above zero.');
    expect(mocks.updateEntity).not.toHaveBeenCalled();
  });

  it('asks before leaving unsaved prices for the details page', () => {
    renderPage();
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Save prices' }).disabled).toBe(
      true,
    );
    fireEvent.change(screen.getByLabelText('List price'), { target: { value: '12' } });
    fireEvent.click(screen.getByRole('link', { name: 'Name, dates, and approval' }));
    expect(screen.getByTestId('location').textContent).toBe('/erp/sales/price-list?id=pl-1');
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(screen.getByTestId('location').textContent).toBe('/erp/sales/price-lists?record=pl-1');
  });

  it('lets a new-tab click on the details link through without asking', () => {
    renderPage();
    fireEvent.change(screen.getByLabelText('List price'), { target: { value: '12' } });
    fireEvent.click(screen.getByRole('link', { name: 'Name, dates, and approval' }), {
      metaKey: true,
    });
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByLabelText<HTMLInputElement>('List price').value).toBe('12');
  });

  it('moves focus to the next product after a removal', () => {
    mocks.list.data = {
      ...record,
      items: [...record.items, { product_id: 'p2', product_name: 'Hat', sku: 'HT', price: 5 }],
    };
    renderPage();
    const removeShirt = screen.getByRole('button', { name: 'Remove Shirt' });
    removeShirt.focus();
    fireEvent.click(removeShirt);
    const [hatPrice] = screen.getAllByLabelText<HTMLInputElement>('List price');
    expect(hatPrice?.value).toBe('5');
    expect(document.activeElement).toBe(hatPrice);
  });

  it('moves focus to the previous product after removing the last, then to the picker', () => {
    mocks.list.data = {
      ...record,
      items: [...record.items, { product_id: 'p2', product_name: 'Hat', sku: 'HT', price: 5 }],
    };
    renderPage();
    const removeHat = screen.getByRole('button', { name: 'Remove Hat' });
    removeHat.focus();
    fireEvent.click(removeHat);
    const shirtPrice = screen.getByLabelText<HTMLInputElement>('List price');
    expect(shirtPrice.value).toBe('10');
    expect(document.activeElement).toBe(shirtPrice);

    const removeShirt = screen.getByRole('button', { name: 'Remove Shirt' });
    removeShirt.focus();
    fireEvent.click(removeShirt);
    expect(screen.getByText('No products on this list')).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Add a product' }));
  });

  it('hands focus from the spent Save button back to the list once the prices are saved', async () => {
    renderPage();
    const price = screen.getByLabelText<HTMLInputElement>('List price');
    fireEvent.change(price, { target: { value: '12' } });
    const save = screen.getByRole<HTMLButtonElement>('button', { name: 'Save prices' });
    save.focus();
    fireEvent.click(save);
    await waitFor(() => expect(save.disabled).toBe(true));
    expect(mocks.updateEntity).toHaveBeenCalledOnce();
    await waitFor(() => expect(document.activeElement).toBe(screen.getByLabelText('List price')));
  });

  it('keeps focus on the edited product when the prices are saved from the keyboard', async () => {
    mocks.list.data = {
      ...record,
      items: [...record.items, { product_id: 'p2', product_name: 'Hat', sku: 'HT', price: 5 }],
    };
    const page = () => (
      <MemoryRouter initialEntries={['/erp/sales/price-list?id=pl-1']}>
        <PriceListItemsPage />
      </MemoryRouter>
    );
    const { rerender } = render(page());
    const hatPrice = screen.getAllByLabelText<HTMLInputElement>('List price')[1]!;
    hatPrice.focus();
    fireEvent.change(hatPrice, { target: { value: '6' } });
    fireEvent.submit(hatPrice.form!);
    await waitFor(() => expect(mocks.updateEntity).toHaveBeenCalledOnce());
    await act(async () => {});

    mocks.list.data = {
      ...record,
      items: [...record.items, { product_id: 'p2', product_name: 'Hat', sku: 'HT', price: 6 }],
    };
    rerender(page());
    const prices = screen.getAllByLabelText<HTMLInputElement>('List price');
    expect(prices.map((input) => input.value)).toEqual(['10', '6']);
    expect(prices[1]).not.toBe(hatPrice);
    expect(document.activeElement).toBe(prices[1]);
  });

  it('keeps the saved prices on screen until the fresh list lands, and saves again from them', async () => {
    mocks.list.data = {
      ...record,
      items: [...record.items, { product_id: 'p2', product_name: 'Hat', sku: 'HT', price: 5 }],
    };
    mocks.updateEntity.mockResolvedValueOnce({ updated_at: '2026-12-01T10:00:00Z' });
    renderPage();
    const prices = () => screen.getAllByLabelText<HTMLInputElement>('List price');
    const save = screen.getByRole<HTMLButtonElement>('button', { name: 'Save prices' });
    fireEvent.change(prices()[0]!, { target: { value: '12' } });
    fireEvent.click(save);
    await waitFor(() => expect(save.disabled).toBe(true));
    expect(prices().map((input) => input.value)).toEqual(['12', '5']);

    fireEvent.change(prices()[1]!, { target: { value: '6' } });
    fireEvent.click(save);
    await waitFor(() => expect(mocks.updateEntity).toHaveBeenCalledTimes(2));
    expect(mocks.updateEntity).toHaveBeenLastCalledWith(
      'PriceList',
      'pl-1',
      {
        items: [
          expect.objectContaining({ product_id: 'p1', price: 12 }),
          expect.objectContaining({ product_id: 'p2', price: 6 }),
        ],
      },
      '2026-12-01T10:00:00Z',
    );
  });

  it('keeps a price typed while the save is on its way, still unsaved', async () => {
    let finish: (row: Record<string, unknown>) => void = () => {};
    mocks.updateEntity.mockImplementationOnce(
      () => new Promise<Record<string, unknown>>((resolve) => (finish = resolve)),
    );
    renderPage();
    const save = screen.getByRole<HTMLButtonElement>('button', { name: 'Save prices' });
    fireEvent.change(screen.getByLabelText('List price'), { target: { value: '12' } });
    fireEvent.click(save);
    await waitFor(() => expect(mocks.updateEntity).toHaveBeenCalledOnce());
    fireEvent.change(screen.getByLabelText('List price'), { target: { value: '15' } });
    await act(async () => finish({ updated_at: '2026-12-01T10:00:00Z' }));

    expect(screen.getByLabelText<HTMLInputElement>('List price').value).toBe('15');
    expect(save.disabled).toBe(false);
  });

  it('hands focus back to the list after discarding, as the Discard button leaves', () => {
    renderPage();
    fireEvent.change(screen.getByLabelText('List price'), { target: { value: '12' } });
    const discard = screen.getByRole('button', { name: 'Discard changes' });
    discard.focus();
    fireEvent.click(discard);
    const ask = screen.getByRole('alertdialog', { name: 'Discard your changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('button', { name: 'Discard changes' })).toBeNull();
    const price = screen.getByLabelText<HTMLInputElement>('List price');
    expect(price.value).toBe('10');
    expect(document.activeElement).toBe(price);
  });

  it('saves from the toolbar while the products section is folded', async () => {
    renderPage();
    fireEvent.change(screen.getByLabelText('List price'), { target: { value: '12' } });
    fireEvent.click(screen.getByRole('button', { name: /^Products and prices/ }));
    expect(screen.queryByLabelText('List price')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Save prices' }));

    await waitFor(() => expect(mocks.updateEntity).toHaveBeenCalledOnce());
    expect(mocks.updateEntity).toHaveBeenCalledWith(
      'PriceList',
      'pl-1',
      { items: [expect.objectContaining({ product_id: 'p1', price: 12 })] },
      '2026-12-01T09:00:00Z',
    );
  });
});
