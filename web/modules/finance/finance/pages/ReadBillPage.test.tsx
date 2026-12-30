// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { localIsoDay } from '@erp/kit/days';
import type { BillReading, ExtractedBill } from '../lib/billReader';

const api = vi.hoisted(() => ({
  send: vi.fn<(path: string, file: Blob, name: string) => Promise<unknown>>(),
  request: vi.fn<(path: string, options: unknown) => Promise<unknown>>(),
  list: vi.fn<(entity: string, params: unknown) => Promise<unknown>>(),
  create: vi.fn<(entity: string, record: Record<string, unknown>) => Promise<unknown>>(),
  update: vi.fn<(entity: string, id: string, record: unknown) => Promise<unknown>>(),
  attach: vi.fn<(entity: string, id: string, file: File) => Promise<unknown>>(),
  get: vi.fn<(entity: string, id: string) => Promise<unknown>>(),
}));

vi.mock('@erp-platform/api/client', () => ({
  sendErpFile: (path: string, file: Blob, name: string) => api.send(path, file, name),
  erpRequest: (path: string, options: unknown) => api.request(path, options),
  listEntities: (entity: string, params: unknown) => api.list(entity, params),
  createEntity: (entity: string, record: Record<string, unknown>) => api.create(entity, record),
  updateEntity: (entity: string, id: string, record: unknown) => api.update(entity, id, record),
  getEntity: (entity: string, id: string) => api.get(entity, id),
}));
vi.mock('@erp-platform/api/attachments', () => ({
  addAttachment: (entity: string, id: string, file: File) => api.attach(entity, id, file),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCurrency: () => 'USD',
  useErpCan: () => () => true,
}));
vi.mock('@erp/erpPaths', () => ({
  erpModulePath: (module: string, sub: string) => `/erp/${module}/${sub}`,
}));
vi.mock('@erp/components/EntityForm', () => ({
  FieldInput: ({
    field,
    value,
    onChange,
  }: {
    readonly field: { readonly label: string };
    readonly value: string;
    readonly onChange: (value: string) => void;
  }) => <input aria-label={field.label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));
vi.mock('@erp/components/ButtonLink', () => ({
  ButtonLink: ({ to, children }: { readonly to: string; readonly children: ReactNode }) => (
    <a href={to}>{children}</a>
  ),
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
      {actions}
      {children}
    </section>
  ),
  ErpPanel: ({ title, children }: { readonly title?: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import ReadBillPage from './ReadBillPage';

const paper: ExtractedBill = {
  is_bill: true,
  document_kind: 'tax invoice',
  supplier_name: 'Nile Paper Co.',
  supplier_tax_id: '123-456',
  bill_number: 'INV-2041',
  bill_date: '2026-11-20',
  due_date: '2026-12-20',
  currency: 'USD',
  lines: [
    { description: 'A4 paper', quantity: 10, unit_price: 120.5, discount: null, amount: 1205 },
    { description: 'Delivery', quantity: null, unit_price: null, discount: null, amount: 95 },
  ],
  subtotal: 1300,
  discount: null,
  tax: 182,
  other_charges: null,
  total: 1482,
  uncertain: [],
};

const reading = (bill: ExtractedBill = paper): BillReading => ({
  bill,
  checks: bill.is_bill
    ? [
        {
          code: 'line_amounts',
          ok: true,
          message: 'Every line’s amount matches its quantity and price.',
        },
        {
          code: 'total',
          ok: false,
          message: 'The subtotal, tax and charges add up to 1482.00, but the total says 1490.00.',
        },
      ]
    : [
        {
          code: 'not_a_bill',
          ok: false,
          message: 'This does not look like a supplier’s bill. It looks like: quotation.',
        },
      ],
});

const button = (name: string) => screen.getByText(name).closest('button') as HTMLButtonElement;
const field = (label: string) => screen.getByLabelText(label) as HTMLInputElement;

function choose(name = 'bill.pdf', size = 9) {
  const file = new File(['x'.repeat(size)], name);
  fireEvent.change(screen.getByLabelText('Bill (PDF or picture)'), { target: { files: [file] } });
  return file;
}

async function readIt() {
  const file = choose();
  fireEvent.click(button('Read the bill'));
  await waitFor(() => expect(screen.getByLabelText('The bill to save')).toBeTruthy());
  return file;
}

beforeEach(() => {
  for (const mock of Object.values(api)) mock.mockReset();
  api.send.mockResolvedValue(reading());
  api.request.mockResolvedValue({ data: { available: true } });
  api.list.mockImplementation((entity) =>
    Promise.resolve(
      entity === 'Vendor' ? { items: [{ id: 'v-1', name: 'Nile Paper Co' }] } : { items: [] },
    ),
  );
  api.create.mockResolvedValue({ id: 'b-9', subtotal: 1300, tax: 182, total: 1482 });
  api.update.mockResolvedValue({ id: 'v-1' });
  api.attach.mockResolvedValue({ id: 'f-1' });
  api.get.mockImplementation((_entity, id) => Promise.resolve({ id, name: 'The supplier' }));
  invalidateErpResources('');
});

afterEach(cleanup);

/** Saving also refreshes the supplier's bills, so the lookup is not the last list call. */
const duplicateLookups = () =>
  api.list.mock.calls.filter(([, params]) =>
    JSON.stringify(params).includes('supplier_invoice_ref'),
  );

describe('ReadBillPage', () => {
  it('duplicates a line independently and updates the total after discounts', async () => {
    render(<ReadBillPage />);
    await readIt();
    expect(screen.getByText('Lines after discounts $1,300.00')).toBeTruthy();
    fireEvent.click(screen.getByLabelText('Duplicate line 1'));
    expect(field('Line 2 description').value).toBe('A4 paper');
    fireEvent.change(field('Line 2 discount'), { target: { value: '5' } });
    expect(screen.getByText('Line 2 after discount $1,200.00')).toBeTruthy();
    expect(screen.getByText('Lines after discounts $2,500.00')).toBeTruthy();
    expect(field('Line 1 discount').value).toBe('');
  });

  it('retries only the attachment after a draft was created', async () => {
    api.attach.mockRejectedValueOnce(new Error('Offline'));
    render(<ReadBillPage />);
    const file = await readIt();
    fireEvent.click(button('Save as draft bill'));
    fireEvent.click(await screen.findByRole('button', { name: 'Retry attachment' }));
    expect(await screen.findByText('The document is attached to the bill.')).toBeTruthy();
    expect(api.create).toHaveBeenCalledTimes(1);
    expect(api.attach.mock.calls).toEqual([
      ['Invoice', 'b-9', file],
      ['Invoice', 'b-9', file],
    ]);
  });

  it('omits hidden tax rates when a supplier who charges no tax is selected', async () => {
    api.get.mockImplementation((_entity, id) =>
      Promise.resolve({
        id,
        name: 'Corner shop',
        tax_treatment: id === 'v-2' ? 'not_registered' : 'standard',
      }),
    );
    render(<ReadBillPage />);
    await readIt();
    fireEvent.change(field('Line 1 tax rate'), { target: { value: '10' } });
    fireEvent.change(field('Supplier'), { target: { value: 'v-2' } });
    await waitFor(() => expect(screen.queryByLabelText('Line 1 tax rate')).toBeNull());
    fireEvent.click(button('Save as draft bill'));
    await waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    expect(api.create.mock.calls[0]?.[1].items).toEqual([
      { description: 'A4 paper', quantity: 10, unit_price: 120.5 },
      { description: 'Delivery', quantity: 1, unit_price: 95 },
    ]);
  });

  it('asks before a bill being entered is thrown away', async () => {
    const leaving = () => {
      const event = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(event);
      return event.defaultPrevented;
    };
    render(<ReadBillPage />);
    fireEvent.click(button('Enter it by hand'));
    expect(leaving()).toBe(false);
    fireEvent.change(field('Supplier’s reference'), { target: { value: 'INV-9' } });
    expect(leaving()).toBe(true);
    fireEvent.click(button('Start over'));
    const ask = screen.getByRole('alertdialog', { name: 'Start over?' });
    expect(field('Supplier’s reference').value).toBe('INV-9');
    fireEvent.click(within(ask).getByRole('button', { name: 'Start over' }));
    expect(screen.queryByLabelText('The bill to save')).toBeNull();
    expect(leaving()).toBe(false);
  });

  it('takes only a document it can read', () => {
    render(<ReadBillPage />);
    expect(button('Read the bill').disabled).toBe(true);
    choose('bill.docx');
    expect(screen.getByRole('alert').textContent).toMatch(/PDF or a picture/);
    expect(button('Read the bill').disabled).toBe(true);
    choose('bill.pdf');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(button('Read the bill').disabled).toBe(false);
  });

  it('shows what was read, the checks, and a form to correct', async () => {
    render(<ReadBillPage />);
    const file = choose();
    fireEvent.click(button('Read the bill'));
    expect(screen.getByRole('status').textContent).toBe('Reading bill.pdf…');
    expect(button('Enter it by hand').disabled).toBe(true);
    await waitFor(() => expect(screen.getByLabelText('The bill to save')).toBeTruthy());

    expect(api.send.mock.calls).toEqual([['/api/v1/ai/bill/files', file, 'bill.pdf']]);

    const printed = within(screen.getByLabelText('As printed on the document'));
    expect(printed.getByText('Nile Paper Co. (tax no. 123-456)')).toBeTruthy();
    expect(printed.getByText('$1,482.00')).toBeTruthy();
    expect(printed.queryByText('Discount')).toBeNull();
    const checks = within(screen.getByLabelText('Checks on the reading'));
    expect(checks.getByText(/but the total says 1490\.00/)).toBeTruthy();
    expect(checks.getByText(/Every line’s amount matches/)).toBeTruthy();

    // The one supplier whose name is the bill's is chosen; a near miss would not be.
    expect(field('Supplier').value).toBe('v-1');
    expect(field('Supplier’s reference').value).toBe('INV-2041');
    expect(field('Bill date').value).toBe('2026-11-20');
    expect(field('Line 1 quantity').value).toBe('10');
    expect(field('Line 2 unit price').value).toBe('95');
    expect(screen.queryByLabelText('Bill (PDF or picture)')).toBeNull();
  });

  it('saves the corrected reading as a draft bill and attaches the document', async () => {
    render(<ReadBillPage />);
    const file = await readIt();
    fireEvent.change(field('Line 1 quantity'), { target: { value: '12' } });
    fireEvent.click(button('Add a line'));
    fireEvent.change(field('Line 3 description'), { target: { value: 'Pallet' } });
    fireEvent.change(field('Line 3 unit price'), { target: { value: '20' } });
    fireEvent.click(screen.getByLabelText('Remove line 2'));
    fireEvent.click(button('Save as draft bill'));
    await waitFor(() => expect(screen.getByLabelText('Draft bill saved')).toBeTruthy());

    expect(duplicateLookups().at(-1)).toMatchObject([
      'Invoice',
      { filter: { supplier_id: 'v-1', supplier_invoice_ref: 'INV-2041' } },
    ]);
    expect(api.create.mock.calls[0]).toEqual([
      'Invoice',
      {
        invoice_type: 'purchase',
        status: 'draft',
        supplier_id: 'v-1',
        invoice_date: '2026-11-20',
        due_at: '2026-12-20',
        supplier_invoice_ref: 'INV-2041',
        items: [
          { description: 'A4 paper', quantity: 12, unit_price: 120.5 },
          { description: 'Pallet', quantity: 1, unit_price: 20 },
        ],
      },
    ]);
    expect(api.attach.mock.calls).toEqual([['Invoice', 'b-9', file]]);

    const saved = within(screen.getByLabelText('Draft bill saved'));
    expect(saved.getByText(/The ERP priced it at \$1,482\.00/)).toBeTruthy();
    expect(saved.getByText('Matches')).toBeTruthy();
    expect(saved.getByText('The document is attached to the bill.')).toBeTruthy();
    expect(saved.getByText('Open the bill').getAttribute('href')).toBe(
      '/erp/finance/bills?record=b-9',
    );
  });

  it('refreshes the list of bills once a bill is saved', async () => {
    const reads = vi.fn(() => Promise.resolve([]));
    const Bills = () => {
      useErpResource('entity:Invoice:purchase', reads);
      return null;
    };
    render(
      <>
        <Bills />
        <ReadBillPage />
      </>,
    );
    api.attach.mockRejectedValue(new Error('the file store is down'));
    await readIt();
    expect(reads).toHaveBeenCalledTimes(1);
    fireEvent.click(button('Save as draft bill'));
    await waitFor(() => expect(screen.getByLabelText('Draft bill saved')).toBeTruthy());
    await waitFor(() => expect(reads).toHaveBeenCalledTimes(2));
  });

  it('says when the ERP prices the bill differently from the document', async () => {
    api.create.mockResolvedValue({ id: 'b-9', subtotal: 1300, tax: 0, total: 1300 });
    api.attach.mockRejectedValue(new ErpApiError('no', 409));
    render(<ReadBillPage />);
    await readIt();
    fireEvent.click(button('Save as draft bill'));
    await waitFor(() => expect(screen.getByLabelText('Draft bill saved')).toBeTruthy());
    expect(
      screen.getByText(
        /The document says \$1,482\.00, which is \$182\.00 more than the ERP’s total/,
      ),
    ).toBeTruthy();
    expect(screen.getByText(/could not be attached/)).toBeTruthy();
  });

  it('leaves the supplier to the person when none is named exactly so', async () => {
    api.list.mockImplementation((entity) =>
      Promise.resolve(
        entity === 'Vendor'
          ? { items: [{ id: 'v-7', name: 'Nile Paper Trading' }] }
          : { items: [] },
      ),
    );
    render(<ReadBillPage />);
    await readIt();
    expect(field('Supplier').value).toBe('');
    expect(screen.getByText(/No supplier is named exactly “Nile Paper Co\.”/)).toBeTruthy();

    fireEvent.click(button('Save as draft bill'));
    expect(screen.getByRole('alert').textContent).toBe('Choose the supplier.');
    expect(api.create).not.toHaveBeenCalled();

    fireEvent.click(button('Nile Paper Trading'));
    expect(field('Supplier').value).toBe('v-7');
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('warns before entering the same bill twice', async () => {
    api.list.mockImplementation((entity) =>
      Promise.resolve(
        entity === 'Vendor'
          ? { items: [{ id: 'v-1', name: 'Nile Paper Co' }] }
          : { items: [{ id: 'b-1', invoice_number: 'BILL-0007', status: 'sent' }] },
      ),
    );
    render(<ReadBillPage />);
    await readIt();
    fireEvent.click(button('Save as draft bill'));
    await waitFor(() =>
      expect(screen.getByText(/already entered \(BILL-0007, sent\)/)).toBeTruthy(),
    );
    expect(api.create).not.toHaveBeenCalled();
    expect(screen.getByText('Open it').getAttribute('href')).toBe('/erp/finance/bills?record=b-1');

    fireEvent.click(button('Save this one too'));
    await waitFor(() => expect(screen.getByLabelText('Draft bill saved')).toBeTruthy());
    expect(api.create).toHaveBeenCalledTimes(1);
  });

  it('says so when the document is not a bill', async () => {
    api.send.mockResolvedValue(
      reading({
        ...paper,
        is_bill: false,
        document_kind: 'quotation',
        supplier_name: '',
        lines: [],
      }),
    );
    render(<ReadBillPage />);
    choose();
    fireEvent.click(button('Read the bill'));
    await waitFor(() => expect(screen.getByLabelText('Not a supplier bill')).toBeTruthy());
    expect(screen.getByText(/It looks like: quotation\./)).toBeTruthy();
    expect(screen.queryByLabelText('The bill to save')).toBeNull();
    expect(api.list).not.toHaveBeenCalled();

    fireEvent.click(button('Read another document'));
    expect(screen.getByLabelText('Bill (PDF or picture)')).toBeTruthy();
  });

  it('explains a failed reading or save and keeps the form', async () => {
    api.send.mockRejectedValueOnce(
      new ErpApiError('raw', 400, undefined, { reason: 'not_configured' }),
    );
    render(<ReadBillPage />);
    choose();
    fireEvent.click(button('Read the bill'));
    await waitFor(() => expect(screen.getByRole('alert').textContent).toMatch(/not set up/));
    expect(button('Read the bill').disabled).toBe(false);

    fireEvent.click(button('Read the bill'));
    await waitFor(() => expect(screen.getByLabelText('The bill to save')).toBeTruthy());
    api.create.mockRejectedValue(
      new ErpApiError('each line needs a product or a description', 422),
    );
    fireEvent.click(button('Save as draft bill'));
    await waitFor(() =>
      expect(screen.getByRole('alert').textContent).toBe(
        'each line needs a product or a description',
      ),
    );
    expect(field('Line 1 quantity').value).toBe('10');
    expect(button('Save as draft bill').disabled).toBe(false);
  });

  it('enters a bill by hand, with nothing read, as a landed cost', async () => {
    render(<ReadBillPage />);
    fireEvent.click(button('Enter it by hand'));
    expect(screen.queryByLabelText('Bill (PDF or picture)')).toBeNull();
    expect(screen.queryByLabelText('As printed on the document')).toBeNull();
    expect(screen.getByLabelText('The bill to save')).toBeTruthy();
    expect(field('Supplier').value).toBe('');
    expect(screen.getByText('Choose the supplier this bill is from.')).toBeTruthy();
    expect(field('Bill date').value).toBe(localIsoDay());
    expect(field('Line 1 description').value).toBe('');
    expect(field('Line 1 quantity').value).toBe('1');
    expect(screen.queryByLabelText('Line 2 description')).toBeNull();
    expect(field('Prices include tax').value).toBe('company');
    expect(api.send).not.toHaveBeenCalled();
    expect(api.request).not.toHaveBeenCalled();

    fireEvent.change(field('Supplier'), { target: { value: 'v-3' } });
    fireEvent.change(field('Supplier’s reference'), { target: { value: 'FR-88' } });
    fireEvent.change(field('Bill date'), { target: { value: '2026-12-01' } });
    fireEvent.change(field('Line 1 description'), { target: { value: 'Sea freight' } });
    fireEvent.change(field('Line 1 unit price'), { target: { value: '400' } });
    fireEvent.change(field('Line 1 booked to'), { target: { value: 'landed' } });
    fireEvent.change(field('Prices include tax'), { target: { value: 'no' } });
    fireEvent.click(button('Save as draft bill'));
    await waitFor(() => expect(screen.getByLabelText('Draft bill saved')).toBeTruthy());

    expect(duplicateLookups().at(-1)).toMatchObject([
      'Invoice',
      { filter: { supplier_id: 'v-3', supplier_invoice_ref: 'FR-88' } },
    ]);
    expect(api.create.mock.calls[0]).toEqual([
      'Invoice',
      {
        invoice_type: 'purchase',
        status: 'draft',
        supplier_id: 'v-3',
        invoice_date: '2026-12-01',
        supplier_invoice_ref: 'FR-88',
        raw_payload: { prices_include_tax: false },
        items: [{ description: 'Sea freight', quantity: 1, unit_price: 400, landed_cost: true }],
      },
    ]);
    expect(api.attach).not.toHaveBeenCalled();
    const saved = within(screen.getByLabelText('Draft bill saved'));
    expect(saved.getByText(/The ERP priced it at \$1,482\.00/)).toBeTruthy();
    expect(saved.queryByText('Matches')).toBeNull();
    expect(saved.queryByText(/document/)).toBeNull();

    fireEvent.click(button('Enter another bill'));
    expect(screen.getByLabelText('Bill (PDF or picture)')).toBeTruthy();
    expect(screen.queryByLabelText('The bill to save')).toBeNull();
  });

  it('checks a bill entered by hand and warns before entering it twice', async () => {
    api.list.mockImplementation((entity) =>
      Promise.resolve(
        entity === 'Invoice'
          ? { items: [{ id: 'b-2', invoice_number: 'BILL-0011', status: 'draft' }] }
          : { items: [] },
      ),
    );
    render(<ReadBillPage />);
    fireEvent.click(button('Enter it by hand'));
    fireEvent.click(button('Save as draft bill'));
    const listed = within(screen.getByRole('alert')).getAllByRole('listitem');
    expect(listed.map((item) => item.textContent)).toEqual([
      'Choose the supplier.',
      'Line 1 needs a description.',
      'Line 1 needs a price.',
    ]);
    expect(api.list.mock.calls.filter(([entity]) => entity === 'Invoice')).toEqual([]);

    fireEvent.change(field('Supplier'), { target: { value: 'v-4' } });
    fireEvent.change(field('Supplier’s reference'), { target: { value: 'DU-1' } });
    fireEvent.change(field('Line 1 description'), { target: { value: 'Office chairs' } });
    fireEvent.change(field('Line 1 unit price'), { target: { value: '75' } });
    fireEvent.change(field('Prices include tax'), { target: { value: 'yes' } });
    fireEvent.click(button('Save as draft bill'));
    await waitFor(() =>
      expect(screen.getByText(/already entered \(BILL-0011, draft\)/)).toBeTruthy(),
    );
    expect(api.create).not.toHaveBeenCalled();

    fireEvent.click(button('Save this one too'));
    await waitFor(() => expect(screen.getByLabelText('Draft bill saved')).toBeTruthy());
    expect(api.create.mock.calls[0]?.[1]).toMatchObject({
      supplier_id: 'v-4',
      invoice_date: localIsoDay(),
      raw_payload: { prices_include_tax: true },
      items: [{ description: 'Office chairs', quantity: 1, unit_price: 75 }],
    });
  });

  it('asks before a bill it read is thrown away unedited, then starts over', async () => {
    render(<ReadBillPage />);
    await readIt();
    fireEvent.click(button('Start over'));
    expect(screen.getByLabelText('The bill to save')).toBeTruthy();
    const ask = screen.getByRole('alertdialog', { name: 'Start over?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Start over' }));
    expect(screen.getByLabelText('Bill (PDF or picture)')).toBeTruthy();
    expect(screen.queryByLabelText('The bill to save')).toBeNull();
    expect(button('Read the bill').disabled).toBe(true);
  });

  it('books lines as the supplier’s last bill was, until the person changes one', async () => {
    api.list.mockImplementation((entity, params) =>
      Promise.resolve(
        entity === 'Account'
          ? {
              items: [
                {
                  id: 'a-ins',
                  account_code: '6500',
                  account_name: 'Insurance',
                  account_type: 'expense',
                },
              ],
              total: 1,
            }
          : entity === 'Invoice' &&
              !('supplier_invoice_ref' in (params as { filter: Record<string, unknown> }).filter)
            ? {
                items: [
                  {
                    id: 'b-1',
                    status: 'paid',
                    items: [{ description: 'Premium', account_id: 'a-ins' }],
                  },
                ],
              }
            : { items: [] },
      ),
    );
    render(<ReadBillPage />);
    fireEvent.click(button('Enter it by hand'));
    fireEvent.change(field('Supplier'), { target: { value: 'v-5' } });
    fireEvent.change(field('Line 1 description'), { target: { value: 'Premium 2027' } });
    fireEvent.change(field('Line 1 unit price'), { target: { value: '100' } });
    await waitFor(() => expect(field('Line 1 booked to').value).toBe('account:a-ins'));
    fireEvent.click(button('Add a line'));
    fireEvent.change(field('Line 2 description'), { target: { value: 'Safe' } });
    fireEvent.change(field('Line 2 unit price'), { target: { value: '900' } });
    fireEvent.change(field('Line 2 tax rate'), { target: { value: '5' } });
    fireEvent.change(field('Line 2 booked to'), { target: { value: 'asset:equipment' } });
    fireEvent.click(button('Save as draft bill'));
    await waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    expect(api.create.mock.calls[0]?.[1]['items']).toEqual([
      { description: 'Premium 2027', quantity: 1, unit_price: 100, account_id: 'a-ins' },
      {
        description: 'Safe',
        quantity: 1,
        unit_price: 900,
        tax_rate: 5,
        fixed_asset: true,
        asset_category: 'equipment',
      },
    ]);
  });

  it('asks for no tax rate from a supplier that charges none, and keeps the tax number read', async () => {
    api.get.mockImplementation((_entity, id) =>
      Promise.resolve({ id, name: 'Corner shop', tax_treatment: 'not_registered' }),
    );
    render(<ReadBillPage />);
    await readIt();
    await waitFor(() => expect(screen.getByText(/Corner shop charges no tax/)).toBeTruthy());
    expect(screen.queryByLabelText('Line 1 tax rate')).toBeNull();
    fireEvent.click(button('Save it to the supplier'));
    await waitFor(() =>
      expect(api.update).toHaveBeenCalledWith('Vendor', 'v-1', { tax_id: '123-456' }),
    );
  });
});
