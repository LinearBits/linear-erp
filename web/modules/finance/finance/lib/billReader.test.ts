import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';

const api = vi.hoisted(() => ({
  upload: vi.fn<(file: Blob, name: string, signal?: AbortSignal) => Promise<unknown>>(),
  request: vi.fn<(path: string, options: unknown) => Promise<unknown>>(),
  list: vi.fn<(entity: string, params: unknown) => Promise<unknown>>(),
  create: vi.fn<(entity: string, record: unknown) => Promise<unknown>>(),
  update: vi.fn<(entity: string, id: string, record: unknown) => Promise<unknown>>(),
}));

vi.mock('@erp-platform/api/client', () => ({
  uploadErpFile: (file: Blob, name: string, signal?: AbortSignal) => api.upload(file, name, signal),
  erpRequest: (path: string, options: unknown) => api.request(path, options),
  listEntities: (entity: string, params: unknown) => api.list(entity, params),
  createEntity: (entity: string, record: unknown) => api.create(entity, record),
  updateEntity: (entity: string, id: string, record: unknown) => api.update(entity, id, record),
}));

import {
  billPayload,
  draftOf,
  draftProblems,
  emptyDraft,
  fileProblem,
  findDuplicate,
  findSuppliers,
  readBill,
  readingError,
  saveBill,
  sureSupplier,
  totalGap,
  type BillDraft,
  type ExtractedBill,
} from './billReader';

const paper: ExtractedBill = {
  is_bill: true,
  document_kind: 'tax invoice',
  supplier_name: 'Nile Paper Co.',
  bill_number: 'INV-2041',
  bill_date: '2026-11-20',
  due_date: '2026-12-20',
  currency: 'EGP',
  payment_terms: 'Net 30',
  purchase_order: 'PO-77',
  lines: [
    { description: 'A4 paper', quantity: 10, unit_price: 120.5, discount: 5, amount: 1200 },
    { description: 'Delivery', quantity: null, unit_price: null, discount: null, amount: 95 },
    { description: 'Pens', quantity: null, unit_price: 3, discount: null, amount: null },
  ],
  subtotal: 1295,
  discount: null,
  tax: 181.3,
  other_charges: null,
  total: 1476.3,
  uncertain: [],
};

const draft = (over: Partial<BillDraft> = {}): BillDraft => ({
  ...draftOf(paper),
  supplierId: 'v-1',
  ...over,
});

beforeEach(() => {
  for (const mock of Object.values(api)) mock.mockReset();
});

describe('fileProblem', () => {
  const MB = 1024 * 1024;
  it('takes a PDF or a picture within the server limits', () => {
    expect(fileProblem({ name: 'Bill.PDF', size: 10 * MB })).toBeNull();
    expect(fileProblem({ name: 'scan.jpeg', size: 5 * MB })).toBeNull();
    expect(fileProblem({ name: 'bill.pdf', size: 10 * MB + 1 })).toMatch(/10 MB/);
    expect(fileProblem({ name: 'scan.png', size: 5 * MB + 1 })).toMatch(/5 MB/);
    expect(fileProblem({ name: 'bill.docx', size: 10 })).toMatch(/PDF or a picture/);
    expect(fileProblem({ name: 'bill', size: 10 })).toMatch(/PDF or a picture/);
    expect(fileProblem({ name: 'bill.pdf', size: 0 })).toMatch(/empty/);
  });
});

