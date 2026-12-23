/** @vitest-environment happy-dom */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import OrderComposerPage from './OrderComposerPage';

const { createEntity } = vi.hoisted(() => ({
  createEntity: vi
    .fn<(kind: string, record: Record<string, unknown>) => Promise<{ id: string }>>()
    .mockResolvedValue({ id: 'saved' }),
}));

const { callErpFunction, can } = vi.hoisted(() => ({
  callErpFunction: vi.fn(
    async (_name: string, payload: Record<string, unknown>): Promise<Record<string, unknown>> => ({
      // The server's price: the customer's list, the variant's own price.
      final_price:
        payload['variant_id'] === 'variant' ? '14' : payload['customer_id'] ? '11' : '12.5',
    }),
  ),
  can: vi.fn((_permission: string) => true),
}));

vi.mock('@erp-platform/api/client', () => ({
  createEntity,
  callErpFunction,
  getEntity: vi.fn(async () => ({ id: 'product', name: 'Shirt', price: 12.5 })),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key === null) return { data: undefined, error: null };
    if (key.startsWith('entity:Product:units:'))
      return {
        data: new Map([
          [
            'boxed-product|',
            { product_id: 'boxed-product', unit: 'Piece', units: [{ name: 'Box', units: 12 }] },
          ],
        ]),
        error: null,
      };
    return {
      data: {
        items:
          key === 'entity:ProductVariant:composer:sole-product'
            ? [{ id: 'variant', name: 'Blue' }]
            : key === 'entity:ProductVariant:composer:boxed-product'
              ? []
              : key.startsWith('entity:ProductVariant:')
                ? [
                    { id: 'variant', name: 'Blue' },
                    { id: 'variant-2', name: 'Red' },
                  ]
                : [],
      },
      error: null,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => can,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    entity,
    label,
    value,
    onChange,
    inputRef,
  }: {
    entity: string;
    label?: string;
    value: string;
    onChange: (id: string) => void;
    inputRef?: (input: HTMLInputElement | null) => void;
  }) =>
    entity === 'Customer' ? (
      <button type="button" aria-label="Pick customer" onClick={() => onChange('customer')}>
        Pick customer
      </button>
    ) : (
      <input
        role="combobox"
        aria-label={label}
        ref={inputRef}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    ),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

function renderComposer(path = '/') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <OrderComposerPage />
    </MemoryRouter>,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Pick customer' }));
}

afterEach(() => {
  createEntity.mockClear();
  callErpFunction.mockClear();
  can.mockImplementation(() => true);
});

