/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  createEntity: vi.fn(),
  updateEntity: vi.fn(),
  attributes: null as Record<string, unknown>[] | null,
}));

const answers: Record<string, () => unknown> = {
  'entity:Product:catalog-generate:plain': () => ({
    id: 'plain',
    name: 'Mug',
    sku: 'MUG',
    price: 8,
    product_type: 'standard',
    updated_at: '2026-12-01T00:00:00Z',
  }),
  'entity:ProductVariant:catalog-generate:plain': () => ({ items: [], total: 0 }),
  'entity:Product:catalog-generate:p1': () => ({
    id: 'p1',
    name: 'Linen shirt',
    sku: 'LS',
    price: 40,
    product_type: 'variant',
  }),
  'entity:Product:catalog-generate:gone': () => null,
  'entity:ProductVariant:catalog-generate:p1': () => ({ items: [], total: 0 }),
  'entity:ProductAttribute:catalog-generate': () => ({
    items: mocks.attributes ?? [
      { id: 'a1', attribute_name: 'Size', use_in_variants: true, values: ['S', 'M', 'L'] },
    ],
    total: 1,
  }),
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const name = Object.keys(answers).find((prefix) => key?.startsWith(prefix));
    return {
      data: name ? answers[name]?.() : undefined,
      error: null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: name ? Date.now() : null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  createEntity: mocks.createEntity,
  listEntities: vi.fn(),
  updateEntity: mocks.updateEntity,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.push }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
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

import VariantGeneratorPage from './VariantGeneratorPage';

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderGenerator(entry = '/erp/catalog/generate-variants?product=p1') {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <VariantGeneratorPage />
      <Where />
    </MemoryRouter>,
  );
}

const location = () => screen.getByRole('status', { name: 'Location' }).textContent;

