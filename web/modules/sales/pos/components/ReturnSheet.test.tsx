// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { refundExchangeCredit } from '../lib/posResolutionApi';
import { ReturnSheet } from './ReturnSheet';

const state = vi.hoisted(() => ({
  reads: new Map<string, unknown>(),
  errors: new Map<string, string>(),
  callErpFunction: vi.fn(async () => ({
    return_id: 'return-1',
    return_number: 'RET-1',
    net_refund: 10,
    refunds: [],
  })),
  announce: vi.fn(),
  reload: vi.fn(),
  queued: [] as Record<string, unknown>[],
  putOfflineEntry: vi.fn(async (entry: Record<string, unknown>) => entry),
}));

vi.mock('../lib/offlineQueue', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/offlineQueue')>()),
  captureOfflineQueueScope: () => ({ accountId: 'a', tenantId: 't', companyId: 'c' }),
  scopeIsCurrent: () => true,
  listOfflineEntries: async () => state.queued,
  putOfflineEntry: state.putOfflineEntry,
}));

vi.mock('../lib/posResolutionApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/posResolutionApi')>()),
  refundExchangeCredit: vi.fn(async () => ({ net_refund: 3 })),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data:
      key === null
        ? undefined
        : [...state.reads.entries()].find(([prefix]) => key.startsWith(prefix))?.[1],
    error:
      key === null
        ? null
        : ([...state.errors.entries()].find(([prefix]) => key.startsWith(prefix))?.[1] ?? null),
    errorStatus: null,
    loading: false,
    reload: state.reload,
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: state.callErpFunction,
  fetchEntitiesById: vi.fn(async () => []),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
}));
vi.mock('./ManagerApproval', async (importOriginal) => {
  const { ManagerApproval } = await importOriginal<typeof import('./ManagerApproval')>();
  return {
    ManagerApproval: (props: Parameters<typeof ManagerApproval>[0]) => (
      <>
        <ManagerApproval {...props} />
        <button tabIndex={0} type="button" onClick={() => props.onApproved('token-1')}>
          Approve it
        </button>
      </>
    ),
  };
});
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
  announce: state.announce,
}));

afterEach(() => {
  cleanup();
  state.reads.clear();
  state.errors.clear();
  state.callErpFunction.mockReset();
  state.callErpFunction.mockImplementation(async () => ({
    return_id: 'return-1',
    return_number: 'RET-1',
    net_refund: 10,
    refunds: [],
  }));
  state.announce.mockClear();
  state.reload.mockClear();
  state.putOfflineEntry.mockClear();
  state.queued = [];
});

const SALE = {
  id: 'sale-1',
  sale_number: 'POS-1',
  sale_date: '2026-11-18T10:00:00Z',
  status: 'completed',
  payment_method: 'card',
  total: 10,
  items: [{ product_id: 'p1', product_name: 'Mug', quantity: 1, unit_price: 10 }],
};

async function settle() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

