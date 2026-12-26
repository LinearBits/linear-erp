// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import type { Product } from '../../lib/types';
import { GeneratePopover } from './GeneratePopover';
import { ProductEditDialog } from './ProductEditDialog';
import { ProductEditForm } from './ProductEditForm';
import { ProductsPanel } from './ProductsPanel';

const store = () => useProjectStore.getState();
const product = (id: string) => store().products[id]!;
const add = (fields: Omit<Product, 'id'>) => store().addProduct(fields);

function renderPanel(viewMode: 'grid' | 'list') {
  window.localStorage.setItem('lb.erp.price-tags.product-view-mode:v1', viewMode);
  return render(<ProductsPanel onOpenImport={() => undefined} onMatchPhotos={() => undefined} />);
}

beforeEach(() => {
  window.localStorage.clear();
  store().loadDoc(emptyDoc('Product interactions test'));
});

afterEach(cleanup);

describe('product edit dialog', () => {
  it('returns a product to the sheet default copies with Use default', () => {
    const id = add({ name: 'Rice', price: 1000, copies: 3 });
    render(<ProductEditDialog open productId={id} onClose={() => undefined} />);

    fireEvent.click(screen.getByRole('button', { name: /^Use default/ }));

    expect(product(id).copies).toBeUndefined();
    expect(screen.getByLabelText<HTMLInputElement>('Print Copies (on sheet)').value).toBe('');
  });

  it('reads a size run typed with slashes as separate sizes, like the inline form', () => {
    const id = add({ name: 'Jeans', price: 1000 });
    render(<ProductEditDialog open productId={id} onClose={() => undefined} />);

    const sizes = screen.getByLabelText('Sizes (run)');
    fireEvent.change(sizes, { target: { value: '36/38/40' } });
    fireEvent.blur(sizes);

    expect(product(id).sizes).toEqual(['36', '38', '40']);
  });

  it('keeps the deal headline when the bundle price changes', () => {
    const id = add({
      name: 'Rice',
      price: 3000,
      multiBuy: { qty: 2, price: 5000, label: 'Buy 1 Get 1 Free' },
    });
    render(<ProductEditDialog open productId={id} onClose={() => undefined} />);

    const price = screen.getByLabelText('Bundle price');
    fireEvent.focus(price);
    fireEvent.change(price, { target: { value: '45.00' } });
    fireEvent.blur(price);

    expect(product(id).multiBuy).toEqual({ qty: 2, price: 4500, label: 'Buy 1 Get 1 Free' });
  });

  it('opens each product with its own deal quantity, not the last one shown', () => {
    add({ name: 'Rice', price: 3000, multiBuy: { qty: 5, price: 12000 } });
    add({ name: 'Oil', price: 9000 });
    renderPanel('grid');
    const quantity = () => screen.getByLabelText<HTMLInputElement>('Multi-buy bundle qty').value;

    fireEvent.click(screen.getByRole('button', { name: 'Edit Rice in dialog' }));
    expect(quantity()).toBe('5');
    fireEvent.click(screen.getByRole('button', { name: 'Done' }));

    fireEvent.click(screen.getByRole('button', { name: 'Edit Oil in dialog' }));
    expect(quantity()).toBe('2');
  });
});

