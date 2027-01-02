/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, within, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { usePageShortcuts } from '@erp/components/pageKeys';
import { formatMoney } from '@erp/kit/format';
import { SalesDocumentView } from './SalesDocumentView';

const { reload, doc, invoke, printElement, updateEntity, denied, linkedReads, qr } = vi.hoisted(
  () => ({
    qr: { text: '' },
    denied: new Set<string>(),
    linkedReads: [] as string[],
    reload: vi.fn(),
    invoke: vi.fn(),
    updateEntity: vi.fn<() => Promise<unknown>>(),
    doc: {
      data: undefined as Record<string, unknown> | undefined,
      error: 'Not found' as string | null,
    },
    printElement: vi.fn(),
  }),
);

const saveBlob = vi.hoisted(() => vi.fn<(file: Blob, name: string) => void>());
vi.mock('@erp-platform/api/attachments', () => ({ saveBlob }));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: invoke,
  fetchEntitiesById: vi.fn(),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
  updateEntity,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key?.startsWith('sales:doc-links:')) linkedReads.push(key);
    if (key?.includes(':sales-doc:'))
      return { ...doc, loading: false, reload, updatedAt: Date.now() };
    if (key?.startsWith('sales:invoice-qr:'))
      return { data: { text: qr.text }, error: null, loading: false, reload: vi.fn() };
    const data = key?.startsWith('entity:Warehouse:pick:')
      ? { items: [{ id: 'west', name: 'West warehouse' }], total: 1 }
      : key === 'entity:Warehouse:label:west'
        ? 'West warehouse'
        : key?.startsWith('sales:credit-')
          ? {
              lines: [
                {
                  index: 0,
                  name: 'Desk',
                  detail: '',
                  isProduct: true,
                  quantity: 2,
                  unitPrice: 50,
                  net: 10000,
                  creditedNet: 0,
                  creditedQty: 0,
                  restockedQty: 0,
                  creditableQty: 2,
                  defaultAmount: key.startsWith('sales:credit-preview:') ? 5000 : 10000,
                },
              ],
              estimate: {
                lines: 10000,
                discount: 0,
                total: 11400,
                creditedBefore: 0,
                leftToCredit: 11400,
              },
            }
          : undefined;
    return { data, error: null, loading: false, reload: vi.fn() };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'idle' }),
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCompany: () => ({ id: 'co-1', name: 'Linear' }),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () => new Map([['e7', 'Mona Adel']]),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      <header>{actions}</header>
      {children}
    </main>
  ),
}));
vi.mock('@erp/components/printFrame', () => ({ printElement }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

function Where() {
  const location = useLocation();
  return <output data-testid="where">{`${location.pathname}${location.search}`}</output>;
}

function Shortcuts() {
  const keys = usePageShortcuts();
  return (
    <output data-testid="shortcuts">
      {keys.map((shortcut) => `${shortcut.key}: ${shortcut.label}`).join(', ')}
    </output>
  );
}

afterEach(() => {
  cleanup();
  denied.clear();
  linkedReads.length = 0;
  doc.data = undefined;
  doc.error = 'Not found';
  printElement.mockClear();
  invoke.mockReset();
  updateEntity.mockReset();
});

describe('SalesDocumentView', () => {
  it('prints the QR code only where the server has one for the invoice', () => {
    doc.error = null;
    doc.data = {
      id: 'inv-1',
      invoice_number: 'INV-1',
      invoice_type: 'sales',
      customer_name: 'Acme',
      status: 'sent',
      total: 114,
      items: [{ product_name: 'Desk', quantity: 1, unit_price: 100 }],
    };
    const page = () => (
      <MemoryRouter initialEntries={['/erp/sales/invoice?id=inv-1']}>
        <SalesDocumentView kind="invoice" />
      </MemoryRouter>
    );
    const code = { name: 'Seller, tax number, time, total and tax' };
    const view = render(page());
    expect(screen.queryByRole('img', code)).toBeNull();
    qr.text = 'AQROaWxl';
    view.rerender(page());
    expect(screen.getByRole('img', code)).toBeTruthy();
    qr.text = '';
  });

  it('opens a draft to edit and any document to copy, as the role allows', () => {
    doc.error = null;
    doc.data = {
      id: 'so-1',
      order_number: 'SO-1',
      customer_name: 'Acme',
      status: 'pending',
      total: 50,
      items: [{ product_id: 'p', product_name: 'Desk', quantity: 1, unit_price: 50 }],
    };
    const page = () => (
      <MemoryRouter initialEntries={['/erp/sales/order?id=so-1']}>
        <SalesDocumentView kind="order" />
      </MemoryRouter>
    );
    const view = render(page());
    expect(screen.getByRole('link', { name: 'Edit' }).getAttribute('href')).toBe(
      '/erp/sales/compose?type=order&id=so-1',
    );
    expect(screen.getByRole('link', { name: 'Duplicate' }).getAttribute('href')).toBe(
      '/erp/sales/compose?type=order&copy=so-1',
    );
    doc.data = { ...doc.data, status: 'confirmed' };
    view.rerender(page());
    expect(screen.queryByRole('link', { name: 'Edit' })).toBeNull();
    denied.add('sales_orders:create');
    view.rerender(page());
    expect(screen.queryByRole('link', { name: 'Duplicate' })).toBeNull();
  });

  it('removes linked reads and retires pending steps on access changes', () => {
    doc.error = null;
    doc.data = {
      id: 'q-1',
      quotation_number: 'Q-1',
      customer_name: 'Acme',
      status: 'sent',
      total: 50,
      items: [],
    };
    const page = () => (
      <MemoryRouter initialEntries={['/erp/sales/quotation?id=q-1']}>
        <SalesDocumentView kind="quotation" />
      </MemoryRouter>
    );
    const view = render(page());
    expect(linkedReads.length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole('button', { name: 'Email' }));
    expect(screen.getByRole('alertdialog')).toBeTruthy();
    linkedReads.length = 0;
    denied.add('quotations:edit');
    denied.add('sales_orders:view');
    view.rerender(page());
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Email' })).toBeNull();
    expect(screen.getByText('No linked documents are available.')).toBeTruthy();
    expect(linkedReads).toHaveLength(0);
    denied.clear();
    view.rerender(page());
    expect(screen.queryByRole('alertdialog')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('alertdialog')).toBeTruthy();
    doc.data = { ...doc.data, status: 'cancelled' };
    view.rerender(page());
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(invoke).not.toHaveBeenCalled();
    expect(updateEntity).not.toHaveBeenCalled();
  });

  it('switches between the full paper and searchable lines without changing the printed document', () => {
    doc.error = null;
    doc.data = {
      id: 'inv-1',
      invoice_number: 'INV-0042',
      invoice_type: 'sales',
      currency: 'EUR',
      status: 'sent',
      total: 135,
      items: [
        {
          product_name: 'Desk',
          quantity: 2,
          unit_price: 60,
          discount_amount: 5,
        },
        { product_name: 'Lamp', quantity: 1, unit_price: 20 },
      ],
    };
    render(
      <MemoryRouter initialEntries={['/erp/sales/invoice?id=inv-1']}>
        <SalesDocumentView kind="invoice" />
      </MemoryRouter>,
    );
    const paper = document.querySelector('[data-paper]');
    expect(screen.getByRole('button', { name: 'Fit' }).getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: 'Actual size' }));
    expect(screen.getByRole('region', { name: 'Print preview' }).tabIndex).toBe(0);
    fireEvent.click(screen.getByRole('button', { name: /^Line items/ }));
    const list = screen.getByRole('list', { name: 'Document line items' });
    expect(within(list).getAllByRole('listitem')).toHaveLength(2);
    expect(within(list).getByText(formatMoney(115, 'EUR'))).toBeTruthy();
    const search = screen.getByRole('searchbox', { name: 'Search line items' });
    fireEvent.change(search, { target: { value: 'lamp' } });
    expect(within(list).queryByText('Desk')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Print' }));
    expect(printElement).toHaveBeenCalledWith(paper, expect.any(String));
    expect(paper?.textContent).toContain('Desk');
    fireEvent.change(search, { target: { value: 'missing' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(document.activeElement).toBe(search);
    expect(screen.getByRole('list', { name: 'Document line items' }).textContent).toContain('Desk');
  });

  it('sorts and exports filtered lines with their original numbers and document currency', async () => {
    doc.error = null;
    doc.data = {
      id: 'inv-1',
      invoice_number: 'INV-0042',
      invoice_type: 'sales',
      currency: 'KWD',
      status: 'sent',
      total: 7.125,
      items: [
        { product_name: 'Cable', quantity: 1, unit_price: 1.125, subtotal: 1.125, tax_amount: 0.1 },
        {
          product_name: 'Lamp',
          quantity: 2,
          unit_price: 3,
          subtotal: 5.5,
          tax_amount: 0.4,
          discount: 0.5,
        },
        { product_name: 'Sample', quantity: 1, unit_price: 1, subtotal: 0 },
      ],
    };
    render(
      <MemoryRouter initialEntries={['/erp/sales/invoice?id=inv-1']}>
        <SalesDocumentView kind="invoice" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: /^Line items/ }));
    const list = within(screen.getByRole('list', { name: 'Document line items' }));
    const filter = screen.getByRole('combobox', { name: 'Filter line items' });
    fireEvent.change(filter, { target: { value: 'free' } });
    expect(list.getByText('Sample')).toBeTruthy();
    expect(list.getAllByRole('listitem')).toHaveLength(1);
    fireEvent.change(filter, { target: { value: 'discounted' } });
    expect(list.getByText('Lamp')).toBeTruthy();
    expect(list.getAllByRole('listitem')).toHaveLength(1);
    fireEvent.change(filter, { target: { value: 'taxed' } });
    fireEvent.change(screen.getByRole('combobox', { name: 'Sort line items' }), {
      target: { value: 'amount' },
    });
    expect(list.getAllByRole('listitem')[0]?.textContent).toContain('Lamp');
    expect(screen.getByText(/2 items .* before tax/).textContent).toContain(
      formatMoney(6.625, 'KWD'),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Download visible line items as CSV' }));
    const csv = await saveBlob.mock.calls[0]?.[0].text();
    expect(csv).toContain('2,Lamp,,2,,KWD,3.000,0.500,5.500,0.400');
    expect(csv).toContain('1,Cable,,1,,KWD,1.125,0.000,1.125,0.100');
    expect(csv).not.toContain('Sample');
    expect(document.querySelector('[data-paper]')?.textContent).toMatch(/Cable.*Lamp.*Sample/);
  });

  it('lets a salesperson supply a warehouse after automatic selection is refused', async () => {
    doc.error = null;
    doc.data = {
      id: 'order-1',
      order_number: 'SO-0001',
      status: 'confirmed',
      total: 75,
      items: [{ product_id: 'bolt', quantity: 1, unit_price: 75 }],
    };
    invoke
      .mockRejectedValueOnce(new Error('Choose the warehouse the goods ship from'))
      .mockResolvedValueOnce({ invoice_id: 'inv-1' });
    render(
      <MemoryRouter initialEntries={['/erp/sales/order?id=order-1']}>
        <SalesDocumentView kind="order" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Create invoice' }));
    const sheet = screen.getByRole('dialog', { name: 'Create invoice' });
    const create = within(sheet).getByRole('button', {
      name: 'Create invoice',
    });
    fireEvent.click(create);
    expect((await within(sheet).findByRole('alert')).textContent).toContain('Choose the warehouse');
    expect(invoke).toHaveBeenNthCalledWith(1, 'invoiceSalesOrder', {
      sales_order_id: 'order-1',
    });
    fireEvent.focus(within(sheet).getByRole('combobox', { name: 'Ship-from warehouse' }));
    fireEvent.click(await within(sheet).findByRole('option', { name: 'West warehouse' }));
    fireEvent.click(create);
    expect(invoke).toHaveBeenNthCalledWith(2, 'invoiceSalesOrder', {
      sales_order_id: 'order-1',
      warehouse_id: 'west',
    });
    await act(async () => {});
    expect(screen.queryByRole('dialog', { name: 'Create invoice' })).toBeNull();
  });

  it('invoices part of an order within what each line has open', async () => {
    doc.error = null;
    doc.data = {
      id: 'order-1',
      order_number: 'SO-1',
      status: 'processing',
      items: [
        {
          product_name: 'Bolt',
          quantity: 4,
          unit_price: 10,
          invoiced_quantity: 1,
        },
        {
          description: 'Setup',
          quantity: 1,
          unit_price: 20,
          invoiced_quantity: 1,
        },
      ],
    };
    invoke.mockResolvedValueOnce({ invoice_id: 'inv-2' });
    render(
      <MemoryRouter initialEntries={['/erp/sales/order?id=order-1']}>
        <SalesDocumentView kind="order" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Invoice part' }));
    const sheet = screen.getByRole('dialog', {
      name: 'Invoice part of the order',
    });
    expect(within(sheet).getByText('Fully invoiced')).toBeTruthy();
    const quantity = within(sheet).getByRole('textbox', {
      name: 'Quantity to invoice, Bolt',
    });
    expect((quantity as HTMLInputElement).value).toBe('3');
    fireEvent.change(quantity, { target: { value: '5' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Create invoice' }));
    expect(await within(sheet).findByText('Only 3 left to invoice.')).toBeTruthy();
    expect(invoke).not.toHaveBeenCalled();
    fireEvent.change(quantity, { target: { value: '2' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Create invoice' }));
    expect(invoke).toHaveBeenCalledWith('invoiceSalesOrder', {
      sales_order_id: 'order-1',
      lines: [{ line: 0, quantity: 2 }],
    });
    await act(async () => {});
    expect(screen.queryByRole('dialog', { name: 'Invoice part of the order' })).toBeNull();
  });

  it('reviews the remaining lines and invoices only the included ones after clearing quantities', async () => {
    doc.error = null;
    doc.data = {
      id: 'order-1',
      order_number: 'SO-1',
      status: 'processing',
      items: [
        { product_name: 'Bolt', quantity: 4, unit_price: 10, delivered_quantity: 2 },
        { product_name: 'Nut', quantity: 3, unit_price: 2 },
      ],
    };
    invoke.mockResolvedValueOnce({ invoice_id: 'inv-2' });
    render(
      <MemoryRouter initialEntries={['/erp/sales/order?id=order-1']}>
        <SalesDocumentView kind="order" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Invoice part' }));
    const sheet = within(screen.getByRole('dialog', { name: 'Invoice part of the order' }));
    expect(
      sheet.getByText('1 line selected · 2 lines left open · 0 lines beyond delivered quantities'),
    ).toBeTruthy();
    fireEvent.click(sheet.getByRole('button', { name: 'Everything open' }));
    expect(
      sheet.getByText('2 lines selected · 0 lines left open · 2 lines beyond delivered quantities'),
    ).toBeTruthy();
    fireEvent.click(sheet.getByRole('button', { name: 'Skip Bolt, line 1' }));
    expect(
      sheet.getByRole('button', { name: 'Everything open' }).getAttribute('aria-pressed'),
    ).toBe('false');
    fireEvent.click(sheet.getByRole('button', { name: 'Clear quantities' }));
    fireEvent.click(sheet.getByRole('button', { name: 'Create invoice' }));
    expect(sheet.getByText('Enter a quantity on at least one line.')).toBeTruthy();
    fireEvent.click(sheet.getByRole('button', { name: 'Include Nut, line 2' }));
    await act(async () => fireEvent.click(sheet.getByRole('button', { name: 'Create invoice' })));
    expect(invoke).toHaveBeenCalledWith('invoiceSalesOrder', {
      sales_order_id: 'order-1',
      lines: [{ line: 1, quantity: 3 }],
    });
  });

  it('asks which invoice a credit note applies to, with or without warehouse access', () => {
    denied.add('warehouse:view');
    doc.error = null;
    doc.data = {
      id: 'cn-1',
      invoice_number: 'CN-0001',
      invoice_type: 'credit_note',
      status: 'sent',
      total: 30,
      balance_due: 30,
      items: [],
    };
    render(
      <MemoryRouter initialEntries={['/erp/sales/credit-note?id=cn-1']}>
        <SalesDocumentView kind="credit-note" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Apply to invoice' }));
    const sheet = screen.getByRole('dialog', { name: 'Apply to invoice' });
    expect(within(sheet).getByRole('combobox', { name: 'Sales invoice' })).toBeTruthy();
  });

  it('shows the page-level failure card when the document does not load', () => {
    render(
      <MemoryRouter initialEntries={['/erp/sales/invoice?id=inv-1']}>
        <SalesDocumentView kind="invoice" />
      </MemoryRouter>,
    );
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load this invoice.');
    expect(alert.textContent).toContain('Not found');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledOnce();
  });

  it('asks which document to open when the link names none', () => {
    render(
      <MemoryRouter initialEntries={['/erp/sales/invoice']}>
        <SalesDocumentView kind="invoice" />
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { name: 'Open an invoice' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Browse all invoices' })).toBeTruthy();
  });

  it('says an overdue invoice has no next step, with the right article', () => {
    denied.add('payment:create');
    denied.add('invoices:create');
    doc.error = null;
    doc.data = {
      id: 'inv-2',
      invoice_number: 'INV-0043',
      invoice_type: 'sales',
      status: 'overdue',
      total: 80,
      items: [],
    };
    render(
      <MemoryRouter initialEntries={['/erp/sales/invoice?id=inv-2']}>
        <SalesDocumentView kind="invoice" />
      </MemoryRouter>,
    );
    expect(screen.getByText('An overdue invoice has nothing more you can do here.')).toBeTruthy();
  });

  it('offers a payment instead of saying an open invoice has no next step', () => {
    doc.error = null;
    doc.data = {
      id: 'inv-3',
      invoice_number: 'INV-0044',
      invoice_type: 'sales',
      status: 'overdue',
      total: 80,
      balance_due: 80,
      items: [],
    };
    render(
      <MemoryRouter initialEntries={['/erp/sales/invoice?id=inv-3']}>
        <SalesDocumentView kind="invoice" />
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: /Record payment/ })).toBeTruthy();
    expect(screen.queryByText(/has nothing more you can do here/)).toBeNull();
  });

  it('names who sold it, and nobody when the document does not', () => {
    doc.error = null;
    const page = (salesRepId?: string) => {
      doc.data = { id: 'q-9', quotation_number: 'Q-9', status: 'sent', total: 80, items: [] };
      if (salesRepId) doc.data['sales_rep_id'] = salesRepId;
      return render(
        <MemoryRouter initialEntries={['/erp/sales/quotation?id=q-9']}>
          <SalesDocumentView kind="quotation" />
        </MemoryRouter>,
      );
    };
    page('e7');
    expect(screen.getByText('Mona Adel')).toBeTruthy();
    cleanup();
    page();
    expect(screen.queryByText('Salesperson')).toBeNull();
  });

  it('issues a credit note for part of a paid invoice, then opens it', async () => {
    doc.error = null;
    doc.data = {
      id: 'inv-5',
      invoice_number: 'INV-0050',
      invoice_type: 'sales',
      customer_name: 'Acme',
      status: 'paid',
      currency: 'USD',
      total: 114,
      balance_due: 0,
      items: [
        {
          product_id: 'desk',
          product_name: 'Desk',
          quantity: 2,
          unit_price: 50,
        },
      ],
    };
    invoke.mockResolvedValueOnce({
      credit_note_id: 'cn-9',
      credit_note_number: 'CN-0009',
    });
    render(
      <MemoryRouter initialEntries={['/erp/sales/invoice?id=inv-5']}>
        <SalesDocumentView kind="invoice" />
        <Where />
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: 'Ask for a return' }).getAttribute('href')).toBe(
      '/erp/returns/new?invoice=inv-5',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Issue credit note' }));
    const sheet = screen.getByRole('dialog', { name: 'Issue credit note' });
    const quantity = within(sheet).getByRole<HTMLInputElement>('textbox', {
      name: 'Quantity to credit, Desk',
    });
    const amount = within(sheet).getByRole<HTMLInputElement>('textbox', {
      name: 'Amount before tax to credit, Desk',
    });
    expect([quantity.value, amount.value]).toEqual(['2', '100.00']);
    fireEvent.change(quantity, { target: { value: '1' } });
    await waitFor(() => expect(amount.value).toBe('50.00'));
    fireEvent.click(within(sheet).getByRole('checkbox', { name: /^Put back in stock, / }));
    fireEvent.click(within(sheet).getByRole('button', { name: /Next: Reason & Summary/ }));
    expect(await within(sheet).findByText(/INV-0050 is paid, so the credit goes/)).toBeTruthy();
    const issue = within(sheet).getByRole('button', {
      name: 'Issue credit note',
    });
    fireEvent.click(issue);
    expect(await within(sheet).findByText('Say why you are crediting this invoice.')).toBeTruthy();
    expect(invoke).not.toHaveBeenCalled();
    fireEvent.change(within(sheet).getByRole('textbox', { name: /Reason/ }), {
      target: { value: 'Scratched' },
    });
    fireEvent.click(issue);
    await act(async () => {});
    expect(invoke).toHaveBeenCalledWith('issueCreditNote', {
      invoice_id: 'inv-5',
      reason: 'Scratched',
      lines: [{ line: 0, quantity: 1, amount: 50, restock: true }],
    });
    expect(screen.getByTestId('where').textContent).toBe('/erp/sales/credit-note?id=cn-9');
  });

  it('keeps a credit note as a draft for somebody else to issue', async () => {
    doc.error = null;
    doc.data = {
      id: 'inv-6',
      invoice_number: 'INV-0060',
      invoice_type: 'sales',
      status: 'sent',
      currency: 'USD',
      total: 100,
      balance_due: 100,
      items: [{ product_id: 'desk', product_name: 'Desk', quantity: 2, unit_price: 50 }],
    };
    render(
      <MemoryRouter initialEntries={['/erp/sales/invoice?id=inv-6']}>
        <SalesDocumentView kind="invoice" />
        <Where />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Issue credit note' }));
    const sheet = screen.getByRole('dialog', { name: 'Issue credit note' });
    fireEvent.click(within(sheet).getByRole('button', { name: /Next: Reason & Summary/ }));
    fireEvent.change(within(sheet).getByRole('textbox', { name: /Reason/ }), {
      target: { value: 'Scratched' },
    });
    const refusal = 'This credit note needs a supervisor. Save it as a draft for one to issue';
    invoke.mockRejectedValueOnce(new Error(refusal));
    fireEvent.click(within(sheet).getByRole('button', { name: 'Issue credit note' }));
    expect(await within(sheet).findByText(refusal)).toBeTruthy();
    invoke.mockResolvedValueOnce({ credit_note_id: 'cn-10' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Save as draft' }));
    await act(async () => {});
    expect(invoke).toHaveBeenLastCalledWith('issueCreditNote', {
      invoice_id: 'inv-6',
      reason: 'Scratched',
      draft: true,
      lines: [{ line: 0, quantity: 2, amount: 100 }],
    });
    expect(screen.getByTestId('where').textContent).toBe('/erp/sales/credit-note?id=cn-10');
  });

  it('sends a till sale back through a POS return, not a credit note', () => {
    doc.error = null;
    doc.data = {
      id: 'inv-6',
      invoice_number: 'INV-0051',
      invoice_type: 'sales',
      sale_id: 'sale-1',
      status: 'paid',
      total: 10,
      balance_due: 0,
      items: [],
    };
    render(
      <MemoryRouter initialEntries={['/erp/sales/invoice?id=inv-6']}>
        <SalesDocumentView kind="invoice" />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('button', { name: 'Issue credit note' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Ask for a return' })).toBeNull();
  });

  it('shows the document as the customer sees it, and prints it with p', () => {
    doc.error = null;
    doc.data = {
      id: 'inv-1',
      invoice_number: 'INV-0042',
      invoice_type: 'sales',
      customer_name: 'Acme',
      status: 'sent',
      total: 120,
      items: [{ product_name: 'Desk', quantity: 1, unit_price: 120 }],
    };
    render(
      <MemoryRouter initialEntries={['/erp/sales/invoice?id=inv-1']}>
        <SalesDocumentView kind="invoice" />
        <Shortcuts />
      </MemoryRouter>,
    );
    expect(document.querySelector('[data-paper]')?.textContent).toContain('Desk');
    expect(screen.getByTestId('shortcuts').textContent).toBe('p: Print, r: Refresh document');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    const print = screen.getByRole('button', { name: 'Print' });
    expect(print.getAttribute('aria-keyshortcuts')).toBe('p');
    fireEvent.keyDown(document.body, { key: 'p' });
    expect(printElement).toHaveBeenCalledOnce();
  });

  it('confirms a cancel with a distinct way to keep the document, and sends as a primary step', () => {
    doc.error = null;
    doc.data = {
      id: 'q-1',
      quotation_number: 'Q-0007',
      customer_name: 'Acme',
      status: 'sent',
      total: 50,
      items: [],
    };
    render(
      <MemoryRouter initialEntries={['/erp/sales/quotation?id=q-1']}>
        <SalesDocumentView kind="quotation" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    let ask = screen.getByRole('alertdialog', {
      name: 'Cancel this quotation?',
    });
    expect(within(ask).getByRole('button', { name: 'Cancel' }).className).toContain(
      'shared-btn--danger',
    );
    fireEvent.click(within(ask).getByRole('button', { name: 'Keep quotation' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Email' }));
    ask = screen.getByRole('alertdialog', { name: 'Email this quotation?' });
    expect(within(ask).getByRole('button', { name: 'Send' }).className).toContain(
      'shared-btn--primary',
    );
  });

  it('keeps focus on a running step, then hands it to the next step once it no longer applies', async () => {
    let settle: (value: unknown) => void = () => {};
    updateEntity.mockImplementation(() => new Promise((resolve) => (settle = resolve)));
    doc.error = null;
    doc.data = {
      id: 'q-2',
      quotation_number: 'Q-0008',
      customer_name: 'Acme',
      status: 'draft',
      total: 50,
      items: [],
    };
    const view = () => (
      <MemoryRouter initialEntries={['/erp/sales/quotation?id=q-2']}>
        <SalesDocumentView kind="quotation" />
      </MemoryRouter>
    );
    const { rerender } = render(view());
    const send = screen.getByRole<HTMLButtonElement>('button', {
      name: 'Mark sent',
    });
    send.focus();
    fireEvent.click(send);
    expect(updateEntity).toHaveBeenCalledWith('Quotation', 'q-2', {
      status: 'sent',
    });
    expect(send.disabled).toBe(false);
    expect(send.getAttribute('aria-busy')).toBe('true');
    expect(send.getAttribute('aria-disabled')).toBe('true');
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Cancel' }).disabled).toBe(true);
    expect(document.activeElement).toBe(send);

    await act(async () => settle({}));
    expect(send.getAttribute('aria-busy')).toBeNull();
    doc.data = { ...doc.data, status: 'sent' };
    rerender(view());
    expect(screen.queryByRole('button', { name: 'Mark sent' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Mark accepted' }));
  });
});
