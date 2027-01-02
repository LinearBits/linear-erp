/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ call: vi.fn(), customFields: [] as unknown[] }));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call, listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: [{ value: 'Food', label: 'Food' }] }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: { customFields: mocks.customFields } }),
}));

import { CatalogBulkEditSheet } from './CatalogBulkEditSheet';

const PRODUCTS = [
  { id: 'p1', name: 'Linen shirt' },
  { id: 'p2', name: 'Wool scarf' },
];

function openSheet(onClose = vi.fn()) {
  render(
    <CatalogBulkEditSheet
      products={PRODUCTS}
      categories={[{ id: 'c1', name: 'Shirts' }]}
      onClose={onClose}
      onUpdated={vi.fn()}
    />,
  );
  return onClose;
}

const tax = () => screen.getByRole('spinbutton', { name: 'Tax rate (%)' });

afterEach(() => {
  cleanup();
  mocks.call.mockReset();
  mocks.customFields = [];
});

describe('CatalogBulkEditSheet', () => {
  it("sets the company's own field on every product, and only when one was filled in", async () => {
    mocks.customFields = [
      {
        id: 'f1',
        company_id: '',
        entity: 'Product',
        key: 'shelf',
        label: 'Shelf',
        type: 'text',
        options: [],
        help: '',
        required: true,
        in_list: false,
        position: 1,
        retired: false,
      },
    ];
    mocks.call.mockResolvedValue({ updated: 2, failed: 0 });
    openSheet();
    fireEvent.click(screen.getByRole('tab', { name: /Tax & Fields/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Update 2 products' }));
    expect(mocks.call).not.toHaveBeenCalled();

    fireEvent.change(screen.getByRole('textbox', { name: /Shelf/ }), { target: { value: 'B4' } });
    fireEvent.click(screen.getByRole('button', { name: 'Update 2 products' }));
    await vi.waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('bulkUpdateProducts', {
        ids: ['p1', 'p2'],
        updates: { custom_fields: { shelf: 'B4' } },
      }),
    );
  });

  it('sets the tax category of every product, offering the ones in use', async () => {
    mocks.call.mockResolvedValue({ updated: 2, failed: 0 });
    openSheet();
    fireEvent.click(screen.getByRole('tab', { name: /Tax & Fields/ }));
    const category = screen.getByRole('combobox', { name: 'Tax category' });
    const offered = document.getElementById(category.getAttribute('list')!)!;
    expect([...offered.querySelectorAll('option')].map((o) => o.value)).toEqual(['Food']);
    fireEvent.change(category, { target: { value: ' Food ' } });
    fireEvent.click(screen.getByRole('button', { name: 'Update 2 products' }));
    await vi.waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('bulkUpdateProducts', {
        ids: ['p1', 'p2'],
        updates: { tax_category: 'Food' },
      }),
    );
  });

  it('puts an impossible tax rate on its field and focuses it instead of saving', () => {
    openSheet();
    fireEvent.click(screen.getByRole('tab', { name: /Tax & Fields/ }));
    fireEvent.change(tax(), { target: { value: '150' } });
    fireEvent.click(screen.getByRole('button', { name: 'Update 2 products' }));
    expect(tax().getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(tax());
    expect(screen.getByText('Enter a rate from 0 to 100, or leave it blank.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('asks before dropping changes, and closes at once when nothing changed', () => {
    const onClose = openSheet();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('checkbox', { name: 'Wool scarf' }));
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});