describe('ReturnSheet', () => {
  it('prioritizes the exact invoice number, shows the sale currency and supports search refresh', () => {
    const foreign = {
      ...SALE,
      id: 'sale-2',
      invoice_number: 'INV-44',
      sale_number: 'POS-3',
      currency: 'EUR',
    };
    state.reads.set('entity:Sale:pos-return-recent:', { items: [SALE], total: 1 });
    state.reads.set('entity:Sale:pos-return-find:', {
      items: [{ ...SALE, invoice_number: 'INV-441' }, foreign],
      total: 4,
    });
    render(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        currency="USD"
        onClose={vi.fn()}
      />,
    );
    fireEvent.change(screen.getByLabelText('Receipt or invoice number'), {
      target: { value: ' inv-44 ' },
    });
    const find = screen.getByRole('button', { name: 'Find' });
    fireEvent.click(find);
    expect(screen.getAllByRole('listitem')[0]?.textContent).toContain('POS-3 · INV-44');
    expect(screen.getByText('€10.00')).toBeTruthy();
    expect(screen.getByText(/Showing 2 of 4 sales/)).toBeTruthy();
    fireEvent.click(find);
    expect(state.reload).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.queryByText('€10.00')).toBeNull();
    expect(screen.getByText('Latest sales on this till')).toBeTruthy();
  });

  it('requires fresh card confirmation after changing quantities, reason or refund method', async () => {
    state.reads.set('entity:Sale:record:', {
      ...SALE,
      total: 30,
      items: [{ ...SALE.items[0], quantity: 3, returned_quantity: 1 }],
    });
    state.reads.set('pos:return-preview:', {
      valid: true,
      reason: '',
      issues: [],
      subtotal: 10,
      tax: 0,
      fee: 0,
      net: 10,
    });
    render(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        currency="USD"
        initialSaleId="sale-1"
        onClose={vi.fn()}
      />,
    );
    const confirm = () =>
      screen.getByLabelText('I refunded the card part on the card terminal') as HTMLInputElement;
    const refund = () => screen.getByRole('button', { name: /Refund \$/ }) as HTMLButtonElement;
    fireEvent.click(screen.getByRole('button', { name: 'One more Mug' }));
    fireEvent.click(confirm());
    fireEvent.change(screen.getByLabelText('Terminal reference'), { target: { value: 'CARD-1' } });
    expect(refund().disabled).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Select all remaining' }));
    expect(confirm().checked).toBe(false);
    expect(refund().disabled).toBe(true);
    fireEvent.click(confirm());
    expect((screen.getByLabelText('Terminal reference') as HTMLInputElement).value).toBe('');
    fireEvent.change(screen.getByLabelText(/Reason/), { target: { value: 'Defective' } });
    expect(confirm().checked).toBe(false);
    fireEvent.click(confirm());
    fireEvent.click(screen.getByRole('button', { name: 'Cash' }));
    fireEvent.click(screen.getByRole('button', { name: 'How they paid' }));
    expect(confirm().checked).toBe(false);
    fireEvent.submit(screen.getByRole('textbox', { name: 'Notes' }).closest('form')!);
    await settle();
    expect(state.callErpFunction).not.toHaveBeenCalledWith('processReturn', expect.anything());
  });

  it('selects only outstanding units and clears the return before switching sales', () => {
    const first = { ...SALE, items: [{ ...SALE.items[0], quantity: 4, returned_quantity: 2 }] };
    state.reads.set('entity:Sale:record:', first);
    state.reads.set('entity:Sale:pos-return-recent:', { items: [first], total: 1 });
    state.reads.set('pos:return-preview:', {
      valid: true,
      reason: '',
      issues: [],
      subtotal: 20,
      tax: 0,
      fee: 0,
      net: 20,
    });
    render(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        currency="USD"
        initialSaleId="sale-1"
        onClose={vi.fn()}
      />,
    );
    expect(screen.getByText(/2 back already · 2 remaining/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Select all remaining' }));
    expect(
      (screen.getByRole('button', { name: 'One more Mug' }) as HTMLButtonElement).disabled,
    ).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Clear selection' }));
    expect(
      (screen.getByRole('button', { name: 'One less Mug' }) as HTMLButtonElement).disabled,
    ).toBe(true);
    fireEvent.change(screen.getByLabelText(/Reason/), { target: { value: 'Defective' } });
    fireEvent.click(screen.getByRole('button', { name: 'Other sale' }));
    fireEvent.click(screen.getByRole('button', { name: /POS-1/ }));
    expect((screen.getByLabelText(/Reason/) as HTMLInputElement).value).toBe('Changed mind');
  });

  it('reports a failed sales lookup as a status, not an alert that takes focus', () => {
    state.errors.set('entity:Sale:pos-return-recent:', 'Network down');
    render(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        currency="USD"
        onClose={vi.fn()}
      />,
    );
    const failure = screen.getByText(/Could not load this till’s sales\. Network down/);
    expect(failure.closest('[role="status"]')).toBeTruthy();
    expect(failure.closest('[role="alert"]')).toBeNull();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(
      state.announce.mock.calls.filter(([text]) => String(text).startsWith('Could not load')),
    ).toEqual([['Could not load this till’s sales. Network down', 'polite', { merge: true }]]);
    expect(failure.closest('[role="status"]')?.contains(document.activeElement)).toBe(false);
  });

  it('does not refund on Enter until the card refund is confirmed on the terminal', async () => {
    state.reads.set('entity:Sale:pos-return-recent:', {
      items: [SALE],
      total: 1,
    });
    state.reads.set('entity:Sale:record:', SALE);
    state.reads.set('pos:return-preview:', {
      valid: true,
      reason: '',
      issues: [],
      subtotal: 10,
      tax: 0,
      fee: 0,
      net: 10,
    });
    render(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        currency="USD"
        onClose={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: /POS-1/ }));
    fireEvent.click(screen.getByRole('button', { name: 'One more Mug' }));
    const notes = screen.getByRole('textbox', { name: 'Notes' });
    const form = notes.closest('form') as HTMLFormElement;

    fireEvent.submit(form);
    await settle();
    expect(state.callErpFunction).not.toHaveBeenCalledWith('processReturn', expect.anything());

    fireEvent.click(screen.getByLabelText('I refunded the card part on the card terminal'));
    fireEvent.submit(form);
    await settle();
    expect(state.callErpFunction).toHaveBeenCalledWith(
      'processReturn',
      expect.objectContaining({ idempotency_key: expect.any(String) }),
    );
    expect(invalidateErpResources).toHaveBeenCalledWith('pos:exchange-credit:');
    expect(invalidateErpResources).toHaveBeenCalledWith('pos:customer:');
  });

  it('asks which serial number came back before anything is refunded', async () => {
    const sold = {
      ...SALE,
      payment_method: 'cash',
      items: [
        {
          product_id: 'p1',
          product_name: 'Phone',
          quantity: 2,
          unit_price: 10,
          serial_numbers: ['S1', 'S2'],
        },
      ],
    };
    state.reads.set('entity:Sale:record:', sold);
    state.reads.set('pos:return-preview:', {
      valid: true,
      reason: '',
      issues: [],
      subtotal: 10,
      tax: 0,
      fee: 0,
      net: 10,
    });
    render(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        initialSaleId="sale-1"
        currency="USD"
        onClose={vi.fn()}
      />,
    );
    await settle();
    fireEvent.click(screen.getByRole('button', { name: 'One more Phone' }));
    const refundIt = () => fireEvent.click(screen.getByRole('button', { name: /^Refund/ }));
    refundIt();
    await settle();
    expect(screen.getByText(/^Phone: Choose 1 serial number/)).toBeTruthy();
    expect(state.callErpFunction).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('checkbox', { name: 'S2' }));
    fireEvent.change(screen.getByLabelText(/Reason/), { target: { value: 'Faulty' } });
    refundIt();
    await settle();
    expect(state.callErpFunction).toHaveBeenCalledWith(
      'processReturn',
      expect.objectContaining({
        items: [expect.objectContaining({ product_id: 'p1', serial_numbers: ['S2'] })],
      }),
    );
  });

  describe('when the connection drops', () => {
    const CASH_SALE = { ...SALE, payment_method: 'cash' };
    const refundOffline = async (onSavedOffline = vi.fn(), needsApproval = false) => {
      state.reads.set('entity:Sale:pos-return-recent:', { items: [CASH_SALE], total: 1 });
      state.reads.set('entity:Sale:record:', CASH_SALE);
      state.reads.set('pos:return-preview:', {
        valid: true,
        reason: '',
        issues: [],
        subtotal: 10,
        tax: 0,
        fee: 0,
        net: 10,
        needsApproval,
      });
      state.callErpFunction.mockRejectedValueOnce(new TypeError('Failed to fetch'));
      render(
        <ReturnSheet
          session={{ id: 'sess-1', register_id: 'reg-1' }}
          currency="USD"
          onSavedOffline={onSavedOffline}
          onClose={vi.fn()}
        />,
      );
      fireEvent.click(screen.getByRole('button', { name: /POS-1/ }));
      fireEvent.click(screen.getByRole('button', { name: 'One more Mug' }));
      fireEvent.submit(screen.getByRole('textbox', { name: 'Notes' }).closest('form')!);
      await settle();
      return onSavedOffline;
    };

    it('queues a cash refund the server already previewed, under the same key', async () => {
      const saved = await refundOffline();
      const call = state.callErpFunction.mock.calls.find(([fn]) => fn === 'processReturn') as
        | [string, Record<string, unknown>]
        | undefined;
      expect(state.putOfflineEntry).toHaveBeenCalledWith(
        expect.objectContaining({
          kind: 'return',
          saleId: 'sale-1',
          registerId: 'reg-1',
          sessionId: 'sess-1',
          amount: 10,
          status: 'pending',
          idempotencyKey: call?.[1]['idempotency_key'],
          payload: expect.objectContaining({ sale_id: 'sale-1', session_id: 'sess-1' }),
        }),
      );
      expect(saved).toHaveBeenCalledTimes(1);
      expect(screen.getByText(/Refund saved offline/)).toBeTruthy();
      expect(screen.getByText(/Hand the cash back from this till’s drawer/)).toBeTruthy();
    });

    it('asks for no cash back when this cashier needs a manager to refund', async () => {
      const saved = await refundOffline(vi.fn(), true);
      expect(state.putOfflineEntry).not.toHaveBeenCalled();
      expect(saved).not.toHaveBeenCalled();
      expect(screen.queryByText(/Hand the cash back/)).toBeNull();
      expect(screen.getByText(/Do not hand any money back yet/)).toBeTruthy();
    });

    it('refunds nothing more of a sale that already has a refund waiting', async () => {
      state.queued = [{ kind: 'return', saleId: 'sale-1', status: 'pending' }];
      const saved = await refundOffline();
      expect(state.callErpFunction).not.toHaveBeenCalledWith('processReturn', expect.anything());
      expect(state.putOfflineEntry).not.toHaveBeenCalled();
      expect(saved).not.toHaveBeenCalled();
      expect(
        screen.getByText(/A refund of this sale is waiting in the offline queue/),
      ).toBeTruthy();
    });
  });

  it('gives exchange credit back on a sale whose goods all came back', async () => {
    const onStartExchange = vi.fn();
    state.reads.set('entity:Sale:record:', { ...SALE, status: 'refunded' });
    state.reads.set('pos:exchange-credit:', {
      total: 4,
      hasCustomer: false,
      credits: [{ returnId: 'ret-1', returnNumber: 'RET-1', amount: 4 }],
    });
    render(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        currency="USD"
        initialSaleId="sale-1"
        onStartExchange={onStartExchange}
        onClose={vi.fn()}
      />,
    );
    expect(screen.getByText('No goods left to bring back')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Ring up exchange' }));
    expect(onStartExchange).toHaveBeenCalledWith(
      expect.objectContaining({ amount: 4, returnId: 'ret-1', originalSaleId: 'sale-1' }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Pay cash' }));
    await settle();
    expect(refundExchangeCredit).toHaveBeenCalledWith(
      expect.objectContaining({ returnId: 'ret-1', refundMethod: 'cash', sessionId: 'sess-1' }),
    );
    expect(screen.getByText(/Hand .*3\.00 back from this till’s drawer/)).toBeTruthy();
  });

  it('preserves cashier return quantities and open manager approval across background sale refreshes', async () => {
    const cashSaleV1 = {
      ...SALE,
      payment_method: 'cash',
      total: 20,
      items: [{ product_id: 'p1', product_name: 'Mug', quantity: 2, unit_price: 10 }],
    };
    state.reads.set('entity:Sale:pos-return-recent:', { items: [cashSaleV1], total: 1 });
    state.reads.set('entity:Sale:record:', cashSaleV1);
    state.reads.set('pos:return-preview:', {
      valid: true,
      reason: '',
      issues: [],
      subtotal: 10,
      tax: 0,
      fee: 0,
      net: 10,
    });
    state.callErpFunction.mockImplementation(async (fn: string) => {
      if (fn === 'processReturn') {
        throw new ErpApiError('Refund exceeds cashier limit', 403, 'forbidden', {
          reason: 'approval_required',
          approval_action: 'process_return',
          amount: 10,
        });
      }
      return {
        return_id: 'return-1',
        return_number: 'RET-1',
        net_refund: 10,
        refunds: [],
      };
    });

    const view = render(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        currency="USD"
        onClose={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: /POS-1/ }));
    fireEvent.click(screen.getByRole('button', { name: 'One more Mug' }));
    expect(screen.getByRole('button', { name: /Refund \$10\.00/ })).toBeTruthy();

    fireEvent.submit(screen.getByRole('textbox', { name: 'Notes' }).closest('form')!);
    await settle();

    // Manager approval prompt is now open.
    expect(screen.getByText('A refund needs a manager')).toBeTruthy();

    // Simulate background useErpResource refresh producing a brand-new Sale object & items array.
    const cashSaleV2 = {
      ...cashSaleV1,
      updated_at: '2026-11-18T10:05:00Z',
      items: [{ product_id: 'p1', product_name: 'Mug', quantity: 2, unit_price: 10 }],
    };
    state.reads.set('entity:Sale:record:', cashSaleV2);
    view.rerender(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        currency="USD"
        onClose={vi.fn()}
      />,
    );
    await settle();

    // Both the cashier's picked return quantity ($10.00 refund) and manager approval prompt survive!
    expect(screen.getByRole('button', { name: /Refund \$10\.00/ })).toBeTruthy();
    expect(screen.getByText('A refund needs a manager')).toBeTruthy();
  });

  it('refunds nothing before the server has worked the refund out', async () => {
    const cashSale = { ...SALE, payment_method: 'cash' };
    state.reads.set('entity:Sale:record:', cashSale);
    render(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        currency="USD"
        initialSaleId="sale-1"
        onClose={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'One more Mug' }));
    expect((screen.getByRole('button', { name: 'Refund' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    fireEvent.submit(screen.getByRole('textbox', { name: 'Notes' }).closest('form')!);
    await settle();
    expect(state.callErpFunction).not.toHaveBeenCalledWith('processReturn', expect.anything());
  });

  it('shows the fee of a return past the window once a manager let it in, before refunding', async () => {
    const cashSale = { ...SALE, payment_method: 'cash' };
    state.reads.set('entity:Sale:record:', cashSale);
    const preview = { valid: true, reason: '', reasonCode: '', issues: [], tax: 0 };
    state.reads.set('pos:return-preview:sale-1:Changed mind:0x1:window-1', {
      ...preview,
      subtotal: 8.5,
      fee: 1.5,
      net: 8.5,
    });
    state.reads.set('pos:return-preview:', {
      ...preview,
      valid: false,
      reason: 'The return window has expired',
      reasonCode: 'return_window_expired',
      subtotal: 0,
      fee: 0,
      net: 0,
    });
    state.callErpFunction.mockImplementation(async (fn: string, body?: unknown) => {
      if (fn === 'processReturn' && !(body as Record<string, unknown>)['window_override_token']) {
        throw new ErpApiError('The return window has expired', 422, 'validation', {
          reason: 'return_window_expired',
          approval_action: 'return_window_override',
        });
      }
      return { return_id: 'return-1', return_number: 'RET-1', net_refund: 8.5, refunds: [] };
    });
    render(
      <ReturnSheet
        session={{ id: 'sess-1', register_id: 'reg-1' }}
        currency="USD"
        initialSaleId="sale-1"
        onClose={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'One more Mug' }));
    fireEvent.click(screen.getByRole('button', { name: 'Refund' }));
    await settle();
    const refunds = () => state.callErpFunction.mock.calls.filter(([fn]) => fn === 'processReturn');
    expect(refunds()).toHaveLength(1);

    fireEvent.click(screen.getByRole('button', { name: 'Approve it' }));
    await settle();
    expect(refunds()).toHaveLength(1);
    expect(screen.getByText('Restocking fee')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /Refund \$8\.50/ }));
    await settle();
    expect(refunds()).toHaveLength(2);
    expect(refunds()[1]?.[1]).toMatchObject({ window_override_token: 'token-1' });
  });
});