afterEach(() => {
  cleanup();
  mocks.push.mockReset();
  mocks.createEntity.mockReset();
  mocks.updateEntity.mockReset();
  mocks.attributes = null;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('VariantGeneratorPage', () => {
  it('combines the picked values into the variants to create', () => {
    renderGenerator();
    const size = screen.getByRole('group', { name: 'Size' });
    fireEvent.click(within(size).getByRole('button', { name: 'S' }));
    fireEvent.click(within(size).getByRole('button', { name: 'M' }));
    expect(screen.getByRole('button', { name: 'Create 2 variants' })).toBeTruthy();
  });

  it('asks before leaving with values picked, and leaves at once without', () => {
    renderGenerator();
    fireEvent.click(screen.getByRole('link', { name: 'Back to the product' }));
    expect(location()).toBe('/erp/catalog/products/p1?tab=variants');
    cleanup();

    renderGenerator();
    const size = screen.getByRole('group', { name: 'Size' });
    fireEvent.click(within(size).getByRole('button', { name: 'L' }));
    fireEvent.click(screen.getByRole('link', { name: 'Back to the product' }));
    expect(location()).toBe('/erp/catalog/generate-variants?product=p1');
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(location()).toBe('/erp/catalog/products/p1?tab=variants');
  });

  it('asks before leaving an option or value that is typed but not yet added', () => {
    renderGenerator();
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), {
      target: { value: 'Material' },
    });
    fireEvent.click(screen.getByRole('link', { name: 'Back to the product' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    expect(location()).toBe('/erp/catalog/generate-variants?product=p1');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), { target: { value: ' ' } });
    fireEvent.change(screen.getByRole('textbox', { name: 'Another Size value' }), {
      target: { value: 'XL' },
    });
    fireEvent.click(screen.getByRole('link', { name: 'Back to the product' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Another Size value' }), {
      target: { value: '' },
    });
    fireEvent.click(screen.getByRole('link', { name: 'Back to the product' }));
    expect(location()).toBe('/erp/catalog/products/p1?tab=variants');
  });

  it('moves focus to the option now in its place after one is removed', async () => {
    renderGenerator();
    const template = screen.getByRole('combobox', { name: 'From a template' });
    fireEvent.change(template, { target: { value: 'color' } });
    fireEvent.change(template, { target: { value: 'shoe_eu' } });
    const remove = screen.getByRole('button', { name: 'Remove Colour' });
    remove.focus();
    fireEvent.click(remove);
    expect(screen.queryByRole('group', { name: 'Colour' })).toBeNull();
    await waitFor(() =>
      expect(
        screen.getByRole('group', { name: 'Shoe size (EU)' }).contains(document.activeElement),
      ).toBe(true),
    );
  });

  it('asks before dropping the picks to choose another product', () => {
    renderGenerator('/erp/catalog/generate-variants?product=gone');
    expect(screen.getByText('This product was not found')).toBeTruthy();
    const size = screen.getByRole('group', { name: 'Size' });
    fireEvent.click(within(size).getByRole('button', { name: 'S' }));
    fireEvent.click(screen.getByRole('button', { name: 'Pick a product' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    expect(location()).toBe('/erp/catalog/generate-variants?product=gone');
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(location()).toBe('/erp/catalog/generate-variants');
  });

  it('flags a negative extra, and refuses an own price of 0 or less', () => {
    renderGenerator();
    fireEvent.click(
      within(screen.getByRole('group', { name: 'Size' })).getByRole('button', { name: 'S' }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Price + extra' }));
    const extra = screen.getByRole('spinbutton', { name: /Extra over the product price/ });
    fireEvent.change(extra, { target: { value: '-3' } });
    expect(extra.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Enter an amount of 0 or more.')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Own price' }));
    const price = screen.getByRole('spinbutton', { name: /Price of each/ });
    expect(price.getAttribute('aria-required')).toBe('true');
    fireEvent.change(price, { target: { value: '0' } });
    expect(price.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Enter a price above 0.')).toBeTruthy();
    const create = screen.getByRole('button', { name: 'Create 1 variant' }) as HTMLButtonElement;
    expect(create.disabled).toBe(true);
    fireEvent.change(price, { target: { value: '12' } });
    expect(create.disabled).toBe(false);
  });

  it('refuses values from two attributes with the same name', () => {
    mocks.attributes = [
      { id: 'a1', attribute_name: 'Size', use_in_variants: true, values: ['S', 'M'] },
      { id: 'a2', attribute_name: 'size', use_in_variants: true, values: ['L'] },
    ];
    renderGenerator();
    const [first, second] = screen.getAllByRole('group', { name: /^size$/i });
    fireEvent.click(within(first!).getByRole('button', { name: 'S' }));
    expect(screen.getByRole('button', { name: 'Create 1 variant' })).toBeTruthy();
    fireEvent.click(within(second!).getByRole('button', { name: 'L' }));
    expect(
      screen.getByText('Two attributes are called size. Pick values from only one of them.'),
    ).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Create [1-9]/ })).toBeNull();
  });

  it('warns when the variants are made but the product cannot be marked as having them', async () => {
    mocks.createEntity.mockResolvedValue({ id: 'v1' });
    mocks.updateEntity.mockRejectedValue(new Error('Someone else changed this product.'));
    renderGenerator('/erp/catalog/generate-variants?product=plain');
    fireEvent.click(
      within(screen.getByRole('group', { name: 'Size' })).getByRole('button', { name: 'M' }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Create 1 variant' }));
    await waitFor(() =>
      expect(mocks.push).toHaveBeenCalledWith(
        expect.stringContaining('could not be marked “Has variants”. Someone else changed'),
        'warn',
      ),
    );
    expect(mocks.updateEntity).toHaveBeenCalledWith(
      'Product',
      'plain',
      { product_type: 'variant' },
      '2026-12-01T00:00:00Z',
    );
  });

  it('asks which product when none is in the link', () => {
    renderGenerator('/erp/catalog/generate-variants');
    fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
      target: { value: 'p1' },
    });
    expect(location()).toBe('/erp/catalog/generate-variants?product=p1');
  });
});
