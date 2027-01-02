/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { resetTemplateLibrariesForTests, templateLibrary } from '@/lib/templates';
import { addDays, localIsoDay, monthEnd } from '@erp/kit/days';
import OrderComposerPage from './OrderComposerPage';

const { createEntity } = vi.hoisted(() => ({
  createEntity: vi
    .fn<(kind: string, record: Record<string, unknown>, key?: string) => Promise<{ id: string }>>()
    .mockResolvedValue({ id: 'saved' }),
}));

const { updateEntity, saved } = vi.hoisted(() => ({
  updateEntity: vi.fn(async (_kind: string, id: string, _patch: unknown, _seen?: string) => ({
    id,
  })),
  saved: { record: null as Record<string, unknown> | null },
}));

const companyRead = vi.hoisted(() => ({ failed: false, reload: vi.fn() }));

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
  updateEntity,
  callErpFunction,
  getEntity: vi.fn(async () => ({ id: 'product', name: 'Shirt', price: 12.5 })),
}));
vi.mock('@erp/components/useReviewResource', () => ({
  useReviewResource: (key: string | null) => {
    if (key?.startsWith('entity:Company:'))
      return companyRead.failed
        ? { data: undefined, loading: false, error: 'Server down.', reload: companyRead.reload }
        : { data: { settings: { document_currencies: ['EUR'] } }, loading: false, error: null };
    return { data: saved.record ?? undefined, loading: false, error: null, reload: vi.fn() };
  },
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
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => can,
  useErpCompany: () => ({ id: 'company', currency: 'USD' }),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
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
      <button
        tabIndex={0}
        type="button"
        aria-label="Pick customer"
        onClick={() => onChange('customer')}
      >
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
  updateEntity.mockClear();
  saved.record = null;
  companyRead.failed = false;
  localStorage.clear();
  resetTemplateLibrariesForTests();
  callErpFunction.mockClear();
  can.mockImplementation(() => true);
});

describe('templates of a sales document', () => {
  const pick = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

  it('starts an invoice with its line in words, and keeps what was typed', async () => {
    renderComposer('/erp/sales/compose?type=invoice');
    fireEvent.change(screen.getByLabelText('Notes'), { target: { value: 'Thank you' } });
    pick('Deposit invoice');
    expect(screen.getByLabelText<HTMLInputElement>(/^Description/).value).toBe(
      'Deposit to book the work',
    );
    expect(screen.getByLabelText<HTMLTextAreaElement>('Notes').value).toBe('Thank you');
    expect(screen.getByText(/Kept what you typed in Notes/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Unit price'), { target: { value: '250' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create invoice' }));
    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity.mock.lastCall?.[1]).toMatchObject({
      customer_id: 'customer',
      notes: 'Thank you',
      items: [{ description: 'Deposit to book the work', quantity: 1, unit_price: 250 }],
    });
    // The customer's own terms decide.
    expect(createEntity.mock.lastCall?.[1]).not.toHaveProperty('payment_terms');
  });

  it('switches to the document a template is for', () => {
    renderComposer('/erp/sales/compose?type=invoice');
    fireEvent.click(screen.getByRole('button', { name: /^See all/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Wholesale order' }));
    expect(screen.getByLabelText<HTMLSelectElement>('Document type').value).toBe('SalesOrder');
    expect(screen.getByLabelText<HTMLSelectElement>(/^Payment terms/).value).toBe('');
  });

  it('leaves out documents the role cannot create', () => {
    can.mockImplementation((permission: string) => permission === 'invoices:create');
    renderComposer('/erp/sales/compose?type=invoice');
    fireEvent.click(screen.getByRole('button', { name: /^See all/ }));
    expect(screen.queryByRole('button', { name: 'Wholesale order' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Training session' })).toBeTruthy();
  });

  it('keeps the lines and terms without prices, and brings a product back at today’s price', async () => {
    renderComposer('/erp/sales/compose?type=quote');
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'product' },
    });
    await waitFor(() =>
      expect(screen.getByLabelText<HTMLInputElement>('Unit price').value).toBe('11'),
    );
    fireEvent.change(screen.getByLabelText('Unit price'), { target: { value: '7' } });
    fireEvent.change(screen.getByLabelText('Terms'), { target: { value: 'Pay on delivery' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save as template (whole quotation)' }));
    fireEvent.change(screen.getByRole('textbox', { name: /^Name/ }), {
      target: { value: 'Usual shirt' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save template' }));
    const [own] = templateLibrary('erp', 'order-composer').getState().items;
    expect(own?.payload).toEqual({
      '@company': 'company',
      kinds: ['Quotation', 'SalesOrder', 'Invoice'],
      terms: 'Pay on delivery',
      lines: [{ productId: 'product', productName: 'Shirt', quantity: 1 }],
    });

    cleanup();
    renderComposer('/erp/sales/compose?type=quote');
    pick('Usual shirt');
    await waitFor(() =>
      expect(screen.getByLabelText<HTMLInputElement>('Unit price').value).toBe('11'),
    );
    expect(screen.getByLabelText<HTMLTextAreaElement>('Terms').value).toBe('Pay on delivery');
  });
});

describe('OrderComposerPage', () => {
  it('duplicates the chosen line with its own quote, then restores a removed line', async () => {
    renderComposer('/erp/sales/compose?type=order');
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'boxed-product' },
    });
    await waitFor(() => expect(screen.getByLabelText('Unit price')).toHaveProperty('value', '11'));
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate line 1' }));
    expect(screen.getAllByRole('combobox', { name: 'Product' })).toHaveLength(2);
    await waitFor(() =>
      expect(screen.getAllByLabelText('Unit price')[1]).toHaveProperty('value', '11'),
    );
    fireEvent.change(screen.getAllByLabelText('Description')[1]!, {
      target: { value: 'Second line' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Remove line 2' }));
    expect(screen.queryByDisplayValue('Second line')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Undo remove' }));
    expect(screen.getByDisplayValue('Second line')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Undo remove' })).toBeNull();
  });

  it('restores the quoted price and requires entry after switching currency', async () => {
    renderComposer('/erp/sales/compose?type=quote');
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'boxed-product' },
    });
    const price = screen.getByLabelText<HTMLInputElement>('Unit price');
    await waitFor(() => expect(price.value).toBe('11'));
    fireEvent.change(price, { target: { value: '9' } });
    fireEvent.click(screen.getByRole('button', { name: 'Use list price' }));
    await waitFor(() => expect(price.value).toBe('11'));
    fireEvent.change(screen.getByLabelText(/^Currency/), { target: { value: 'EUR' } });
    const submit = screen.getByRole('button', { name: 'Create quotation' });
    expect(submit).toHaveProperty('disabled', true);
    fireEvent.submit(submit.closest('form')!);
    expect(createEntity).not.toHaveBeenCalled();
    fireEvent.change(price, { target: { value: '10' } });
    expect(submit).toHaveProperty('disabled', false);
    fireEvent.change(screen.getByLabelText('Discount amount'), { target: { value: '11' } });
    expect(submit).toHaveProperty('disabled', true);
    fireEvent.change(screen.getByLabelText('Discount amount'), { target: { value: '2' } });
    expect(screen.getByText('Before tax').nextElementSibling?.textContent).toContain('8.00');
    expect(submit).toHaveProperty('disabled', false);
  });

  it('sets quotation validity from the company calendar, warns on past dates and restores the default', () => {
    renderComposer();
    const today = localIsoDay();
    const expiry = screen.getByLabelText<HTMLInputElement>(/^Valid until/);
    fireEvent.click(screen.getByRole('button', { name: '14 days' }));
    expect(expiry.value).toBe(addDays(today, 14));
    expect(screen.getByText('Expires in 14 days.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Month end' }));
    expect(expiry.value).toBe(monthEnd(today));
    fireEvent.change(expiry, { target: { value: addDays(today, -1) } });
    expect(screen.getByText('This quotation would already be expired.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Use default' }));
    expect(expiry.value).toBe('');
    fireEvent.change(screen.getByLabelText('Document type'), { target: { value: 'SalesOrder' } });
    expect(screen.queryByRole('group', { name: 'Quotation validity' })).toBeNull();
  });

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
    expect(submit.disabled).toBe(true);
    fireEvent.submit(submit.closest('form')!);
    expect(createEntity).not.toHaveBeenCalled();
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
      expect.any(String),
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

  it('waits for the latest price before saving a product line', async () => {
    let resolvePrice!: (price: Record<string, unknown>) => void;
    const latest = new Promise<Record<string, unknown>>((resolve) => {
      resolvePrice = resolve;
    });
    callErpFunction.mockResolvedValueOnce({ final_price: '10' }).mockReturnValueOnce(latest);
    renderComposer();
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: 'Create quotation' });
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'boxed-product' },
    });
    fireEvent.change(screen.getByRole('spinbutton', { name: /^Qty/ }), { target: { value: '2' } });
    expect(submit.disabled).toBe(true);
    fireEvent.submit(submit.closest('form')!);
    expect(createEntity).not.toHaveBeenCalled();
    resolvePrice({ final_price: '15' });
    await waitFor(() => expect(submit.disabled).toBe(false));
    fireEvent.click(submit);
    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity.mock.lastCall?.[1]).toMatchObject({
      items: [{ quantity: 2, unit_price: 15 }],
    });
  });

  it('requires a manual price when the catalog price could not be loaded', async () => {
    callErpFunction.mockRejectedValueOnce(new Error('Price unavailable'));
    renderComposer();
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'boxed-product' },
    });
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: 'Create quotation' });
    await screen.findByText(/Enter a price for each product/);
    expect(submit.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText('Unit price'), { target: { value: '9' } });
    expect(submit.disabled).toBe(false);
    fireEvent.click(submit);
    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity.mock.lastCall?.[1]).toMatchObject({ items: [{ unit_price: 9 }] });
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

  it('does not pick a currency for a new invoice when the company could not be read', () => {
    companyRead.failed = true;
    renderComposer('/erp/sales/compose?type=invoice');
    fireEvent.change(screen.getByRole('textbox', { name: 'Description' }), {
      target: { value: 'Consulting' },
    });
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: 'Create invoice' });
    expect(submit.disabled).toBe(true);
    expect(screen.getByText(/currencies must load before you create it/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(companyRead.reload).toHaveBeenCalledOnce();

    fireEvent.change(screen.getByLabelText('Document type'), { target: { value: 'SalesOrder' } });
    expect(screen.queryByText(/currencies must load/)).toBeNull();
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
      expect.any(String),
    );
  });

  it('sends the same key again when the answer to a create was lost', async () => {
    renderComposer();
    fireEvent.change(screen.getByLabelText('Document type'), { target: { value: 'Invoice' } });
    fireEvent.change(screen.getByRole('textbox', { name: 'Description' }), {
      target: { value: 'Consulting' },
    });
    createEntity.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: 'Create invoice' });
    fireEvent.click(submit);
    expect((await screen.findByRole('alert')).textContent).toBeTruthy();
    fireEvent.click(submit);
    await waitFor(() => expect(createEntity).toHaveBeenCalledTimes(2));
    const keys = createEntity.mock.calls.map(([, , key]) => key);
    expect(keys[0]).toEqual(expect.any(String));
    expect(keys[1]).toBe(keys[0]);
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
    fireEvent.change(screen.getByRole('combobox', { name: 'Variant' }), {
      target: { value: 'variant' },
    });
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: 'Create invoice' });
    await waitFor(() => expect(submit.disabled).toBe(false));
    fireEvent.click(submit);

    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity).toHaveBeenCalledWith(
      'Invoice',
      expect.objectContaining({
        items: [
          expect.objectContaining({
            product_id: 'product',
            variant_id: 'variant',
            description: 'Shirt',
          }),
        ],
      }),
      expect.any(String),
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

  it('prices a line discount and sends the fields a sales order can hold', async () => {
    renderComposer('/erp/sales/compose?type=order');
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'sole-product' },
    });
    await waitFor(() =>
      expect(screen.getByLabelText<HTMLInputElement>('Unit price').value).toBe('14'),
    );
    fireEvent.change(screen.getByLabelText('Discount'), { target: { value: '50' } });
    expect(screen.getByLabelText('Amount').textContent).toContain('7.00');
    fireEvent.change(screen.getByLabelText('Deliver by'), { target: { value: '2026-12-30' } });
    fireEvent.change(screen.getByLabelText(/^Payment terms/), { target: { value: 'net_15' } });
    fireEvent.change(screen.getByRole('combobox', { name: 'Ship-from warehouse' }), {
      target: { value: 'w1' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Create sales order' }));
    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity.mock.lastCall?.[1]).toMatchObject({
      delivery_date: '2026-12-30',
      payment_terms: 'net_15',
      warehouse_id: 'w1',
      items: [{ discount: 50, discount_type: 'percent' }],
    });
    // Left empty: the server's own defaults decide.
    expect(createEntity.mock.lastCall?.[1]).not.toHaveProperty('sales_rep_id');
  });

  it('writes a quotation in another allowed currency at the prices typed', async () => {
    renderComposer();
    fireEvent.change(screen.getByLabelText(/^Currency/), { target: { value: 'EUR' } });
    expect(screen.getByText('Type the prices in EUR: price lists are in USD.')).toBeTruthy();
    callErpFunction.mockClear();
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'sole-product' },
    });
    fireEvent.change(screen.getByLabelText('Unit price'), { target: { value: '9' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create quotation' }));
    await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
    expect(createEntity.mock.lastCall?.[1]).toMatchObject({
      currency: 'EUR',
      items: [{ unit_price: 9 }],
    });
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('resets currency and requotes when switching from a foreign-currency quotation to a sales order', async () => {
    renderComposer();
    fireEvent.change(screen.getByLabelText(/^Currency/), { target: { value: 'EUR' } });
    callErpFunction.mockClear();
    fireEvent.change(screen.getByRole('combobox', { name: 'Product' }), {
      target: { value: 'sole-product' },
    });
    expect(callErpFunction).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText('Document type'), { target: { value: 'SalesOrder' } });
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith(
        'resolvePrice',
        expect.objectContaining({ product_id: 'sole-product' }),
      ),
    );
    await waitFor(() =>
      expect(screen.getByLabelText<HTMLInputElement>('Unit price').value).toBe('14'),
    );
    expect(screen.getByLabelText('Amount').textContent).toContain('$14.00');
    expect(screen.queryByLabelText(/^Currency/)).toBeNull();
  });

  describe('a saved document', () => {
    const order = {
      id: 'so1',
      status: 'pending',
      order_number: 'SO-1',
      customer_id: 'customer',
      updated_at: '2026-12-22T10:00:00Z',
      items: [{ product_id: 'sole-product', product_name: 'Shirt', quantity: 2, unit_price: 9 }],
    };
    const open = (path: string) =>
      render(
        <MemoryRouter initialEntries={[path]}>
          <OrderComposerPage />
        </MemoryRouter>,
      );

    it('saves only what changed, naming the version it was read at', async () => {
      saved.record = { ...order, items: [{ ...order.items[0], product_variant_id: 'variant' }] };
      open('/erp/sales/compose?type=order&id=so1');
      const save = screen.getByRole<HTMLButtonElement>('button', { name: 'Save sales order' });
      expect(save.disabled).toBe(true);
      expect(screen.queryByLabelText('Document type')).toBeNull();
      fireEvent.change(screen.getByLabelText('Deliver by'), { target: { value: '2026-12-31' } });
      fireEvent.click(save);
      await waitFor(() => expect(updateEntity).toHaveBeenCalledOnce());
      expect(updateEntity).toHaveBeenCalledWith(
        'SalesOrder',
        'so1',
        { delivery_date: '2026-12-31' },
        '2026-12-22T10:00:00Z',
      );
      expect(createEntity).not.toHaveBeenCalled();
    });

    it('keeps what was typed when someone else saved it first, and offers their version', async () => {
      saved.record = { ...order, items: [{ ...order.items[0], product_variant_id: 'variant' }] };
      updateEntity.mockRejectedValueOnce(Object.assign(new Error('stale'), { status: 412 }));
      open('/erp/sales/compose?type=order&id=so1');
      fireEvent.change(screen.getByLabelText('Notes'), { target: { value: 'Mine' } });
      fireEvent.click(screen.getByRole('button', { name: 'Save sales order' }));
      expect((await screen.findByRole('alert')).textContent).toContain(
        'Someone else changed this sales order while you were editing.',
      );
      expect(screen.getByLabelText<HTMLTextAreaElement>('Notes').value).toBe('Mine');
      saved.record = { ...saved.record, notes: 'Theirs', updated_at: '2026-12-22T11:00:00Z' };
      fireEvent.click(screen.getByRole('button', { name: 'Load the saved version' }));
      expect(screen.getByLabelText<HTMLTextAreaElement>('Notes').value).toBe('Theirs');
      expect(screen.queryByRole('alert')).toBeNull();
    });

    it('starts a copy as a new document', async () => {
      saved.record = {
        ...order,
        status: 'invoiced',
        delivery_date: '2026-12-01',
        items: [{ ...order.items[0], product_variant_id: 'variant' }],
      };
      open('/erp/sales/compose?type=order&copy=so1');
      fireEvent.click(screen.getByRole('button', { name: 'Create sales order' }));
      await waitFor(() => expect(createEntity).toHaveBeenCalledOnce());
      expect(createEntity.mock.lastCall?.[1]).toMatchObject({
        customer_id: 'customer',
        items: [{ product_id: 'sole-product', quantity: 2, unit_price: 9 }],
      });
      expect(createEntity.mock.lastCall?.[1]).not.toHaveProperty('delivery_date');
      expect(updateEntity).not.toHaveBeenCalled();
    });

    it('only shows the lines of an invoice that bills an order', () => {
      saved.record = {
        id: 'i1',
        status: 'draft',
        invoice_type: 'sales',
        sales_order_id: 'so1',
        customer_id: 'customer',
        customer_name: 'Nile Trading',
        items: [{ product_id: 'p', product_name: 'Shirt', quantity: 2, unit_price: 9 }],
      };
      open('/erp/sales/compose?type=invoice&id=i1');
      expect(screen.getByText(/come from the sales order/)).toBeTruthy();
      expect(screen.getByDisplayValue('Nile Trading')).toBeTruthy();
      expect(screen.queryByRole('button', { name: 'Add line' })).toBeNull();
      expect(screen.queryByLabelText('Discount amount')).toBeNull();
      expect(screen.getByLabelText(/^Due date/)).toBeTruthy();
    });

    it('says a confirmed order can no longer be edited', () => {
      saved.record = { ...order, status: 'confirmed' };
      open('/erp/sales/compose?type=order&id=so1');
      expect(screen.getByText('This sales order can no longer be edited')).toBeTruthy();
      expect(screen.queryByRole('button', { name: /^Save/ })).toBeNull();
    });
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
