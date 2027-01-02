// @vitest-environment happy-dom
import type { ComponentType, ReactNode, Ref } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

type Read = { data: unknown; error: string | null; loading?: boolean };

const untracked = new Map([
  ['p1', { id: 'p1', track_serial_numbers: false, track_batches: false }],
]);

const fixtures = (): Record<string, Read> => ({
  'entity:ProductVariant:of:': { data: { items: [] }, error: null },
  'entity:Product:tracking:': { data: untracked, error: null },
  'entity:Product:cost:': { data: { id: 'p1', cost_price: 3 }, error: null },
  'entity:StockLevel:transfer:': {
    data: { items: [{ id: 'sl1', product_id: 'p1', quantity_available: 2 }], total: 1 },
    error: null,
  },
  'entity:PurchaseOrder:receivable': {
    data: {
      items: [
        { id: 'po1', order_number: 'PO-1', supplier_id: 'v1', status: 'approved' },
        { id: 'po2', order_number: 'PO-2', supplier_id: 'v1', status: 'sent' },
      ],
    },
    error: null,
  },
  'entity:PurchaseOrder:one:': {
    data: {
      id: 'po1',
      order_number: 'PO-1',
      supplier_id: 'v1',
      status: 'approved',
      currency: 'USD',
    },
    error: null,
  },
  'entity:Vendor:labels:': { data: new Map([['v1', 'Acme']]), error: null },
  'entity:PurchaseOrderItem:of:': {
    data: [
      {
        id: 'li1',
        product_id: 'p1',
        description: 'Bolt',
        quantity: 10,
        received_quantity: 4,
        unit_price: 2,
      },
    ],
    error: null,
  },
});

let reads = fixtures();
const callErpFunction = vi.fn();
const loaders = new Map<string, (signal: AbortSignal) => unknown>();

function readFor(key: string | null): Read | null {
  if (key === null) return null;
  const prefix = Object.keys(reads)
    .filter((p) => key.startsWith(p))
    .sort((a, b) => b.length - a.length)[0];
  return prefix === undefined ? null : (reads[prefix] ?? null);
}

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null, load: (signal: AbortSignal) => unknown) => {
    if (key !== null) loaders.set(key, load);
    const read = readFor(key);
    return {
      data: read?.data,
      error: read?.error ?? null,
      loading: read?.loading ?? false,
      reload: vi.fn(),
      updatedAt: read?.data ? Date.now() : null,
    };
  },
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
  listEntities: vi.fn(),
  fetchEntitiesById: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpBootstrap: () => ({ data: { enabledModules: new Set(['inventory', 'receiving']) } }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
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
      <h1>{title}</h1>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    entity,
    value,
    onChange,
    inputRef,
    ...aria
  }: {
    readonly label?: string;
    readonly entity: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
    readonly inputRef?: Ref<HTMLInputElement>;
    readonly 'aria-invalid'?: boolean;
    readonly 'aria-describedby'?: string;
  }) => (
    <input
      ref={inputRef}
      aria-label={label ?? entity}
      aria-invalid={aria['aria-invalid']}
      aria-describedby={aria['aria-describedby']}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  ),
}));
const toast = vi.hoisted(() => vi.fn());
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
}));

import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { listEntities } from '@erp-platform/api/client';
import AdjustStockPage from './AdjustStockPage';
import NewTransferPage from './NewTransferPage';
import ReceiveOrderPage from './ReceiveOrderPage';
import QuickReceivePage from './QuickReceivePage';