describe('product pages', () => {
  it('opens the last page beyond 300 items and resets pagination for a new search', async () => {
    store().upsertProducts(
      Array.from({ length: 301 }, (_, i) => ({
        id: `item-${i + 1}`,
        name: `Product ${i + 1}`,
        price: 100,
      })),
    );
    renderPanel('grid');
    fireEvent.change(screen.getByRole('combobox', { name: 'Jump to page' }), {
      target: { value: '6' },
    });
    expect(screen.getByText('301–301 of 301')).toBeTruthy();
    expect(screen.getAllByRole('button', { name: /Edit Product .* in dialog/ })).toHaveLength(1);
    fireEvent.change(screen.getByLabelText('Search products'), {
      target: { value: 'Product 256' },
    });
    await waitFor(() =>
      expect(screen.queryByRole('navigation', { name: 'Product pages' })).toBeNull(),
    );
    expect(screen.getByRole('button', { name: 'Edit Product 256 in dialog' })).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Search products'), { target: { value: '' } });
    expect(await screen.findByText('1–50 of 301')).toBeTruthy();
  });

  it('separates page selection from explicit selection of every match', () => {
    store().upsertProducts(
      Array.from({ length: 54 }, (_, i) => ({
        id: `sku-${i + 1}`,
        name: `Item ${i + 1}`,
        price: 100,
      })),
    );
    renderPanel('list');
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select all shown products' }));
    expect(screen.getByRole('button', { name: 'Delete 50 selected products' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Select all 54 matching products' }));
    expect(screen.getByRole('button', { name: 'Delete 54 selected products' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Next page' }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'Deselect all shown products' }));
    expect(screen.getByRole('button', { name: 'Delete 50 selected products' })).toBeTruthy();
    expect(store().productOrder).toHaveLength(54);
  });
});

describe('product search in the card view', () => {
  it('lists only the matches, without a product added earlier', async () => {
    add({ name: 'Milk', price: 3850 });
    renderPanel('grid');

    fireEvent.click(screen.getByRole('button', { name: 'Add product' }));
    fireEvent.click(screen.getByRole('button', { name: 'Done' }));
    expect(screen.getByRole('button', { name: 'Edit New product in dialog' })).toBeTruthy();

    fireEvent.change(screen.getByLabelText('Search products'), { target: { value: 'bread' } });

    await waitFor(() =>
      expect(screen.queryByRole('button', { name: 'Edit Milk in dialog' })).toBeNull(),
    );
    expect(screen.queryByRole('button', { name: 'Edit New product in dialog' })).toBeNull();
  });
});

describe('inline product form', () => {
  it('keeps sizes of several words whole when the field is only passed through', () => {
    const id = add({ name: 'Water', price: 500, sizes: ['500 ml', '1 L'] });
    render(
      <ProductEditForm
        id="form"
        product={product(id)}
        autoFocusName={false}
        onDuplicated={() => undefined}
        onDeleted={() => undefined}
      />,
    );

    const sizes = screen.getByLabelText('Sizes');
    fireEvent.focus(sizes);
    fireEvent.blur(sizes);
    expect(product(id).sizes).toEqual(['500 ml', '1 L']);

    fireEvent.change(sizes, { target: { value: '500 ml, 1 L / 2 L' } });
    fireEvent.blur(sizes);
    expect(product(id).sizes).toEqual(['500 ml', '1 L', '2 L']);
  });

  it('shows sizes an undo restored, and passing through does not write the undone ones back', () => {
    const id = add({ name: 'Shirt', price: 500, sizes: ['S'] });
    const form = (current: Product) => (
      <ProductEditForm
        id="form"
        product={current}
        autoFocusName={false}
        onDuplicated={() => undefined}
        onDeleted={() => undefined}
      />
    );
    const { rerender } = render(form(product(id)));
    const sizes = screen.getByLabelText<HTMLInputElement>('Sizes');
    fireEvent.focus(sizes);
    fireEvent.change(sizes, { target: { value: 'S, M' } });
    fireEvent.blur(sizes);
    expect(product(id).sizes).toEqual(['S', 'M']);

    store().undo();
    rerender(form(product(id)));
    expect(sizes.value).toBe('S');

    fireEvent.focus(sizes);
    fireEvent.blur(sizes);
    expect(product(id).sizes).toEqual(['S']);
  });
});

describe('generate tags popover', () => {
  it('lets the default copies be cleared and retyped instead of snapping to 1', () => {
    store().addLabel({
      name: 'Shelf tag',
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [],
    });
    store().setSheet({ copiesPerProduct: 5 });
    render(<GeneratePopover selectedIds={[]} onDone={() => undefined} />);
    const copies = screen.getByLabelText<HTMLInputElement>('Default copies per product');

    fireEvent.change(copies, { target: { value: '' } });
    expect(copies.value).toBe('');
    expect(store().sheet.copiesPerProduct).toBe(5);

    fireEvent.change(copies, { target: { value: '2' } });
    expect(store().sheet.copiesPerProduct).toBe(2);
  });
});