describe('readBill', () => {
  it('stores the document, then has it read by its key', async () => {
    const stored = {
      key: 't/c/abc.pdf',
      url: '/files/abc.pdf?sig=1',
      filename: 'bill.pdf',
      size: 9,
    };
    const reading = { bill: paper, checks: [] };
    api.upload.mockResolvedValue(stored);
    api.request.mockImplementation((path) =>
      Promise.resolve(
        path === '/api/v1/ai/assistant' ? { data: { available: true } } : { data: reading },
      ),
    );
    const file = new File(['%PDF-1.7'], 'bill.pdf');

    await expect(readBill(file)).resolves.toEqual({ file: stored, reading });
    expect(api.upload.mock.calls[0]?.slice(0, 2)).toEqual([file, 'bill.pdf']);
    expect(api.request.mock.calls[1]?.[0]).toBe('/api/v1/ai/bill');
    expect(api.request.mock.calls[1]?.[1]).toMatchObject({
      method: 'POST',
      read: true,
      body: { file_key: 't/c/abc.pdf' },
    });
  });

  it('does not ask for a reading when the upload fails', async () => {
    api.request.mockResolvedValue({ data: { available: true } });
    api.upload.mockRejectedValue(new ErpApiError('this file type is not allowed', 422));
    await expect(readBill(new File(['x'], 'bill.pdf'))).rejects.toThrow(
      'this file type is not allowed',
    );
    expect(api.request.mock.calls.map((call) => call[0])).toEqual(['/api/v1/ai/assistant']);
  });

  it('stores nothing on a server that cannot read documents', async () => {
    api.request.mockResolvedValue({ data: { available: false, reason: 'not_configured' } });
    await expect(readBill(new File(['x'], 'bill.pdf'))).rejects.toThrow(
      'Reading bills is not set up on this server.',
    );
    expect(api.upload).not.toHaveBeenCalled();
  });

  it('still tries when it cannot ask, or when only the assistant is closed to the role', async () => {
    const stored = { key: 't/c/a.pdf', url: '/files/a.pdf', filename: 'bill.pdf', size: 1 };
    api.upload.mockResolvedValue(stored);
    api.request.mockImplementation((path) =>
      path === '/api/v1/ai/assistant'
        ? Promise.reject(new ErpApiError('offline', 503))
        : Promise.resolve({ data: { bill: paper, checks: [] } }),
    );
    await expect(readBill(new File(['x'], 'bill.pdf'))).resolves.toMatchObject({ file: stored });

    api.request.mockImplementation((path) =>
      Promise.resolve(
        path === '/api/v1/ai/assistant'
          ? { data: { available: false, reason: 'no_access' } }
          : { data: { bill: paper, checks: [] } },
      ),
    );
    await expect(readBill(new File(['x'], 'bill.pdf'))).resolves.toMatchObject({ file: stored });
  });
});

describe('draftOf', () => {
  it('starts the form from what was read, working nothing out', () => {
    expect(draftOf(paper)).toEqual({
      supplierId: '',
      reference: 'INV-2041',
      billDate: '2026-11-20',
      dueDate: '2026-12-20',
      currency: 'EGP',
      notes: 'Purchase order PO-77. Terms: Net 30',
      pricesIncludeTax: 'company',
      lines: [
        {
          description: 'A4 paper',
          quantity: '10',
          unitPrice: '120.5',
          discount: '5',
          taxRate: '',
          booking: null,
          costCenterId: '',
        },
        // Priced only by its amount: one unit at that amount.
        {
          description: 'Delivery',
          quantity: '1',
          unitPrice: '95',
          discount: '',
          taxRate: '',
          booking: null,
          costCenterId: '',
        },
        // A price without a quantity is one unit.
        {
          description: 'Pens',
          quantity: '1',
          unitPrice: '3',
          discount: '',
          taxRate: '',
          booking: null,
          costCenterId: '',
        },
      ],
    });
  });
});

describe('emptyDraft', () => {
  it('starts a bill entered by hand on the day given, with one empty line', () => {
    expect(emptyDraft('2026-12-09')).toEqual({
      supplierId: '',
      reference: '',
      billDate: '2026-12-09',
      dueDate: '',
      currency: '',
      notes: '',
      pricesIncludeTax: 'company',
      lines: [
        {
          description: '',
          quantity: '1',
          unitPrice: '',
          discount: '',
          taxRate: '',
          booking: null,
          costCenterId: '',
        },
      ],
    });
    expect(draftProblems(emptyDraft('2026-12-09'))).toEqual([
      'Choose the supplier.',
      'Line 1 needs a description.',
      'Line 1 needs a price.',
    ]);
  });
});

describe('draftProblems', () => {
  it('passes a complete draft', () => {
    expect(draftProblems(draft())).toEqual([]);
  });

  it('names what stops a save', () => {
    const problems = draftProblems(
      draft({
        supplierId: '',
        billDate: '',
        currency: 'E£',
        lines: [
          {
            description: ' ',
            quantity: '0',
            unitPrice: 'ten',
            discount: '-1',
            taxRate: '140',
            booking: null,
            costCenterId: '',
          },
        ],
      }),
    );
    expect(problems).toEqual([
      'Choose the supplier.',
      'Give the bill date.',
      'The currency is a three-letter code, or empty for the company currency.',
      'Line 1 needs a description.',
      'Line 1 needs a quantity above zero.',
      'Line 1 needs a price.',
      'Line 1 has a discount that is not an amount.',
      'Line 1 has a tax rate that is not between 0 and 100.',
    ]);
    expect(draftProblems(draft({ lines: [] }))).toEqual(['Add at least one line.']);
    expect(draftProblems(draft({ dueDate: '2026-11-01' }))).toEqual([
      'The due date is before the bill date.',
    ]);
  });
});

