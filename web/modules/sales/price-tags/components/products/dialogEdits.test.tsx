// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import { CatalogImportDialog } from '../../erp/CatalogImportDialog';
import { ImportDialog } from './ImportDialog';
import { PhotoMatchDialog } from './PhotoMatchDialog';
import { ProductEditDialog } from './ProductEditDialog';

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({
    data: { items: [{ id: 'cat-1', name: 'Olive oil', price: 12 }], total: 1 },
    error: null,
    loading: false,
    reload: vi.fn(),
  }),
}));

const store = () => useProjectStore.getState();
const escape = () => fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
const question = () => screen.queryByRole('alertdialog', { name: 'Discard changes?' });

beforeEach(() => {
  window.localStorage.clear();
  store().loadDoc(emptyDoc('Dialog edits'));
});

afterEach(cleanup);

describe('product editor', () => {
  it('keeps the field being typed in when Escape closes it', () => {
    const id = store().addProduct({ name: 'Jeans', price: 1000 });
    const onClose = vi.fn();
    render(<ProductEditDialog open productId={id} onClose={onClose} />);
    const sizes = screen.getByLabelText('Sizes (run)');
    act(() => sizes.focus());
    fireEvent.change(sizes, { target: { value: 'S, M' } });
    fireEvent.keyDown(sizes, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledOnce();
    expect(store().products[id]!.sizes).toEqual(['S', 'M']);
  });
});

describe('imports', () => {
  const answer = (name: string) =>
    fireEvent.click(within(question()!).getByRole('button', { name }));

  it('asks before a pasted price list is dropped, and closes an empty one at once', () => {
    const onClose = vi.fn();
    render(<ImportDialog open onClose={onClose} />);
    act(() => screen.getByRole('button', { name: 'Close product import' }).focus());
    escape();
    expect(onClose).toHaveBeenCalledOnce();
    const box = screen.getByRole<HTMLTextAreaElement>('textbox');
    fireEvent.change(box, { target: { value: 'name,price\nRice,10' } });
    escape();
    expect(onClose).toHaveBeenCalledOnce();
    answer('Cancel');
    expect(box.value).toContain('Rice');
    fireEvent.mouseDown(screen.getByRole('dialog', { name: 'Import products' }).parentElement!);
    answer('Discard changes');
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it('asks before products picked by hand for photos are dropped', () => {
    const id = store().addProduct({ name: 'Rice', price: 1000 });
    const onClose = vi.fn();
    const photo = new File(['x'], 'mystery.jpg', { type: 'image/jpeg' });
    render(<PhotoMatchDialog open initialFiles={[photo]} onClose={onClose} />);
    fireEvent.change(screen.getByLabelText('Product for mystery.jpg'), { target: { value: id } });
    fireEvent.click(screen.getByRole('button', { name: 'Close photo matching' }));
    expect(onClose).not.toHaveBeenCalled();
    answer('Discard changes');
    expect(onClose).toHaveBeenCalledOnce();
  });

  it('asks before picked Catalog products are dropped', () => {
    const onClose = vi.fn();
    render(
      <CatalogImportDialog
        workspaceCurrency="USD"
        tillPricing={false}
        onImported={() => undefined}
        onClose={onClose}
      />,
    );
    fireEvent.click(screen.getByRole('checkbox', { name: 'Pick Olive oil' }));
    fireEvent.click(screen.getByRole('button', { name: 'Close dialog' }));
    expect(onClose).not.toHaveBeenCalled();
    answer('Discard changes');
    expect(onClose).toHaveBeenCalledOnce();
  });
});