describe('OrderComposerPage', () => {
  it('starts with an invoice when opened from company setup', () => {
    renderComposer('/erp/sales/compose?type=invoice');
    expect((screen.getByLabelText('Document type') as HTMLSelectElement).value).toBe('Invoice');
  });

  it.each([
    { kind: 'Quotation', button: 'Create quotation' },
    { kind: 'SalesOrder', button: 'Create sales order' },
  ])('submits only the catalog and pricing fields supported by $kind', async ({ kind, button }) => {
    renderComposer();
    fireEvent.change(screen.getByLabelText('Document type'), { target: { value: kind } });
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: button });
    expect(submit.disabled).toBe(true);
    expect(screen.queryByRole('option', { name: 'Custom item…' })).toBeNull();
    expect(screen.queryByLabelText('Tax (%)')).toBeNull();

    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'product' },
    });
    const price = screen.getByLabelText<HTMLInputElement>('Unit price');
    await waitFor(() => expect(price.value).toBe('11'));
    const variant = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Variant' });
    expect(variant.required).toBe(true);
    expect(variant.value).toBe('');
    fireEvent.change(variant, { target: { value: 'variant' } });
    await waitFor(() => expect(price.value).toBe('14'));
    expect(callErpFunction).toHaveBeenLastCalledWith(
      'resolvePrice',
      expect.objectContaining({
        product_id: 'product',
        variant_id: 'variant',
        customer_id: 'customer',
      }),
    );
    fireEvent.change(screen.getByLabelText('Description'), { target: { value: 'Blue shirt' } });
    fireEvent.click(submit);

    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity.mock.lastCall).toEqual([
      kind,
      expect.objectContaining({
        customer_id: 'customer',
        discount_amount: 0,
        items: [
          {
            product_id: 'product',
            product_variant_id: 'variant',
            product_name: 'Blue shirt',
            quantity: 1,
            unit_price: 14,
          },
        ],
      }),
    ]);
    expect(createEntity.mock.lastCall?.[1]).not.toHaveProperty('tax_amount');
    expect(createEntity.mock.lastCall?.[1]).not.toHaveProperty('total');
    if (kind === 'SalesOrder') {
      expect(createEntity.mock.lastCall?.[1]).not.toHaveProperty('currency');
    } else {
      expect(createEntity.mock.lastCall?.[1]).toHaveProperty('currency', 'USD');
    }
  });

  it('sells a line in packs at the price of a pack', async () => {
    renderComposer();
    fireEvent.change(screen.getByLabelText('Document type'), { target: { value: 'Quotation' } });
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'boxed-product' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Unit of line 1' }), {
      target: { value: 'Box' },
    });
    fireEvent.change(await screen.findByLabelText('Price of one Box'), {
      target: { value: '100' },
    });
    fireEvent.change(screen.getByRole('spinbutton', { name: /^Qty/ }), {
      target: { value: '2' },
    });
    fireEvent.change(screen.getByLabelText('Description'), { target: { value: 'Cola' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create quotation' }));
    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity.mock.lastCall?.[1]).toMatchObject({
      items: [
        {
          product_id: 'boxed-product',
          quantity: 24,
          unit_of_measure: 'Box',
          pack_quantity: 2,
          pack_price: 100,
        },
      ],
    });
  });

  it('keeps a decimal as it is typed, and takes the server price on a product pick', async () => {
    renderComposer();
    const price = screen.getByLabelText<HTMLInputElement>('Unit price');
    for (const typed of ['1', '10', '10.0', '10.05']) {
      fireEvent.change(price, { target: { value: typed } });
      expect(price.value).toBe(typed);
    }
    const qty = screen.getByLabelText<HTMLInputElement>(/^Qty/);
    fireEvent.change(qty, { target: { value: '2.50' } });
    expect(qty.value).toBe('2.50');

    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'product' },
    });
    await waitFor(() => expect(price.value).toBe('11'));
    fireEvent.change(price, { target: { value: '10.05' } });
    fireEvent.change(screen.getByRole('combobox', { name: 'Variant' }), {
      target: { value: 'variant' },
    });
    // A typed price stands: the variant's new quote does not replace it.
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenLastCalledWith(
        'resolvePrice',
        expect.objectContaining({ variant_id: 'variant' }),
      ),
    );
    expect(price.value).toBe('10.05');
    fireEvent.click(screen.getByRole('button', { name: 'Create quotation' }));

    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity.mock.lastCall?.[1]).toMatchObject({
      items: [{ quantity: 2.5, unit_price: 10.05 }],
    });
  });

  it('says why it cannot create the document yet', () => {
    renderComposer();
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: 'Create quotation' });
    expect(submit.disabled).toBe(true);
    expect(
      document.getElementById(submit.getAttribute('aria-describedby') ?? '')?.textContent,
    ).toBe('Pick a product on every line to create it.');
  });

  it('warns before the tab closes only once the draft holds something', () => {
    const leaving = () => {
      const event = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(event);
      return event.defaultPrevented;
    };
    render(
      <MemoryRouter>
        <OrderComposerPage />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByLabelText('Document type'), { target: { value: 'Invoice' } });
    expect(leaving()).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Pick customer' }));
    expect(leaving()).toBe(true);
  });

  it('moves focus to the new line, and to the next one after a removal', () => {
    renderComposer();
    fireEvent.click(screen.getByRole('button', { name: 'Add line' }));
    const products = screen.getAllByRole('combobox', { name: 'Product' });
    expect(products).toHaveLength(2);
    expect(document.activeElement).toBe(products[1]);
    fireEvent.click(screen.getByRole('button', { name: 'Remove line 1' }));
    const [left] = screen.getAllByRole('combobox', { name: 'Product' });
    expect(document.activeElement).toBe(left);
  });

  it('keeps a description-only invoice available', async () => {
    renderComposer();
    fireEvent.change(screen.getByLabelText('Document type'), { target: { value: 'Invoice' } });
    expect(screen.getByText('Leave empty for a custom item.')).toBeTruthy();
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: 'Create invoice' });
    expect(submit.disabled).toBe(true);
    const description = screen.getByRole<HTMLInputElement>('textbox', { name: 'Description' });
    expect(description.getAttribute('aria-required')).toBe('true');
    fireEvent.change(description, { target: { value: 'Consulting' } });
    fireEvent.click(submit);

    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity).toHaveBeenCalledWith(
      'Invoice',
      expect.objectContaining({
        discount: 0,
        items: [expect.objectContaining({ description: 'Consulting' })],
      }),
    );
  });

  it('uses the catalog name on an invoice line when no description was entered', async () => {
    renderComposer();
    fireEvent.change(screen.getByLabelText('Document type'), { target: { value: 'Invoice' } });
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'product' },
    });
    await waitFor(() =>
      expect(screen.getByLabelText<HTMLInputElement>('Unit price').value).toBe('11'),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Create invoice' }));

    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity).toHaveBeenCalledWith(
      'Invoice',
      expect.objectContaining({
        items: [expect.objectContaining({ product_id: 'product', description: 'Shirt' })],
      }),
    );
  });

  it('auto-selects the sole active variant and quotes its price', async () => {
    renderComposer();
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'sole-product' },
    });
    const variant = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Variant' });
    await waitFor(() => expect(variant.value).toBe('variant'));
    await waitFor(() =>
      expect(screen.getByLabelText<HTMLInputElement>('Unit price').value).toBe('14'),
    );
  });

  it('says so instead of offering a form the server would refuse', () => {
    can.mockImplementation(() => false);
    render(
      <MemoryRouter>
        <OrderComposerPage />
      </MemoryRouter>,
    );
    expect(screen.getByText(/cannot create quotations, sales orders, or invoices/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Create / })).toBeNull();
  });
});