afterEach(() => {
  cleanup();
  reads = fixtures();
  callErpFunction.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Where() {
  const location = useLocation();
  return <output data-testid="where">{`${location.pathname}${location.search}`}</output>;
}

function show(Page: ComponentType, url: string) {
  return render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route
          path={url.split('?')[0]}
          element={
            <>
              <Page />
              <Where />
            </>
          }
        />
        <Route path="*" element={<Where />} />
      </Routes>
    </MemoryRouter>,
  );
}

const where = () => screen.getByTestId('where').textContent ?? '';
const reloadIsStopped = () => {
  const event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
};
const type = (name: string | RegExp, value: string, role = 'textbox') =>
  fireEvent.change(screen.getByRole(role, { name }), { target: { value } });
const submitForm = (inside: HTMLElement) => {
  const form = inside.closest('form') ?? inside.querySelector('form');
  if (!form) throw new Error('no form');
  fireEvent.submit(form);
};

describe('AdjustStockPage', () => {
  const fill = (quantity: string) => {
    type('Product', 'p1');
    type('Warehouse', 'w1');
    type('Reason', 'damaged', 'combobox');
    type('Quantity', quantity, 'spinbutton');
  };

  it('puts a bad quantity on its field and focuses it', async () => {
    show(AdjustStockPage, '/erp/inventory/adjust');
    fill('0');
    const quantity = screen.getByRole('spinbutton', { name: 'Quantity' });
    submitForm(quantity);
    expect(quantity.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Enter a quantity above zero.')).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(quantity));
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('opens a scoped stock adjustment and previews the on-hand balance and opening value', () => {
    reads['entity:StockLevel:adjustment:'] = {
      data: {
        items: [{ product_id: 'p1', warehouse_id: 'w1', quantity_on_hand: 8 }],
        covered: new Set(['p1']),
      },
      error: null,
    };
    show(AdjustStockPage, '/erp/inventory/adjust?product=p1&warehouse=w1&type=opening');
    expect(screen.getByRole('textbox', { name: 'Product' })).toHaveProperty('value', 'p1');
    expect(screen.getByRole('textbox', { name: 'Warehouse' })).toHaveProperty('value', 'w1');
    type('Quantity', '2', 'spinbutton');
    expect(screen.getByText('On hand 8 · After posting 10')).toBeTruthy();
    expect(screen.getByText('Opening value $6.00')).toBeTruthy();
    type('Reason', 'damaged', 'combobox');
    expect(screen.getByText('On hand 8 · After posting 6')).toBeTruthy();
  });

  it('blocks ledger precision overflow and a variant that belongs to another product', () => {
    show(AdjustStockPage, '/erp/inventory/adjust?product=p1&warehouse=w1&variant=foreign');
    type('Quantity', '1', 'spinbutton');
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    expect(screen.getByText('Choose the product variant.')).toBeTruthy();
    type('Product', 'p2');
    type('Product', 'p1');
    type('Quantity', '1.00001', 'spinbutton');
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    expect(
      screen.getByText(/up to four decimal places within the stock ledger range/),
    ).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('posts the adjustment and goes to the adjustments', async () => {
    callErpFunction.mockResolvedValue({ status: 'posted' });
    show(AdjustStockPage, '/erp/inventory/adjust');
    fill('3');
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    await waitFor(() => expect(where()).toBe('/erp/inventory/adjustments'));
    expect(callErpFunction).toHaveBeenCalledWith(
      'adjustStock',
      expect.objectContaining({ product_id: 'p1', warehouse_id: 'w1', quantity: 3 }),
    );
  });

  it('says why an adjustment waits for approval', async () => {
    callErpFunction.mockResolvedValue({
      status: 'pending_approval',
      approval_note: 'Losses over 100 need the manager.',
    });
    show(AdjustStockPage, '/erp/inventory/adjust');
    fill('3');
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    await waitFor(() => expect(where()).toBe('/erp/inventory/adjustments'));
    expect(toast).toHaveBeenCalledWith(
      'The adjustment waits in Approvals. Losses over 100 need the manager.',
      'info',
    );
  });

  it('re-reads serial numbers and batches after a stock write', async () => {
    vi.mocked(invalidateErpResources).mockClear();
    callErpFunction.mockResolvedValue({ status: 'posted' });
    show(AdjustStockPage, '/erp/inventory/adjust');
    fill('3');
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    await waitFor(() => expect(where()).toBe('/erp/inventory/adjustments'));
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:SerialNumber:');
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:Batch:');
  });

  it('asks the server for the serials available in the warehouse, past its first page', async () => {
    reads['entity:Product:tracking:'] = {
      data: new Map([['p1', { id: 'p1', track_serial_numbers: true, track_batches: false }]]),
      error: null,
    };
    reads['entity:SerialNumber:pick:'] = {
      data: { items: [{ id: 's1', serial: 'SN-1', status: 'available', warehouse_id: 'w1' }] },
      error: null,
    };
    show(AdjustStockPage, '/erp/inventory/adjust');
    type('Product', 'p1');
    type('Warehouse', 'w1');
    type('Reason', 'damaged', 'combobox');
    expect(screen.getByRole('checkbox', { name: 'SN-1' })).toBeTruthy();
    const firstPage = Array.from({ length: 200 }, (_, i) => ({ id: `s${i}` }));
    const last = { items: [{ id: 'last' }], total: 201, page: 2, size: 200, hasMore: false };
    vi.mocked(listEntities)
      .mockResolvedValueOnce({ items: firstPage, total: 201, page: 1, size: 200, hasMore: true })
      .mockResolvedValueOnce(last);
    const aborter = new AbortController();
    const read = await loaders.get('entity:SerialNumber:pick:p1::w1')?.(aborter.signal);
    expect(read).toMatchObject({ total: 201, truncated: false });
    expect((read as { items: unknown[] }).items).toHaveLength(201);
    expect(listEntities).toHaveBeenLastCalledWith(
      'SerialNumber',
      expect.objectContaining({
        page: 2,
        filter: { product_id: 'p1', warehouse_id: 'w1', status: 'available' },
      }),
    );
  });

  it('requires a variant when opening stock for a product with multiple variants', () => {
    reads['entity:ProductVariant:of:'] = {
      data: {
        items: [
          { id: 'v1', name: 'Blue' },
          { id: 'v2', name: 'Red' },
        ],
      },
      error: null,
    };
    show(AdjustStockPage, '/erp/inventory/adjust?type=opening');
    type('Product', 'p1');
    type('Warehouse', 'w1');
    type('Quantity', '2', 'spinbutton');
    const variant = screen.getByRole('combobox', { name: 'Variant' });
    submitForm(variant);
    expect(variant.getAttribute('aria-invalid')).toBe('true');
    expect(screen.queryByRole('option', { name: 'The product itself' })).toBeNull();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('does not adjust the product itself while its variants are not known', () => {
    reads['entity:ProductVariant:of:'] = { data: undefined, error: 'Server down' };
    show(AdjustStockPage, '/erp/inventory/adjust');
    fill('3');
    expect(screen.queryByRole('option', { name: 'No variants' })).toBeNull();
    expect(screen.getByText(/Could not load the variants/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('auto-selects the sole active variant for a product', async () => {
    reads['entity:ProductVariant:of:'] = {
      data: { items: [{ id: 'v1', name: 'Blue' }] },
      error: null,
    };
    show(AdjustStockPage, '/erp/inventory/adjust');
    type('Product', 'p1');
    const variant = screen.getByRole('combobox', { name: 'Variant' }) as HTMLSelectElement;
    await waitFor(() => expect(variant.value).toBe('v1'));
  });

  it('opens the checklist stock form and posts the entered valuation rate', async () => {
    callErpFunction.mockResolvedValue({ status: 'posted' });
    show(AdjustStockPage, '/erp/inventory/adjust?type=opening');
    expect((screen.getByRole('combobox', { name: 'Reason' }) as HTMLSelectElement).value).toBe(
      'opening',
    );
    type('Product', 'p1');
    type('Warehouse', 'w1');
    type('Quantity', '2', 'spinbutton');
    type('Opening unit cost', '1.1122', 'spinbutton');
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    await waitFor(() => expect(where()).toBe('/erp/inventory/adjustments'));
    expect(callErpFunction).toHaveBeenCalledWith(
      'adjustStock',
      expect.objectContaining({ adjustment_type: 'opening', quantity: 2, unit_cost: 1.1122 }),
    );
  });

  it('requires an explicit valuation for a new product without a cost and accepts free stock', async () => {
    reads['entity:Product:cost:'] = { data: { id: 'p1', cost_price: 0 }, error: null };
    callErpFunction.mockResolvedValue({ status: 'posted' });
    show(AdjustStockPage, '/erp/inventory/adjust?type=opening');
    type('Product', 'p1');
    type('Warehouse', 'w1');
    type('Quantity', '2', 'spinbutton');
    const cost = screen.getByRole('spinbutton', { name: 'Opening unit cost' });
    submitForm(cost);
    expect(cost.getAttribute('aria-invalid')).toBe('true');
    expect(callErpFunction).not.toHaveBeenCalled();
    type('Opening unit cost', '0', 'spinbutton');
    submitForm(cost);
    await waitFor(() => expect(where()).toBe('/erp/inventory/adjustments'));
    expect(callErpFunction).toHaveBeenCalledWith(
      'adjustStock',
      expect.objectContaining({ unit_cost: 0 }),
    );
  });

  it('offers a retry when the serial and batch settings cannot be read, and posts nothing', () => {
    reads['entity:Product:tracking:'] = { data: undefined, error: 'Network down' };
    show(AdjustStockPage, '/erp/inventory/adjust');
    fill('2');
    expect(
      screen.getByText('Could not load the serial and batch settings. Network down'),
    ).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Retry' })).toBeTruthy();
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    expect(
      screen.getByText('Could not check which items track serial numbers or batches.'),
    ).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('asks before Cancel drops what was entered', () => {
    show(AdjustStockPage, '/erp/inventory/adjust');
    type('Note', 'Dropped a box');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    expect(where()).toBe('/erp/inventory/adjust');
    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(where()).toBe('/erp/inventory/adjustments');
  });
});

describe('NewTransferPage', () => {
  it('filters item options without losing a selection and clears quantity when replacing it', () => {
    reads['refs:'] = {
      data: new Map([
        ['p1', 'Bolt'],
        ['p2', 'Washer'],
      ]),
      error: null,
    };
    reads['entity:StockLevel:transfer:'] = {
      data: {
        items: [
          { id: 'sl1', product_id: 'p1', quantity_available: 2 },
          { id: 'sl2', product_id: 'p2', quantity_available: 5 },
        ],
        total: 2,
      },
      error: null,
    };
    show(NewTransferPage, '/erp/inventory/new-transfer');
    type('From warehouse', 'w1');
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    type('Item 1', 'sl1', 'combobox');
    type('Quantity', '2', 'spinbutton');
    fireEvent.change(screen.getByLabelText('Search transfer items'), { target: { value: 'wash' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
    const next = screen.getByRole('combobox', { name: 'Item 2' });
    expect(within(next).queryByRole('option', { name: /Bolt/ })).toBeNull();
    expect(within(next).getByRole('option', { name: /Washer/ })).toBeTruthy();
    expect(screen.getByRole('combobox', { name: 'Item 1' })).toHaveProperty('value', 'sl1');
    type('Item 1', 'sl2', 'combobox');
    expect(screen.getAllByRole('spinbutton', { name: 'Quantity' })[0]).toHaveProperty('value', '');
  });

  it('fills only the quantity left after other lines, including fractional amounts', () => {
    show(NewTransferPage, '/erp/inventory/new-transfer');
    type('From warehouse', 'w1');
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    type('Item 1', 'sl1', 'combobox');
    type('Quantity', '0.75', 'spinbutton');
    fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
    type('Item 2', 'sl1', 'combobox');
    fireEvent.click(screen.getByRole('button', { name: 'Use available quantity for item 2' }));
    expect(screen.getAllByRole('spinbutton', { name: 'Quantity' })[1]).toHaveProperty(
      'value',
      '1.25',
    );
    expect(
      screen.getByRole('button', { name: 'Use available quantity for item 1' }),
    ).toHaveProperty('disabled', true);
  });

  it.each(['track_serial_numbers', 'track_batches'])(
    'keeps quantity shortcuts off for %s',
    (flag) => {
      reads['entity:Product:tracking:'] = {
        data: new Map([['p1', { id: 'p1', [flag]: true }]]),
        error: null,
      };
      show(NewTransferPage, '/erp/inventory/new-transfer');
      type('From warehouse', 'w1');
      fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
      type('Item 1', 'sl1', 'combobox');
      expect(screen.queryByRole('button', { name: /Use available quantity/ })).toBeNull();
    },
  );

  it('marks the destination when it is the source', async () => {
    show(NewTransferPage, '/erp/inventory/new-transfer');
    type('From warehouse', 'w1');
    type('To warehouse', 'w1');
    const to = screen.getByRole('textbox', { name: 'To warehouse' });
    submitForm(to);
    expect(to.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('The two warehouses must be different.')).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(to));
  });

  it('points a line without a quantity at its quantity field', async () => {
    show(NewTransferPage, '/erp/inventory/new-transfer');
    type('From warehouse', 'w1');
    type('To warehouse', 'w2');
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    type('Item 1', 'sl1', 'combobox');
    const quantity = screen.getByRole('spinbutton', { name: 'Quantity' });
    submitForm(quantity);
    expect(quantity.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Line 1 needs an item and a quantity above zero.')).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(quantity));
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('adds up the lines that take the same item and marks the one that overdraws it', () => {
    show(NewTransferPage, '/erp/inventory/new-transfer');
    type('From warehouse', 'w1');
    type('To warehouse', 'w2');
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    type('Item 1', 'sl1', 'combobox');
    fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
    type('Item 2', 'sl1', 'combobox');
    const quantities = screen.getAllByRole('spinbutton', { name: 'Quantity' });
    fireEvent.change(quantities[0]!, { target: { value: '2' } });
    fireEvent.change(quantities[1]!, { target: { value: '1' } });
    submitForm(quantities[1]!);
    expect(quantities[0]!.getAttribute('aria-invalid')).not.toBe('true');
    expect(quantities[1]!.getAttribute('aria-invalid')).toBe('true');
    expect(
      screen.getByText('Line 2: with the lines above, this item asks for 3; only 2 available.'),
    ).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('moves focus to the new line and back to Add item when one is removed', async () => {
    show(NewTransferPage, '/erp/inventory/new-transfer');
    type('From warehouse', 'w1');
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Item 2' })),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Remove item 2' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Add item' })),
    );
  });

  it('opens with the transfer another page asked for, as far as the stock goes', () => {
    show(
      NewTransferPage,
      '/erp/inventory/new-transfer?from=w1&to=w2&item=p1%7C%7C5&item=gone%7C%7C1',
    );
    expect(screen.getByRole('textbox', { name: 'From warehouse' })).toHaveProperty('value', 'w1');
    expect(screen.getByRole('textbox', { name: 'To warehouse' })).toHaveProperty('value', 'w2');
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    expect(screen.getByRole('combobox', { name: 'Item 1' })).toHaveProperty('value', 'sl1');
    expect(screen.getByRole('spinbutton', { name: 'Quantity' })).toHaveProperty('value', '2');
    expect(screen.queryByRole('combobox', { name: 'Item 2' })).toBeNull();
    expect(screen.getByText(/1 suggested item no longer available here/)).toBeTruthy();
    expect(screen.getByText(/Reduced 1 suggested quantity to the available stock/)).toBeTruthy();
    fireEvent.click(screen.getByRole('tab', { name: /Route/i }));
    type('From warehouse', 'w3');
    fireEvent.click(screen.getByRole('button', { name: 'Change and clear items' }));
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    expect(screen.queryByText(/suggested quantity/)).toBeNull();
    expect(screen.queryByText(/suggested item no longer available/)).toBeNull();
    expect(screen.getByRole('combobox', { name: 'Item 1' })).toHaveProperty('value', '');
  });

  it('asks before Cancel drops the transfer', () => {
    show(NewTransferPage, '/erp/inventory/new-transfer');
    type('From warehouse', 'w1');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('alertdialog', { name: 'Discard changes?' })).toBeTruthy();
  });
});

describe('ReceiveOrderPage', () => {
  const url = '/erp/inventory/receive?order=po1';

  it('locks the order and inputs while posting and opens a returned supplier bill', async () => {
    let resolve!: (value: { receipt_id: string; bill_id: string }) => void;
    callErpFunction.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    show(ReceiveOrderPage, url);
    const quantity = screen.getByRole('spinbutton', { name: 'Bolt: quantity received' });
    submitForm(quantity);
    submitForm(quantity);
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('combobox', { name: 'Purchase order' })).toHaveProperty(
      'disabled',
      true,
    );
    expect(quantity.closest('fieldset')).toHaveProperty('disabled', true);
    resolve({ receipt_id: 'r9', bill_id: 'b9' });
    const bill = await screen.findByRole('link', { name: 'Open supplier bill' });
    expect(bill.getAttribute('href')).toBe('/erp/finance/bills?record=b9');
    expect(invalidateErpResources).toHaveBeenCalledWith('entity:Invoice:');
  });

  it('keeps staged counts during refresh and requires a reset for a changed order', () => {
    const page = show(ReceiveOrderPage, url);
    type('Bolt: quantity received', '2', 'spinbutton');
    const lines = reads['entity:PurchaseOrderItem:of:']!;
    lines.loading = true;
    type('Note', 'Driver late');
    expect(screen.getByRole('button', { name: 'Receive goods' })).toHaveProperty('disabled', true);
    lines.loading = false;
    lines.data = [{ ...(lines.data as Record<string, unknown>[])[0], received_quantity: 9 }];
    type('Note', 'Driver arrived');
    expect(screen.getByText(/The order changed while you were counting/)).toBeTruthy();
    const quantity = screen.getByRole('spinbutton', { name: 'Bolt: quantity received' });
    expect(quantity).toHaveProperty('value', '2');
    submitForm(quantity);
    expect(callErpFunction).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Reset counts' }));
    expect(quantity).toHaveProperty('value', '1');
    expect(screen.getByRole('button', { name: 'Receive goods' })).toHaveProperty('disabled', false);
    page.unmount();
  });

  it('shows projected remaining quantities and overages without overriding receiving policy', () => {
    show(ReceiveOrderPage, url);
    type('Bolt: quantity received', '2', 'spinbutton');
    expect(screen.getByText('4 remaining after receipt')).toBeTruthy();
    expect(screen.getByText('1 of 1 lines selected')).toBeTruthy();
    type('Bolt: quantity received', '7', 'spinbutton');
    expect(screen.getByText('1 over the order')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
    expect(screen.getByText('0 of 1 lines selected')).toBeTruthy();
  });

  it('asks before another order replaces what was entered', () => {
    show(ReceiveOrderPage, url);
    expect(screen.getByRole('spinbutton', { name: 'Bolt: quantity received' })).toHaveProperty(
      'value',
      '6',
    );
    type('Note', 'Driver late');
    fireEvent.change(screen.getByRole('combobox', { name: 'Purchase order' }), {
      target: { value: 'po2' },
    });
    expect(screen.getByRole('alertdialog', { name: 'Switch orders?' })).toBeTruthy();
    expect(where()).toBe(url);
  });

  it('receives the goods and hands focus to the receipt', async () => {
    callErpFunction.mockResolvedValue({ receipt_number: 'GR-9', receipt_id: 'r9' });
    show(ReceiveOrderPage, url);
    type('Warehouse', 'w1');
    submitForm(screen.getByRole('spinbutton', { name: 'Bolt: quantity received' }));
    await waitFor(() => {
      expect(document.activeElement?.hasAttribute('data-erp-landing')).toBe(true);
      expect(document.activeElement?.textContent).toContain('GR-9 posted');
    });
    expect(callErpFunction).toHaveBeenCalledWith(
      'receivePurchaseOrder',
      expect.objectContaining({ purchase_order_id: 'po1', warehouse_id: 'w1' }),
    );
  });

  it('starts at the warehouse the order is for and says which bin each item goes in', async () => {
    const one = reads['entity:PurchaseOrder:one:']!;
    one.data = { ...(one.data as object), warehouse_id: 'w7' };
    reads['entity:ProductWarehouseSetting:bins:w7:'] = {
      data: (productId: string) => (productId === 'p1' ? 'A-3' : ''),
      error: null,
    };
    callErpFunction.mockResolvedValue({ receipt_number: 'GR-9', receipt_id: 'r9' });
    show(ReceiveOrderPage, url);
    expect(screen.getByRole('textbox', { name: 'Warehouse' })).toHaveProperty('value', 'w7');
    expect(screen.getByText('Bin A-3')).toBeTruthy();
    submitForm(screen.getByRole('spinbutton', { name: 'Bolt: quantity received' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith(
        'receivePurchaseOrder',
        expect.objectContaining({ purchase_order_id: 'po1', warehouse_id: 'w7' }),
      ),
    );
  });

  it('leaves focus where the viewer moved it while the goods went in', async () => {
    callErpFunction.mockResolvedValue({ receipt_number: 'GR-9', receipt_id: 'r9' });
    show(ReceiveOrderPage, url);
    type('Warehouse', 'w1');
    const picker = screen.getByRole('combobox', { name: 'Purchase order' });
    picker.focus();
    submitForm(screen.getByRole('spinbutton', { name: 'Bolt: quantity received' }));
    expect(await screen.findByText(/GR-9 posted/)).toBeTruthy();
    expect(document.activeElement).toBe(picker);
  });

  it('receives into the company’s receiving warehouse when none is picked', async () => {
    callErpFunction.mockResolvedValue({ receipt_number: 'GR-10', receipt_id: 'r10' });
    show(ReceiveOrderPage, url);
    submitForm(screen.getByRole('spinbutton', { name: 'Bolt: quantity received' }));
    await waitFor(() => expect(screen.getByText(/GR-10 posted/)).toBeTruthy());
    expect(callErpFunction).toHaveBeenCalledWith(
      'receivePurchaseOrder',
      expect.objectContaining({ purchase_order_id: 'po1', warehouse_id: '' }),
    );
  });

  it('marks a line with a negative quantity and focuses it', async () => {
    show(ReceiveOrderPage, url);
    type('Warehouse', 'w1');
    type('Bolt: quantity received', '-1', 'spinbutton');
    const quantity = screen.getByRole('spinbutton', { name: 'Bolt: quantity received' });
    submitForm(quantity);
    expect(quantity.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Bolt: enter a quantity of zero or more.')).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(quantity));
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('surfaces variance policy warnings after posting a receipt', async () => {
    callErpFunction.mockResolvedValue({
      receipt_number: 'GR-11',
      receipt_id: 'r11',
      warnings: ['Goods receipt quantity variance warning (variance over 5 pct).'],
    });
    show(ReceiveOrderPage, url);
    type('Warehouse', 'w1');
    submitForm(screen.getByRole('spinbutton', { name: 'Bolt: quantity received' }));
    const list = await screen.findByRole('status', { name: 'Receiving policy warnings' });
    expect(list.textContent).toContain(
      'Goods receipt quantity variance warning (variance over 5 pct).',
    );
  });
});

describe('QuickReceivePage', () => {
  const url = '/erp/inventory/quick-receive';

  it('focuses a new line and, once it is removed, Add an item', async () => {
    show(QuickReceivePage, url);
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    fireEvent.click(screen.getByRole('button', { name: 'Add an item' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Line 2 item' })),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Remove line 2' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Add an item' })),
    );
  });

  it('duplicates an item without its quantity and restores a removed line', () => {
    show(QuickReceivePage, url);
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    type('Line 1 item', 'p1');
    type('Quantity', '2', 'spinbutton');
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate line 1' }));
    expect(screen.getByRole('textbox', { name: 'Line 2 item' })).toHaveProperty('value', 'p1');
    expect(screen.getAllByRole('spinbutton', { name: 'Quantity' })[1]).toHaveProperty('value', '');
    fireEvent.click(screen.getByRole('button', { name: 'Remove line 1' }));
    fireEvent.click(screen.getByRole('button', { name: 'Undo removal' }));
    expect(screen.getAllByRole('spinbutton', { name: 'Quantity' })[0]).toHaveProperty('value', '2');
  });

  it('receives at the default cost and hands focus to the receipt', async () => {
    callErpFunction.mockResolvedValue({
      receipt_number: 'GR-5',
      receipt_id: 'r5',
      bill_id: 'b5',
      total: 6,
    });
    show(QuickReceivePage, url);
    type('Supplier', 'v1');
    type('Warehouse', 'w1');
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    type('Line 1 item', 'p1');
    type('Quantity', '2', 'spinbutton');
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    await screen.findByText(/GR-5 posted/);
    expect(document.activeElement?.textContent).toContain('GR-5 posted');
    expect(screen.getByRole('link', { name: 'Open receipt' }).getAttribute('href')).toBe(
      '/erp/inventory/receipts?record=r5',
    );
    expect(screen.getByRole('link', { name: 'Open supplier bill' }).getAttribute('href')).toBe(
      '/erp/finance/bills?record=b5',
    );
    expect(document.activeElement?.hasAttribute('data-erp-landing')).toBe(true);
    expect(callErpFunction).toHaveBeenCalledWith(
      'quickReceive',
      expect.objectContaining({
        supplier_id: 'v1',
        lines: [expect.objectContaining({ product_id: 'p1', quantity: 2, unit_cost: 3 })],
      }),
    );
  });

  it('marks the missing supplier and focuses it', async () => {
    show(QuickReceivePage, url);
    type('Warehouse', 'w1');
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    type('Line 1 item', 'p1');
    type('Quantity', '2', 'spinbutton');
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    const supplier = await screen.findByRole('textbox', { name: 'Supplier' });
    expect(supplier.getAttribute('aria-invalid')).toBe('true');
    await waitFor(() => expect(document.activeElement).toBe(supplier));
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('points an empty delivery at the first item', async () => {
    show(QuickReceivePage, url);
    type('Supplier', 'v1');
    type('Warehouse', 'w1');
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    const item = screen.getByRole('textbox', { name: 'Line 1 item' });
    submitForm(item);
    expect(item.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Add at least one item.')).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(item));
  });

  it('only stops a reload while the next delivery has something typed', async () => {
    callErpFunction.mockResolvedValue({ receipt_number: 'GR-6', receipt_id: 'r6', total: 6 });
    show(QuickReceivePage, url);
    expect(reloadIsStopped()).toBe(false);
    type('Supplier', 'v1');
    type('Warehouse', 'w1');
    expect(reloadIsStopped()).toBe(true);
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    type('Line 1 item', 'p1');
    type('Quantity', '2', 'spinbutton');
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    const again = await screen.findByRole('button', { name: 'Receive another delivery' });
    await waitFor(() => expect(reloadIsStopped()).toBe(false));
    fireEvent.click(again);
    expect(screen.getByRole('textbox', { name: 'Supplier' })).toHaveProperty('value', 'v1');
    expect(reloadIsStopped()).toBe(false);
    type('Supplier reference', 'DN-7');
    expect(reloadIsStopped()).toBe(true);
  });

  it('rejects a future receipt date and focuses it on the header tab', async () => {
    show(QuickReceivePage, url);
    type('Supplier', 'v1');
    const receivedOn = screen.getByLabelText('Received on');
    fireEvent.change(receivedOn, { target: { value: '2099-01-01' } });
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    type('Line 1 item', 'p1');
    type('Quantity', '2', 'spinbutton');
    submitForm(screen.getByRole('spinbutton', { name: 'Quantity' }));
    const field = await screen.findByLabelText('Received on');
    expect(field.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Choose a valid receipt date on or before today.')).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(field));
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('disables AdjustStockPage fieldset while saving and deduplicates synchronous NewTransferPage submits', async () => {
    let finishAdjust!: (v: unknown) => void;
    callErpFunction.mockImplementationOnce(
      () =>
        new Promise((r) => {
          finishAdjust = r;
        }),
    );
    show(AdjustStockPage, '/erp/inventory/adjust');
    type('Product', 'p1');
    type('Warehouse', 'w1');
    type('Reason', 'damaged', 'combobox');
    const qty = screen.getByRole('spinbutton', { name: 'Quantity' });
    fireEvent.change(qty, { target: { value: '2' } });
    submitForm(qty);
    expect(qty.closest('fieldset')?.disabled).toBe(true);
    await act(async () => {
      finishAdjust({ status: 'posted' });
    });

    cleanup();
    let finishTransfer!: (v: unknown) => void;
    callErpFunction.mockReset().mockImplementation(
      () =>
        new Promise((r) => {
          finishTransfer = r;
        }),
    );
    show(NewTransferPage, '/erp/inventory/new-transfer');
    type('From warehouse', 'w1');
    type('To warehouse', 'w2');
    fireEvent.click(screen.getByRole('tab', { name: /Items/i }));
    type('Item 1', 'sl1', 'combobox');
    const tQty = screen.getByRole('spinbutton', { name: 'Quantity' });
    fireEvent.change(tQty, { target: { value: '1' } });
    submitForm(tQty);
    submitForm(tQty);
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    expect(tQty.closest('fieldset')?.disabled).toBe(true);
    await act(async () => {
      finishTransfer({});
    });
  });
});
