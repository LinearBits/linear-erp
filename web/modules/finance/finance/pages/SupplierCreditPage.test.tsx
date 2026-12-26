// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { billsSurface } from '../surfaces/moneySurfaces';
import { supplierCreditsSurface } from '../surfaces/supplierCreditsSurface';
import SupplierCreditPage from './SupplierCreditPage';

const call = vi.hoisted(() =>
  vi.fn<(name: string, args: Record<string, unknown>) => Promise<unknown>>(),
);

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (name: string, args: Record<string, unknown>) => call(name, args),
}));
vi.mock('@erp/components/RefPicker', () => ({ RefPicker: () => <input aria-label="bill" /> }));

const PREVIEW = {
  bill_id: 'b-1',
  bill_number: 'BILL-000007',
  bill_date: '2026-11-20',
  supplier_id: 'v-1',
  supplier_name: 'Office World',
  currency: 'USD',
  total: 164,
  balance_due: 164,
  credited: 0,
  lines: [
    {
      line: 0,
      description: 'Rent',
      booked_to: '6100 Rent Expense',
      amount: 100,
      tax: 14,
      left: 60,
    },
    { line: 1, description: 'Books', amount: 50, tax: 0, left: 50 },
  ],
  drafts: [{ id: 'n-9', total: 12 }],
};

const open = (bill = 'b-1') =>
  render(
    <MemoryRouter initialEntries={[`/erp/finance/supplier-credit?bill=${bill}`]}>
      <SupplierCreditPage />
    </MemoryRouter>,
  );
const type = (label: string | RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

beforeEach(() => {
  call.mockReset();
  invalidateErpResources('');
});
afterEach(cleanup);

it('records a credit once, with what is left of each line as the limit', async () => {
  let failed = false;
  call.mockImplementation((name) => {
    if (name === 'previewSupplierCreditNote') return Promise.resolve(PREVIEW);
    if (!failed) {
      failed = true;
      return Promise.reject(new Error('The connection was lost.'));
    }
    return Promise.resolve({
      credit_note_id: 'n-1',
      credit_note_number: 'PCN-000001',
      bill_number: 'BILL-000007',
      status: 'sent',
      currency: 'USD',
      total: 55.6,
      applied_to_bill: 55.6,
      applied_elsewhere: 0,
      left_with_supplier: 0,
      bill_balance: 108.4,
    });
  });
  open();
  await screen.findByText(/waiting to be issued/);
  type('Credit before tax, Rent', '61');
  press('Record credit note');
  expect(await screen.findByText(/Only \$60\.00 is left/)).toBeTruthy();

  type('Credit before tax, Rent', '40');
  type('Credit before tax, Books', '10');
  expect(screen.getByText(/With tax, about \$55\.60/)).toBeTruthy();
  press('Record credit note');
  expect(await screen.findByText('Say why the supplier credited it.')).toBeTruthy();
  type(/^Reason/, 'Billed at the old price');
  press('Record credit note');
  expect(await screen.findByText('The connection was lost.')).toBeTruthy();
  press('Record credit note');
  expect(await screen.findByText(/\$55\.60 came off BILL-000007/)).toBeTruthy();

  const sent = call.mock.calls.filter(([name]) => name === 'createSupplierCreditNote');
  expect(sent).toHaveLength(2);
  expect(sent[0]).toEqual(sent[1]);
  expect(sent[1]?.[1]).toMatchObject({
    bill_id: 'b-1',
    lines: [
      { line: 0, amount: 40 },
      { line: 1, amount: 10 },
    ],
    reason: 'Billed at the old price',
  });
});

it('says why a bill cannot be credited', async () => {
  call.mockRejectedValue(new Error('the bill is still a draft: correct or cancel it'));
  open('b-2');
  await waitFor(() => expect(screen.getByText(/still a draft/)).toBeTruthy());
  expect(screen.queryByRole('button', { name: 'Record credit note' })).toBeNull();
});

it('lists drafts a supplier return left, which the bills list leaves out', () => {
  expect(supplierCreditsSurface.baseFilter).toEqual({ invoice_type: 'purchase_credit_note' });
  expect(supplierCreditsSurface.statusTabs).toContain('draft');
  expect(supplierCreditsSurface.actions?.map((a) => a.id)).toEqual(['issue', 'apply', 'cancel']);
  expect(billsSurface.baseFilter).toEqual({ invoice_type: 'purchase' });
});
