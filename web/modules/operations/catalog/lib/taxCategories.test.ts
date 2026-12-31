/** @vitest-environment happy-dom */
import { createElement } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';

const mocks = vi.hoisted(() => ({
  list: vi.fn(),
  selection: null as { tenantId: string; companyId?: string } | null,
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: mocks.list,
}));
vi.mock('@erp-platform/api/session', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/session')>()),
  currentSelection: () => mocks.selection,
}));

import { ErpApiError } from '@erp-platform/api/http';
import { EntityForm } from '@erp/components/EntityForm';
import catalog from '../module';
import { readTaxCategories } from './taxCategories';

/** The company's tax rates are for Food and Tobacco, and its products say what `products` counts. */
function answer(products: Record<string, number>, rates: Record<string, number> | null) {
  mocks.list.mockImplementation(async (entity: string, params: { groupBy?: string }) => {
    if (!params.groupBy) return { items: [], total: 0 };
    if (entity === 'TaxRule' && !rates) throw new ErpApiError('Forbidden', 403);
    return { items: [], total: 0, groupCounts: entity === 'TaxRule' ? rates : products };
  });
}

const products = catalog.entities!.find((s) => s.id === 'products')!;

function openForm(record: ErpRecord | null) {
  const save = vi.fn();
  const { container } = render(
    createElement(EntityForm, { formId: 'product', surface: products, record, onSubmit: save }),
  );
  return { save, submit: () => fireEvent.submit(container.querySelector('form')!) };
}

const category = () => screen.getByRole<HTMLSelectElement>('combobox', { name: 'Tax category' });
const choices = () => [...category().options].map((option) => option.text);

afterEach(() => {
  cleanup();
  mocks.list.mockReset();
  mocks.selection = null;
});

describe('tax categories', () => {
  it('are the ones the tax rates and the products use, each once, after exempt', async () => {
    answer({ Ungrouped: 90, food: 4, Books: 2, Exempt: 1 }, { Ungrouped: 1, Food: 1, Tobacco: 1 });
    expect((await readTaxCategories()).map((o) => o.value)).toEqual([
      'exempt',
      'Books',
      'Food',
      'Tobacco',
    ]);
    answer({ Books: 2 }, null);
    expect((await readTaxCategories()).map((o) => o.value)).toEqual(['exempt', 'Books']);
    mocks.list.mockRejectedValueOnce(new ErpApiError('Server down', 500));
    await expect(readTaxCategories()).rejects.toThrow('Server down');
  });

  it('are offered in the product form, which saves the category and the rate', async () => {
    mocks.selection = { tenantId: 't1', companyId: 'c1' };
    answer({}, { Food: 1 });
    const { save, submit } = openForm(null);
    await waitFor(() => {
      fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), {
        target: { value: `Rice ${Math.random()}` },
      });
      expect(choices()).toEqual(['—', 'Exempt (no tax)', 'Food', 'Other…']);
    });
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), { target: { value: 'Rice' } });
    fireEvent.change(category(), { target: { value: 'Food' } });
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Tax rate' }), {
      target: { value: '0' },
    });
    submit();
    expect(save.mock.calls[0]?.[0]).toMatchObject({
      name: 'Rice',
      tax_category: 'Food',
      tax_rate: 0,
    });
  });

  it('lets a product follow the company again once its own rate is taken out', () => {
    const { save, submit } = openForm({
      id: 'p1',
      name: 'Rice',
      tax_category: 'Food',
      tax_rate: 5,
    });
    expect(category().value).toBe('Food');
    fireEvent.change(category(), { target: { value: '' } });
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Tax rate' }), {
      target: { value: '' },
    });
    submit();
    expect(save).toHaveBeenCalledWith({ tax_category: null, tax_rate: null });
    expect(mocks.list).not.toHaveBeenCalledWith('TaxRule', expect.anything());
  });
});