describe('billPayload', () => {
  it('is a draft purchase invoice priced by the ERP from its lines', () => {
    expect(billPayload(draft({ notes: '  ' }), 'USD')).toEqual({
      invoice_type: 'purchase',
      status: 'draft',
      supplier_id: 'v-1',
      invoice_date: '2026-11-20',
      due_at: '2026-12-20',
      supplier_invoice_ref: 'INV-2041',
      currency: 'EGP',
      items: [
        { description: 'A4 paper', quantity: 10, unit_price: 120.5, discount: 5 },
        { description: 'Delivery', quantity: 1, unit_price: 95 },
        { description: 'Pens', quantity: 1, unit_price: 3 },
      ],
    });
  });

  it('sends no currency for the company currency, and no empty fields', () => {
    const payload = billPayload(draft({ currency: ' egp ', dueDate: '', reference: ' ' }), 'EGP');
    expect(payload).not.toHaveProperty('currency');
    expect(payload).not.toHaveProperty('due_at');
    expect(payload).not.toHaveProperty('supplier_invoice_ref');
    expect(payload).not.toHaveProperty('total');
    expect(payload).not.toHaveProperty('raw_payload');
    expect(payload['notes']).toBe('Purchase order PO-77. Terms: Net 30');
  });

  it('says where each line is booked and the tax rate it states', () => {
    const base = draft();
    const bookings = ['account:a-1', 'landed', 'asset:computers'];
    const lines = base.lines.map((line, i) => ({
      ...line,
      booking: bookings[i] ?? null,
      taxRate: i === 0 ? '0' : '',
    }));
    expect(billPayload({ ...base, lines }, 'EGP')['items']).toEqual([
      {
        description: 'A4 paper',
        quantity: 10,
        unit_price: 120.5,
        discount: 5,
        tax_rate: 0,
        account_id: 'a-1',
      },
      { description: 'Delivery', quantity: 1, unit_price: 95, landed_cost: true },
      {
        description: 'Pens',
        quantity: 1,
        unit_price: 3,
        fixed_asset: true,
        asset_category: 'computers',
      },
    ]);
  });

  it('books lines left alone as the supplier’s last bill was', () => {
    const last = [
      { description: 'delivery', booking: 'category:transport' },
      { description: 'toner', booking: 'account:a-9' },
    ];
    const items = billPayload(draft(), 'EGP', last)['items'];
    expect(items).toMatchObject([
      { description: 'A4 paper', expense_category: 'transport' },
      { description: 'Delivery', expense_category: 'transport' },
      { description: 'Pens', expense_category: 'transport' },
    ]);
  });

  it('says whether prices include tax only when it was chosen', () => {
    expect(billPayload(draft({ pricesIncludeTax: 'yes' }), 'EGP')['raw_payload']).toEqual({
      prices_include_tax: true,
    });
    expect(billPayload(draft({ pricesIncludeTax: 'no' }), 'EGP')['raw_payload']).toEqual({
      prices_include_tax: false,
    });
    expect(billPayload(draft({ pricesIncludeTax: 'company' }), 'EGP')).not.toHaveProperty(
      'raw_payload',
    );
  });
});

describe('suppliers', () => {
  const page = (...names: readonly string[]) => ({
    items: names.map((name, index) => ({ id: `v-${index + 1}`, name })),
  });

  it('looks suppliers up by the name on the bill, the exact one first', async () => {
    api.list.mockResolvedValue(page('Nile Paper Trading', 'NILE PAPER CO'));
    const found = await findSuppliers(' Nile Paper Co. ');
    expect(api.list.mock.calls[0]).toMatchObject([
      'Vendor',
      { q: 'Nile Paper Co.', searchFields: ['name'], fields: ['id', 'name'] },
    ]);
    expect(found.map((supplier) => supplier.id)).toEqual(['v-2', 'v-1']);
    expect(sureSupplier(found, 'Nile Paper Co.')).toBe('v-2');
  });

  it('preselects only a supplier whose name is the one on the bill', () => {
    const near = [{ id: 'v-1', name: 'Nile Paper Trading' }];
    expect(sureSupplier(near, 'Nile Paper Co.')).toBe('');
    const twins = [
      { id: 'v-1', name: 'Nile Paper Co' },
      { id: 'v-2', name: 'nile paper co.' },
    ];
    expect(sureSupplier(twins, 'Nile Paper Co.')).toBe('');
    expect(sureSupplier([], 'Nile Paper Co.')).toBe('');
  });

  it('asks nothing for a bill without a supplier name', async () => {
    await expect(findSuppliers('  ')).resolves.toEqual([]);
    expect(api.list).not.toHaveBeenCalled();
  });
});

