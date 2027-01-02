/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({ call: vi.fn(), list: vi.fn(), denied: new Set<string>() }));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: api.call,
  listEntities: api.list,
  fetchEntitiesById: vi.fn(async () => []),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !api.denied.has(permission),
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

import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ProductPartsTab } from './ProductPartsTab';

const tea = {
  product_id: 'tea',
  variant_id: '',
  name: 'Tea',
  sku: 'T',
  unit_of_measure: 'pack',
  quantity: 2,
  unit_cost: 2,
  tracks_batches: false,
  tracks_serials: false,
  problem: '',
};
let parts: Record<string, unknown>;
let supply: Record<string, unknown>[];
let sizes: Record<string, unknown>[];
const saves = () => api.call.mock.calls.filter(([name]) => name === 'setProductComponents');

beforeEach(() => {
  invalidateErpResources('product-part');
  api.denied.clear();
  parts = {
    product_id: 'box',
    bundle: true,
    lists: [{ variant_id: '', unit_cost: 4, components: [tea] }],
    part_of: [],
  };
  supply = [
    {
      product_id: 'box',
      variant_id: '',
      warehouse_id: 'w1',
      warehouse_name: 'Shop',
      available: 5,
      limited_by: 'Tea',
      problem: '',
    },
  ];
  sizes = [];
  api.call
    .mockReset()
    .mockImplementation(async (name: string) =>
      name === 'getProductComponents'
        ? parts
        : name === 'getProductSupply'
          ? { items: supply }
          : {},
    );
  api.list
    .mockReset()
    .mockImplementation(
      async (_entity: string, query: { filter: { product_id: { $in: string[] } } }) => ({
        items: sizes.filter((size) =>
          query.filter.product_id.$in.includes(String(size['product_id'])),
        ),
      }),
    );
});
afterEach(cleanup);

const open = (product: Record<string, unknown> = {}) =>
  render(
    <MemoryRouter>
      <ProductPartsTab
        product={{ id: 'box', name: 'Gift box', product_type: 'bundle', price: 20, ...product }}
        currency="USD"
        showStock
      />
    </MemoryRouter>,
  );

describe('ProductPartsTab', () => {
  it('shows what a bundle is made of, what that costs, and how many can be sold', async () => {
    open();
    expect(
      await screen.findByText(/The parts of one cost \$4\.00; it sells at \$20\.00/),
    ).toBeTruthy();
    expect(screen.getByText('5 can be sold, then Tea runs out')).toBeTruthy();
    expect((screen.getByRole('button', { name: 'Save parts' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
  });

  it('leads from a product made ahead to making some of it', async () => {
    parts = { ...parts, product_id: 'set', bundle: false };
    supply = [{ ...supply[0], product_id: 'set' }];
    open({ id: 'set', name: 'Tea & mug', product_type: 'standard' });
    expect((await screen.findByRole('link', { name: 'Make some' })).getAttribute('href')).toBe(
      '/erp/inventory/make?warehouse=w1&q=Tea%20%26%20mug',
    );
  });

  it('adds a part and saves the whole list', async () => {
    open();
    fireEvent.click(await screen.findByRole('button', { name: 'Add part' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save parts' }));
    expect(await screen.findByText('Choose an item, or remove this line.')).toBeTruthy();
    expect(saves()).toHaveLength(0);
    fireEvent.change(screen.getByLabelText('Part 2 item'), { target: { value: 'mug' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save parts' }));
    await waitFor(() => expect(saves()).toHaveLength(1));
    expect(saves()[0]?.[1]).toEqual({
      product_id: 'box',
      components: [
        { product_id: 'tea', quantity: 2 },
        { product_id: 'mug', quantity: 1 },
      ],
    });
  });

  it('asks which size a part is, and says why a list was refused', async () => {
    sizes = [{ id: 's', name: 'Small', product_id: 'shirt' }];
    open();
    fireEvent.click(await screen.findByRole('button', { name: 'Add part' }));
    fireEvent.change(screen.getByLabelText('Part 2 item'), { target: { value: 'shirt' } });
    const size = await screen.findByLabelText(/Size or color/);
    fireEvent.click(screen.getByRole('button', { name: 'Save parts' }));
    expect(await screen.findByText('Choose which size or color it takes.')).toBeTruthy();
    fireEvent.change(size, { target: { value: 's' } });
    api.call.mockRejectedValueOnce(new Error('Shirt is sold by serial number.'));
    fireEvent.click(screen.getByRole('button', { name: 'Save parts' }));
    expect(await screen.findByText('Shirt is sold by serial number.')).toBeTruthy();
    expect(saves()[0]?.[1]).toMatchObject({
      components: [{}, { product_id: 'shirt', variant_id: 's' }],
    });
  });

  it('keeps a list of its own for one size', async () => {
    sizes = [{ id: 'xl', name: 'Large', product_id: 'box' }];
    open();
    fireEvent.change(await screen.findByLabelText('Parts for'), { target: { value: 'xl' } });
    expect(await screen.findByText('Large uses the product’s parts')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Add part' }));
    fireEvent.change(screen.getByLabelText('Part 1 item'), { target: { value: 'tea' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save parts' }));
    await waitFor(() =>
      expect(saves()[0]?.[1]).toMatchObject({ product_id: 'box', variant_id: 'xl' }),
    );
  });

  it('only shows the list to someone who may not change products', async () => {
    api.denied.add('product:edit');
    open();
    expect(await screen.findByText('Tea')).toBeTruthy();
    expect(screen.queryByLabelText('Part 1 item')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Add part' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Remove part 1' })).toBeNull();
  });

  it('says what went wrong when the parts cannot be read', async () => {
    api.call.mockRejectedValue(new Error('Offline'));
    open({ id: 'unread' });
    expect(await screen.findByText(/Could not load its parts/)).toBeTruthy();
  });

  it('confirms before switching variants when parts have unsaved edits', async () => {
    sizes = [{ id: 'xl', name: 'Large', product_id: 'box' }];
    open();
    fireEvent.click(await screen.findByRole('button', { name: 'Add part' }));
    const picker = screen.getByLabelText('Parts for') as HTMLSelectElement;
    fireEvent.change(picker, { target: { value: 'xl' } });
    const dialog = await screen.findByRole('alertdialog');
    fireEvent.click(dialog.querySelector('button')!);
    expect(picker.value).toBe('');
  });
});
