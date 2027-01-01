// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { listEntities } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { ProductSearch } from './ProductSearch';

vi.mock('@erp-platform/api/client', async (actual) => {
  const real = await actual<typeof import('@erp-platform/api/client')>();
  return {
    ...real,
    listEntities: vi.fn(),
  };
});

vi.mock('@erp/hooks/useErpSession', async (actual) => {
  const real = await actual<typeof import('@erp/hooks/useErpSession')>();
  return {
    ...real,
    useErpCurrency: () => 'EGP',
  };
});

describe('ProductSearch', () => {
  afterEach(cleanup);

  beforeEach(() => {
    resetErpResourcesForTests();
    vi.mocked(listEntities).mockReset();
  });

  it('renders products and stock badges when stockByProduct is a plain record', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity) => {
      if (entity === 'Category') return { items: [], total: 0 };
      if (entity === 'Product') {
        return {
          items: [
            {
              id: 'prod-1',
              name: 'Green Tea',
              sku: 'GT-001',
              price: 45,
              status: 'active',
              variant_count: 0,
            },
          ],
          total: 1,
        };
      }
      return { items: [], total: 0 };
    });

    render(
      <ProductSearch
        onPick={vi.fn()}
        category=""
        onCategory={vi.fn()}
        clearKey={0}
        scannerReady
        stockByProduct={{ 'prod-1': 12 }}
        stockByVariant={{}}
      />,
    );

    expect(await screen.findByText('Green Tea')).toBeTruthy();
    expect(screen.getByText(/12 left/)).toBeTruthy();
    expect(screen.getByRole('button', { name: /Green Tea/ }).title).toContain('GT-001');
  });

  it('pages through matches and never treats the last page as a unique result', async () => {
    const onPick = vi.fn();
    vi.mocked(listEntities).mockImplementation(async (entity, options) => {
      if (entity !== 'Product') return { items: [], total: 0 };
      const items = Array.from({ length: 49 }, (_, i) => ({
        id: String(i + 1),
        name: 'Blend ' + (i + 1),
        price: i === 48 ? null : 2,
      }));
      return { items: options?.page === 2 ? items.slice(48) : items.slice(0, 48), total: 49 };
    });
    render(
      <ProductSearch onPick={onPick} category="" onCategory={vi.fn()} clearKey={0} scannerReady />,
    );
    const box = screen.getByRole('searchbox', { name: 'Search products' });
    fireEvent.change(box, { target: { value: 'Blend' } });
    await waitFor(() =>
      expect(
        vi
          .mocked(listEntities)
          .mock.calls.some(([entity, options]) => entity === 'Product' && options?.q === 'Blend'),
      ).toBe(true),
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Next page' }));
    expect(await screen.findByText('Blend 49')).toBeTruthy();
    expect(screen.getByText('Price unavailable')).toBeTruthy();
    fireEvent.keyDown(box, { key: 'Enter' });
    expect(onPick).not.toHaveBeenCalled();
    fireEvent.change(box, { target: { value: 'Tea' } });
    await waitFor(() =>
      expect(
        vi
          .mocked(listEntities)
          .mock.calls.some(
            ([entity, options]) =>
              entity === 'Product' && options?.q === 'Tea' && options.page === 1,
          ),
      ).toBe(true),
    );
    expect(await screen.findByText('Blend 1')).toBeTruthy();
  });

  it('keeps small categories one tap away and exposes a searchable picker for large catalogs', async () => {
    let size = 3;
    vi.mocked(listEntities).mockImplementation(async (entity) => {
      if (entity !== 'Category') return { items: [], total: 0 };
      return {
        items: Array.from({ length: Math.min(size, 9) }, (_, i) => ({
          id: String(i + 1),
          name: 'Category ' + (i + 1),
        })),
        total: size,
      };
    });
    const onCategory = vi.fn();
    const mount = () =>
      render(
        <ProductSearch
          onPick={vi.fn()}
          category=""
          onCategory={onCategory}
          clearKey={0}
          scannerReady
        />,
      );
    const first = mount();
    fireEvent.click(await screen.findByRole('button', { name: 'Category 3' }));
    expect(onCategory).toHaveBeenCalledWith('3');
    first.unmount();
    resetErpResourcesForTests();
    size = 67;
    mount();
    expect(await screen.findByRole('combobox', { name: 'Product category' })).toBeTruthy();
    expect(screen.queryByRole('group', { name: 'Categories' })).toBeNull();
  });

  it('adds what Enter was pressed for, never the single result of the search before it', async () => {
    const product = (id: string, name: string) => ({
      id,
      name,
      price: 5,
      status: 'active',
      variant_count: 0,
    });
    vi.mocked(listEntities).mockImplementation(async (entity, options) => {
      if (entity !== 'Product') return { items: [], total: 0 };
      const q = (options as { q?: string } | undefined)?.q;
      if (q === 'mug') return { items: [product('p-mug', 'Mug')], total: 1 };
      if (q === 'pen') return { items: [product('p-pen', 'Pen')], total: 1 };
      return { items: [], total: 0 };
    });
    const onPick = vi.fn();
    render(
      <ProductSearch onPick={onPick} category="" onCategory={vi.fn()} clearKey={0} scannerReady />,
    );
    const box = screen.getByRole('searchbox', { name: 'Search products' });
    fireEvent.change(box, { target: { value: 'mug' } });
    await screen.findByText('Mug');
    // Retyped and entered before the new search lands: the Mug is still the one result on screen.
    fireEvent.change(box, { target: { value: 'pen' } });
    fireEvent.keyDown(box, { key: 'Enter' });
    expect(onPick).not.toHaveBeenCalled();
    await waitFor(() => expect(onPick).toHaveBeenCalledTimes(1));
    expect(onPick.mock.calls[0]?.[0]).toMatchObject({ product: { id: 'p-pen' }, variant: null });
  });

  it('hands a code entered before its results to the exact lookup and empties the box', async () => {
    vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0 });
    const onPick = vi.fn();
    const onEnterCode = vi.fn(async () => true);
    render(
      <ProductSearch
        onPick={onPick}
        category=""
        onCategory={vi.fn()}
        clearKey={0}
        scannerReady
        onEnterCode={onEnterCode}
      />,
    );
    const box = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Search products' });
    fireEvent.change(box, { target: { value: 'SKU-1' } });
    fireEvent.keyDown(box, { key: 'Enter' });
    expect(onEnterCode).toHaveBeenCalledWith('SKU-1', expect.any(Function));
    expect(box.value).toBe('');
    // The next code starts in the emptied box instead of being appended to the first.
    fireEvent.change(box, { target: { value: 'SKU-2' } });
    fireEvent.keyDown(box, { key: 'Enter' });
    expect(onEnterCode).toHaveBeenLastCalledWith('SKU-2', expect.any(Function));
    expect(onPick).not.toHaveBeenCalled();
  });

  it('puts an entered text nothing has as a code back in the box to search by', async () => {
    vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0 });
    render(
      <ProductSearch
        onPick={vi.fn()}
        category=""
        onCategory={vi.fn()}
        clearKey={0}
        scannerReady
        onEnterCode={async () => false}
      />,
    );
    const box = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Search products' });
    fireEvent.change(box, { target: { value: 'green te' } });
    fireEvent.keyDown(box, { key: 'Enter' });
    await waitFor(() => expect(box.value).toBe('green te'));
  });

  it('adds the one product a name typed fast finds, as Enter on its result would', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity, options) => {
      if (entity !== 'Product') return { items: [], total: 0 };
      const q = (options as { q?: string } | undefined)?.q;
      return q === 'pen'
        ? {
            items: [{ id: 'p-pen', name: 'Pen', price: 5, status: 'active', variant_count: 0 }],
            total: 1,
          }
        : { items: [], total: 0 };
    });
    const onPick = vi.fn();
    render(
      <ProductSearch
        onPick={onPick}
        category=""
        onCategory={vi.fn()}
        clearKey={0}
        scannerReady
        onEnterCode={async () => false}
      />,
    );
    const box = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Search products' });
    fireEvent.change(box, { target: { value: 'pen' } });
    fireEvent.keyDown(box, { key: 'Enter' });
    await waitFor(() => expect(onPick).toHaveBeenCalledTimes(1));
    expect(onPick.mock.calls[0]?.[0]).toMatchObject({ product: { id: 'p-pen' } });
  });

  it('reports a missed code once the next one is in the box, so it is not lost quietly', async () => {
    vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0 });
    let quiet: (() => boolean) | undefined;
    const onEnterCode = vi.fn((_code: string, q: () => boolean) => {
      quiet ??= q;
      return new Promise<boolean>(() => undefined);
    });
    render(
      <ProductSearch
        onPick={vi.fn()}
        category=""
        onCategory={vi.fn()}
        clearKey={0}
        scannerReady
        onEnterCode={onEnterCode}
      />,
    );
    const box = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Search products' });
    fireEvent.change(box, { target: { value: 'SKU-1' } });
    fireEvent.keyDown(box, { key: 'Enter' });
    expect(quiet?.()).toBe(true);
    fireEvent.change(box, { target: { value: 'SKU-2' } });
    expect(quiet?.()).toBe(false);
  });

  it('a second Enter on the emptied box adds nothing', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity) =>
      entity === 'Product'
        ? {
            items: [{ id: 'p-only', name: 'Only', price: 5, status: 'active', variant_count: 0 }],
            total: 1,
          }
        : { items: [], total: 0 },
    );
    const onPick = vi.fn();
    render(
      <ProductSearch
        onPick={onPick}
        category="cat-1"
        onCategory={vi.fn()}
        clearKey={0}
        scannerReady
        onEnterCode={async () => true}
      />,
    );
    const box = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Search products' });
    fireEvent.change(box, { target: { value: 'SKU-1' } });
    fireEvent.keyDown(box, { key: 'Enter' });
    fireEvent.keyDown(box, { key: 'Enter' });
    await screen.findByText('Only');
    await new Promise((r) => setTimeout(r, 50));
    expect(onPick).not.toHaveBeenCalled();
  });

  it('keeps a picked result in place, so a second tap adds it again', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity, options) => {
      if (entity !== 'Product') return { items: [], total: 0 };
      const items = options?.q
        ? [{ id: 'mug', name: 'Mug', price: 2 }]
        : [
            { id: 'tea', name: 'Tea', price: 3 },
            { id: 'mug', name: 'Mug', price: 2 },
          ];
      return { items, total: items.length };
    });
    const onPick = vi.fn();
    render(
      <ProductSearch onPick={onPick} category="" onCategory={vi.fn()} clearKey={0} scannerReady />,
    );
    const box = screen.getByRole('searchbox', { name: 'Search products' }) as HTMLInputElement;
    await screen.findByRole('button', { name: /Tea/ });
    fireEvent.change(box, { target: { value: 'Mug' } });
    await waitFor(() => expect(screen.queryByRole('button', { name: /Tea/ })).toBeNull());
    fireEvent.click(await screen.findByRole('button', { name: /Mug/ }));
    await waitFor(() => expect(onPick).toHaveBeenCalledTimes(1));
    expect(box.value).toBe('');
    await new Promise((resolve) => setTimeout(resolve, 400));
    const only = screen.getByRole('button', { name: /Mug/ }) as HTMLButtonElement;
    expect(screen.queryByRole('button', { name: /Tea/ })).toBeNull();
    expect(only.disabled).toBe(false);
    fireEvent.click(only);
    await waitFor(() => expect(onPick).toHaveBeenCalledTimes(2));
    await screen.findByRole('button', { name: /Tea/ }, { timeout: 2500 });
  });

  it('shows option count on multi-variant items and keeps search visible while picking a variant', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity) => {
      if (entity === 'Category') return { items: [{ id: 'c1', name: 'Suits' }], total: 1 };
      if (entity === 'Product') {
        return {
          items: [{ id: 'p-suit', name: 'بدله مارشيملو', price: 1315, status: 'active' }],
          total: 1,
        };
      }
      if (entity === 'ProductVariant') {
        return {
          items: [
            { id: 'v1', product_id: 'p-suit', name: 'Black / 4', price: 1315, is_active: true },
            { id: 'v2', product_id: 'p-suit', name: 'Black / 5', price: 1315, is_active: true },
          ],
          total: 2,
        };
      }
      return { items: [], total: 0 };
    });

    render(
      <ProductSearch
        onPick={vi.fn()}
        category=""
        onCategory={vi.fn()}
        clearKey={0}
        scannerReady
        inCart={new Map([['p-suit', '1']])}
      />,
    );

    expect(await screen.findByText('2 options')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /بدله مارشيملو/ }));
    expect(await screen.findByRole('list', { name: 'Variants of بدله مارشيملو' })).toBeTruthy();
    expect(screen.getByRole('searchbox', { name: 'Search products' })).toBeTruthy();
    expect(screen.getByRole('group', { name: 'Categories' })).toBeTruthy();
    expect(screen.getByText(/Choose a variant for/)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    fireEvent.click(screen.getByRole('button', { name: 'Compact list' }));
    expect(await screen.findByText('In the order:')).toBeTruthy();
    expect(screen.getByRole('button', { name: /بدله مارشيملو/ }).textContent).toContain(
      '2 options',
    );
  });

  it('shows a generic Options badge when the variant page slice is incomplete', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity) => {
      if (entity === 'Category') return { items: [], total: 0 };
      if (entity === 'Product') {
        return {
          items: [{ id: 'p-suit', name: 'بدله مارشيملو', price: 1315, status: 'active' }],
          total: 1,
        };
      }
      if (entity === 'ProductVariant') {
        return {
          items: [
            { id: 'v1', product_id: 'p-suit', name: 'Black / 4', price: 1315, is_active: true },
          ],
          total: 250,
        };
      }
      return { items: [], total: 0 };
    });

    render(
      <ProductSearch onPick={vi.fn()} category="" onCategory={vi.fn()} clearKey={0} scannerReady />,
    );

    expect(await screen.findByText('Options')).toBeTruthy();
  });
});