describe('findDuplicate', () => {
  it('finds a live bill of the supplier with the same reference', async () => {
    api.list.mockResolvedValue({
      items: [
        { id: 'b-0', invoice_number: 'BILL-1', status: 'cancelled' },
        { id: 'b-1', invoice_number: 'BILL-2', status: 'sent' },
      ],
    });
    await expect(findDuplicate('v-1', ' INV-2041 ')).resolves.toEqual({
      id: 'b-1',
      number: 'BILL-2',
      status: 'sent',
    });
    expect(api.list.mock.calls[0]).toMatchObject([
      'Invoice',
      {
        filter: { invoice_type: 'purchase', supplier_id: 'v-1', supplier_invoice_ref: 'INV-2041' },
      },
    ]);
  });

  it('is nothing without a reference, or when only cancelled bills match', async () => {
    await expect(findDuplicate('v-1', ' ')).resolves.toBeNull();
    expect(api.list).not.toHaveBeenCalled();
    api.list.mockResolvedValue({ items: [{ id: 'b-0', status: 'voided' }] });
    await expect(findDuplicate('v-1', 'INV-1')).resolves.toBeNull();
  });
});

describe('saveBill', () => {
  it('saves the bill, then attaches the document', async () => {
    api.create.mockResolvedValue({ id: 'b-9', subtotal: 1300, tax: 182, total: 1482 });
    api.update.mockResolvedValue({ id: 'b-9' });
    await expect(saveBill({ invoice_type: 'purchase' }, '/files/abc.pdf?sig=1')).resolves.toEqual({
      id: 'b-9',
      subtotal: 1300,
      tax: 182,
      total: 1482,
      attached: true,
    });
    expect(api.create.mock.calls[0]).toEqual(['Invoice', { invoice_type: 'purchase' }]);
    expect(api.update.mock.calls[0]).toEqual([
      'Invoice',
      'b-9',
      { attachments: ['/files/abc.pdf?sig=1'] },
    ]);
  });

  it('keeps the bill when the document cannot be attached, and says so', async () => {
    api.create.mockResolvedValue({ id: 'b-9', total: 10 });
    api.update.mockRejectedValue(new ErpApiError('attachments is not editable', 409));
    await expect(saveBill({}, '/files/abc.pdf')).resolves.toMatchObject({
      id: 'b-9',
      attached: false,
    });
  });

  it('attaches nothing to a bill entered by hand', async () => {
    api.create.mockResolvedValue({ id: 'b-10', subtotal: 50, tax: 7, total: 57 });
    await expect(saveBill({ invoice_type: 'purchase' })).resolves.toEqual({
      id: 'b-10',
      subtotal: 50,
      tax: 7,
      total: 57,
      attached: false,
    });
    expect(api.update).not.toHaveBeenCalled();
  });

  it('fails when the bill itself is refused', async () => {
    api.create.mockRejectedValue(new ErpApiError('currency EGP is not enabled', 422));
    await expect(saveBill({}, '/files/abc.pdf')).rejects.toThrow('currency EGP is not enabled');
    expect(api.update).not.toHaveBeenCalled();
  });
});

describe('totalGap', () => {
  it('is how far the ERP total is from the printed one', () => {
    expect(totalGap(1482, 1482)).toBeNull();
    expect(totalGap(1482.004, 1482)).toBeNull();
    expect(totalGap(1300, 1482)).toBe(-182);
    expect(totalGap(1500.5, 1482)).toBe(18.5);
    expect(totalGap(1482, null)).toBeNull();
  });
});

describe('readingError', () => {
  it('explains the refusals the server names', () => {
    const failure = (status: number, reason?: string) =>
      new ErpApiError('raw', status, undefined, reason ? { reason } : undefined);
    expect(readingError(failure(400, 'refused'))).toMatch(/by hand/);
    expect(readingError(failure(400, 'not_configured'))).toMatch(/not set up/);
    expect(readingError(failure(429))).toMatch(/AI budget/);
    expect(readingError(failure(403))).toMatch(/may not enter/);
    expect(readingError(failure(422))).toBe('raw');
    expect(readingError(null)).toMatch(/could not be read/);
  });
});
