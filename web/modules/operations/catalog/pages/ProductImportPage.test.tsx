/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import ProductImportPage from './ProductImportPage';

const mocks = vi.hoisted(() => ({ call: vi.fn() }));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: { items: [], total: 0 }, error: null, loading: false }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call, listEntities: vi.fn() }));
vi.mock('@erp/hooks/useRoleView', () => ({ useCustomFields: () => [] }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { readonly children: ReactNode }) => <main>{children}</main>,
}));

const csv = () => screen.getByRole<HTMLTextAreaElement>('textbox', { name: /paste CSV/ });
const importButton = () => screen.getByRole('button', { name: /^Import \d/ });
const sent = (call: number) => mocks.call.mock.calls[call] as readonly unknown[];
const keyOf = (call: number) =>
  (sent(call)[3] as { idempotencyKey?: string } | undefined)?.idempotencyKey;

function paste(text: string) {
  render(
    <MemoryRouter>
      <ProductImportPage />
    </MemoryRouter>,
  );
  fireEvent.change(csv(), { target: { value: text } });
}

afterEach(() => {
  cleanup();
  mocks.call.mockReset();
});

describe('ProductImportPage', () => {
  it('blocks competing mappings, resets them and clears stale previews when the mode changes', async () => {
    paste('name,sku\nMug,M1');
    fireEvent.change(screen.getByRole('combobox', { name: 'Map column sku' }), {
      target: { value: 'name' },
    });
    expect(importButton()).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('button', { name: 'Reset mapping' }));
    expect(importButton()).toHaveProperty('disabled', false);
    mocks.call.mockResolvedValueOnce({
      dry_run: true,
      total: 1,
      created: 1,
      updated: 0,
      skipped: 0,
      failed: 0,
      rows: [{ row: 1, name: 'Mug', sku: 'M1', action: 'create' }],
    });
    fireEvent.click(screen.getByRole('button', { name: 'Preview import' }));
    await screen.findByRole('table', { name: 'Product import results' });
    fireEvent.change(screen.getByRole('combobox', { name: /When a SKU/ }), {
      target: { value: 'create_only' },
    });
    expect(screen.queryByRole('table', { name: 'Product import results' })).toBeNull();
  });

  it('filters results by status and SKU and disables downloads when nothing matches', async () => {
    paste('name,sku\nMug,M1\nCup,C2');
    mocks.call.mockResolvedValueOnce({
      dry_run: true,
      total: 2,
      created: 1,
      updated: 0,
      skipped: 0,
      failed: 1,
      rows: [
        { row: 1, name: 'Mug', sku: 'M1', action: 'create' },
        { row: 2, name: 'Cup', sku: 'C2', action: 'error', error: 'Check the price' },
      ],
    });
    fireEvent.click(screen.getByRole('button', { name: 'Preview import' }));
    await screen.findByText('Check the price');
    fireEvent.click(screen.getByRole('button', { name: /Error rows/ }));
    expect(screen.queryByText('M1')).toBeNull();
    const search = screen.getByRole('searchbox', { name: 'Find a product or SKU' });
    fireEvent.change(search, { target: { value: 'M1' } });
    expect(screen.getByText('No matching rows')).toBeTruthy();
    expect(screen.getByRole('button', { name: /Download results/ })).toHaveProperty(
      'disabled',
      true,
    );
  });

  it('cannot submit the previous valid rows after pasting an unfinished quoted value', () => {
    paste('name,sku\nMug,M1');
    fireEvent.change(csv(), { target: { value: 'name,sku\n"unfinished' } });
    expect(screen.getByText(/quote/i)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Import \d/ })).toBeNull();
  });

  it('leaves only the rows that failed, with their columns still mapped', async () => {
    paste('Title X,sku,price\nMug,MUG,3\nCup,CUP,-4\nPlate,PLT,5');
    fireEvent.change(screen.getByRole('combobox', { name: 'Map column Title X' }), {
      target: { value: 'name' },
    });
    mocks.call.mockResolvedValueOnce({
      dry_run: false,
      total: 3,
      created: 2,
      updated: 0,
      skipped: 0,
      failed: 1,
      rows: [
        { row: 1, name: 'Mug', sku: 'MUG', action: 'create' },
        { row: 2, name: 'Cup', sku: 'CUP', action: 'error', error: 'price must be positive' },
        { row: 3, name: 'Plate', sku: 'PLT', action: 'create' },
      ],
    });
    fireEvent.click(importButton());
    await waitFor(() => expect(importButton().textContent).toBe('Import 1 product'));
    expect(csv().value).toContain('Cup,CUP,-4');
    expect(csv().value).not.toContain('Mug');
    expect(screen.getByText('price must be positive')).toBeTruthy();

    fireEvent.change(csv(), { target: { value: csv().value.replace('-4', '4') } });
    mocks.call.mockResolvedValueOnce({
      dry_run: false,
      total: 1,
      created: 1,
      updated: 0,
      skipped: 0,
      failed: 0,
      rows: [{ row: 1, name: 'Cup', sku: 'CUP', action: 'create' }],
    });
    fireEvent.click(importButton());
    await waitFor(() => expect(importButton()).toHaveProperty('disabled', true));
    expect(sent(1)[1]).toMatchObject({ products: [{ name: 'Cup', sku: 'CUP', price: 4 }] });
    expect(keyOf(1)).not.toBe(keyOf(0));
  });

  it('reads the Arabic names of a file Excel saved in the Windows code page', async () => {
    paste('');
    const bytes = [...new TextEncoder().encode('name\n'), 0xc3, 0xd1, 0xd2, 0x0a];
    fireEvent.change(document.querySelector('input[type="file"]')!, {
      target: { files: [new File([new Uint8Array(bytes)], 'products.csv')] },
    });
    await waitFor(() => expect(csv().value).toBe('name\nأرز\n'));
  });

  it('waits for a large file, and tries a lost reply again under the same key', async () => {
    paste('name,sku\nMug,MUG');
    mocks.call.mockRejectedValueOnce(new ErpApiError('The connection dropped', 0));
    fireEvent.click(importButton());
    await waitFor(() => expect(importButton()).toHaveProperty('disabled', false));
    mocks.call.mockRejectedValueOnce(new ErpApiError('No permission', 403));
    fireEvent.click(importButton());
    await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(importButton()).toHaveProperty('disabled', false));
    expect(keyOf(0)).toBeTruthy();
    expect(keyOf(1)).toBe(keyOf(0));
    expect((sent(0)[3] as { timeoutMs: number }).timeoutMs).toBeGreaterThan(60_000);

    // The server answered: the next try is a new one.
    mocks.call.mockRejectedValueOnce(new Error('No'));
    fireEvent.click(importButton());
    await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(3));
    expect(keyOf(2)).not.toBe(keyOf(0));
  });

  it('sends a long file in batches and keeps the rows after a batch that failed', async () => {
    const line = (i: number) => `Item ${i},${i === 250 ? 'S1' : `S${i}`}`;
    paste(['name,sku', ...Array.from({ length: 250 }, (_, i) => line(i + 1))].join('\n'));
    mocks.call.mockImplementationOnce((_: string, { products }: { products: { sku: string }[] }) =>
      Promise.resolve({
        dry_run: false,
        total: products.length,
        created: products.length,
        updated: 0,
        skipped: 0,
        failed: 0,
        rows: products.map((p, i) => ({ row: i + 1, sku: p.sku, action: 'create' })),
      }),
    );
    mocks.call.mockRejectedValueOnce(new ErpApiError('The connection dropped', 0));
    fireEvent.click(importButton());
    await waitFor(() => expect(importButton().textContent).toBe('Import 150 products'));
    expect((sent(0)[1] as { products: unknown[] }).products).toHaveLength(100);
    expect(mocks.call).toHaveBeenCalledTimes(2);

    mocks.call.mockRejectedValueOnce(new ErpApiError('No permission', 403));
    fireEvent.click(importButton());
    await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(3));
    expect(keyOf(2)).toBe(keyOf(1));
  });

  it('includes rows with opening-stock errors in the Error rows filter', async () => {
    paste('name,sku\nMug,M1\nCup,C2');
    mocks.call.mockResolvedValueOnce({
      dry_run: false,
      total: 2,
      created: 1,
      updated: 0,
      skipped: 0,
      failed: 1,
      rows: [
        { row: 1, name: 'Mug', sku: 'M1', action: 'create' },
        {
          row: 2,
          name: 'Cup',
          sku: 'C2',
          action: 'create',
          error: 'product saved, but opening stock failed: locked',
        },
      ],
    });
    fireEvent.click(importButton());
    await screen.findByText(/opening stock failed/);
    fireEvent.click(screen.getByRole('button', { name: /Error rows/ }));
    expect(screen.getByText('C2')).toBeTruthy();
    expect(screen.queryByText('M1')).toBeNull();
  });
});
