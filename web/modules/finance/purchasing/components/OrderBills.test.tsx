/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { OrderBills } from './OrderBills';

type Row = Record<string, unknown>;

const api = vi.hoisted(() => ({
  listEntities: vi.fn(),
  callErpFunction: vi.fn(),
}));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => () => true,
}));

/** Serves the order's receipts and bills; `pending` bills wait for their approval request. */
function serve(
  receipts: Row[],
  bills: Row[],
  billOrder: (payload: unknown) => Promise<unknown> = async () => ({}),
  pending: readonly string[] = [],
) {
  api.listEntities.mockImplementation(
    async (entity: string, query: { filter?: { id?: { $in?: string[] } } }) => {
      const ids = query.filter?.id?.$in ?? [];
      const items =
        entity === 'Invoice' ? bills.filter((bill) => ids.includes(String(bill['id']))) : receipts;
      return { items, total: items.length, page: 1, size: 200, hasMore: false };
    },
  );
  api.callErpFunction.mockImplementation(async (name: string, payload: unknown) => {
    if (name !== 'getPendingApprovals') return billOrder(payload);
    const ids = (payload as { record_ids: string[] }).record_ids;
    return {
      items: ids
        .filter((id) => pending.includes(id))
        .map((id) => ({ record_id: id, approval_id: `ap-${id}`, can_decide: true })),
    };
  });
}

function renderBills(orderId: string, canIssue = true) {
  render(
    <MemoryRouter>
      <OrderBills orderId={orderId} currency="USD" canIssue={canIssue} canReturn={canIssue} />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  resetErpResourcesForTests();
});

describe('OrderBills', () => {
  it("issues the order's draft receipt bills as the supplier's one invoice", async () => {
    const bills = [
      { id: 'bill-r1', status: 'draft', total: 5 },
      { id: 'bill-r2', status: 'draft', total: 10 },
    ];
    serve(
      [
        { id: 'r1', receipt_number: 'GRN-1' },
        { id: 'r2', receipt_number: 'GRN-2' },
      ],
      bills,
      async () => {
        for (const bill of bills)
          Object.assign(bill, { status: 'sent', supplier_invoice_ref: 'INV-9' });
        return { bills: bills.map(() => ({ status: 'sent' })), total: 15 };
      },
    );
    renderBills('billed');
    expect(await screen.findByText('GRN-1')).toBeTruthy();
    expect(screen.getAllByRole('link', { name: 'Return goods' })[1]?.getAttribute('href')).toBe(
      '/erp/inventory/return-to-supplier?receipt=r2',
    );
    expect(screen.getByText(/2 draft bills for \$15\.00/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Issue the bills' }));
    expect(await screen.findByText("Enter the supplier's invoice number.")).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Supplier invoice number'), {
      target: { value: ' INV-9 ' },
    });
    fireEvent.change(screen.getByLabelText('Invoice date'), { target: { value: '2026-12-01' } });
    fireEvent.change(screen.getByLabelText('Due date'), { target: { value: '2026-12-31' } });
    fireEvent.click(screen.getByRole('button', { name: 'Issue the bills' }));
    await waitFor(() =>
      expect(api.callErpFunction).toHaveBeenCalledWith(
        'billPurchaseOrder',
        expect.objectContaining({
          purchase_order_id: 'billed',
          supplier_invoice_ref: 'INV-9',
          invoice_date: '2026-12-01',
          due_at: '2026-12-31',
          total: 15,
        }),
        undefined,
        expect.objectContaining({ idempotencyKey: expect.any(String) }),
      ),
    );
    await waitFor(() =>
      expect(screen.queryByRole('button', { name: 'Issue the bills' })).toBeNull(),
    );
    expect(screen.getAllByText('Issued')).toHaveLength(2);
    expect(screen.getAllByText(/invoice INV-9/)).toHaveLength(2);
  });

  it('shows the server refusal and leaves the bills to accounts payable without the permission', async () => {
    serve(
      [{ id: 'r3', receipt_number: 'GRN-3' }],
      [{ id: 'bill-r3', status: 'draft', total: 4 }],
      () => Promise.reject(new Error('the draft bills come to 4.00, not 5.00')),
    );
    renderBills('refused');
    fireEvent.change(await screen.findByLabelText('Supplier invoice number'), {
      target: { value: 'INV-1' },
    });
    fireEvent.change(screen.getByLabelText('Invoice total (USD)'), { target: { value: '5' } });
    fireEvent.click(screen.getByRole('button', { name: 'Issue the bills' }));
    expect(await screen.findByText(/come to 4\.00, not 5\.00/)).toBeTruthy();
    cleanup();
    renderBills('refused', false);
    expect(await screen.findByRole('link', { name: 'Supplier bills' })).toBeTruthy();
    expect(screen.queryByLabelText('Supplier invoice number')).toBeNull();
  });

  it('waits for the approvers of a bill its approval chain holds instead of offering to issue it again', async () => {
    serve(
      [
        { id: 'r4', receipt_number: 'GRN-4' },
        { id: 'r5', receipt_number: 'GRN-5' },
      ],
      [
        { id: 'bill-r4', status: 'draft', total: 7, supplier_invoice_ref: 'INV-4' },
        { id: 'bill-r5', status: 'draft', total: 3 },
      ],
      undefined,
      ['bill-r4'],
    );
    renderBills('held');
    expect(await screen.findByText(/1 draft bill waits for approval in Approvals/)).toBeTruthy();
    expect(api.callErpFunction).toHaveBeenCalledWith(
      'getPendingApprovals',
      { record_type: 'supplier_bill', record_ids: ['bill-r4', 'bill-r5'] },
      expect.anything(),
    );
    expect(screen.getByRole('link', { name: 'Decide in Approvals' }).getAttribute('href')).toBe(
      '/erp/operations/approvals?record=ap-bill-r4',
    );
    expect(screen.getAllByText('Draft')).toHaveLength(1);
    expect(screen.queryByLabelText('Supplier invoice number')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Issue the bills' })).toBeNull();
    expect(api.callErpFunction).not.toHaveBeenCalledWith('billPurchaseOrder', expect.anything());
  });

  it('says approving issues the bills once every draft waits for approval', async () => {
    serve(
      [{ id: 'r6', receipt_number: 'GRN-6' }],
      [{ id: 'bill-r6', status: 'draft', total: 9 }],
      undefined,
      ['bill-r6'],
    );
    renderBills('all-held', false);
    expect(
      await screen.findByText(
        'The draft bill waits for approval in Approvals; approving issues it.',
      ),
    ).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Supplier bills' })).toBeNull();
  });

  it('says there is nothing to bill before any goods arrive', async () => {
    serve([], []);
    renderBills('empty');
    expect(await screen.findByText(/nothing to bill/)).toBeTruthy();
  });

  it('rejects non-finite invoice totals such as Infinity', async () => {
    serve(
      [{ id: 'r1', receipt_number: 'GRN-1' }],
      [{ id: 'bill-r1', status: 'draft', total: 10 }],
    );
    renderBills('inf');
    fireEvent.change(await screen.findByLabelText('Supplier invoice number'), {
      target: { value: 'INV-1' },
    });
    fireEvent.change(screen.getByLabelText(/^Invoice total/), { target: { value: '1e309' } });
    fireEvent.click(screen.getByRole('button', { name: 'Issue the bills' }));
    expect(await screen.findByText("Enter the total on the supplier's invoice.")).toBeTruthy();
    expect(api.callErpFunction).not.toHaveBeenCalledWith('billPurchaseOrder', expect.anything());
  });
});
