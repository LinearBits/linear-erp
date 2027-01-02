// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction, createEntity, listEntities } from '@erp-platform/api/client';
import * as erpRes from '@erp-platform/api/useErpResource';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { CustomerQuickCreateSheet } from './CustomerQuickCreateSheet';
import { ModifierSheet } from './ModifierSheet';
import { SplitCheckSheet } from './SplitCheckSheet';
import { buildCheckoutPayload, summarizeTenders } from '../lib/tender';
import { cartTotals } from '../lib/cart';
import { parseParked } from '../lib/parked';
import { settleKitchenTickets } from '../lib/posHospitalityApi';

vi.mock('@erp-platform/api/client', async (actual) => {
  const real = await actual<typeof import('@erp-platform/api/client')>();
  return {
    ...real,
    callErpFunction: vi.fn(),
    createEntity: vi.fn(),
    listEntities: vi.fn(),
  };
});

describe('Hospitality POS components', () => {
  afterEach(cleanup);

  beforeEach(() => {
    resetErpResourcesForTests();
    vi.mocked(callErpFunction).mockReset();
    vi.mocked(createEntity).mockReset();
    vi.mocked(listEntities).mockReset();
  });

  it('selects course, seat, kitchen note, and modifiers in ModifierSheet', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity) => {
      if (entity === 'POSModifierGroup') {
        return {
          items: [
            {
              id: 'grp-1',
              name: 'Add-ons',
              selection_mode: 'multiple',
              required: false,
              product_ids: [],
              category_ids: [],
            },
          ],
          total: 1,
        };
      }
      if (entity === 'POSModifierOption') {
        return {
          items: [{ id: 'mod-1', group_id: 'grp-1', name: 'Extra Cheese', price_delta: 2.5 }],
          total: 1,
        };
      }
      return { items: [], total: 0 };
    });

    const onSave = vi.fn();
    render(
      <ModifierSheet
        line={{ key: 'p1:', productId: 'p1', name: 'Burger', quantity: 1, tax: null }}
        unitPrice={12}
        currency="USD"
        decimals={2}
        onSave={onSave}
        onClose={vi.fn()}
      />,
    );

    const modBtn = await screen.findByRole('button', { name: /Extra Cheese/ });
    fireEvent.click(modBtn);
    fireEvent.click(screen.getByRole('button', { name: 'Starter' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Seat #' }), { target: { value: '3' } });
    fireEvent.change(screen.getByRole('textbox', { name: 'Kitchen notes' }), {
      target: { value: 'Well done' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));

    expect(onSave).toHaveBeenCalledWith(
      expect.objectContaining({
        course: 'starter',
        seatNumber: 3,
        kitchenNotes: 'Well done',
        modifiers: [{ id: 'mod-1', name: 'Extra Cheese', priceDelta: 2.5 }],
      }),
    );
  });

  it('says the modifiers did not load, and loads them again', async () => {
    let failing = true;
    vi.mocked(listEntities).mockImplementation(async (entity) => {
      if (failing) throw new Error('Server down');
      if (entity === 'POSModifierGroup')
        return {
          items: [{ id: 'grp-1', name: 'Temperature', selection_mode: 'single', required: true }],
          total: 1,
        } as never;
      return {
        items: [{ id: 'mod-1', group_id: 'grp-1', name: 'Medium', price_delta: 0 }],
        total: 1,
      } as never;
    });
    render(
      <ModifierSheet
        line={{ key: 'p1:', productId: 'p1', name: 'Steak', quantity: 1, tax: null }}
        unitPrice={30}
        currency="USD"
        decimals={2}
        onSave={vi.fn()}
        onClose={vi.fn()}
      />,
    );
    expect(await screen.findByText(/Could not load the modifiers/)).toBeTruthy();
    failing = false;
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('button', { name: 'Medium' })).toBeTruthy();
  });

  it('does not save a line before its required choices are known', () => {
    vi.mocked(listEntities).mockImplementation(() => new Promise(() => {}));
    const onSave = vi.fn();
    render(
      <ModifierSheet
        line={{ key: 'p1:', productId: 'p1', name: 'Steak', quantity: 1, tax: null }}
        unitPrice={30}
        currency="USD"
        decimals={2}
        onSave={onSave}
        onClose={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
    expect(onSave).not.toHaveBeenCalled();
  });

  it('calls splitCheckBySeat in SplitCheckSheet and forwards modifier_option_ids at checkout', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({
      mode: 'by_seat',
      currency: 'USD',
      total: 35,
      seats: [
        { seat_number: 1, item_count: 1, subtotal: 20, tax: 0, total: 20 },
        { seat_number: 2, item_count: 1, subtotal: 15, tax: 0, total: 15 },
      ],
    });

    render(
      <SplitCheckSheet
        items={[
          { name: 'Steak', quantity: 1, unit_price: 20, tax_rate: 0, seat_number: 1 },
          { name: 'Pasta', quantity: 1, unit_price: 15, tax_rate: 0, seat_number: 2 },
        ]}
        currency="USD"
        pricesIncludeTax={false}
        onClose={vi.fn()}
      />,
    );

    await waitFor(() => expect(screen.getByText('Seat 1')).toBeTruthy());
    expect(screen.getByText('$20.00')).toBeTruthy();
    expect(screen.getByText('$15.00')).toBeTruthy();
    expect(screen.getByText('Check total').parentElement?.textContent).toContain('$35.00');
    expect(callErpFunction).toHaveBeenCalledWith(
      'splitCheckBySeat',
      expect.objectContaining({
        mode: 'by_seat',
        prices_include_tax: false,
        items: [
          { name: 'Steak', quantity: 1, unit_price: 20, tax_rate: 0, seat_number: 1 },
          { name: 'Pasta', quantity: 1, unit_price: 15, tax_rate: 0, seat_number: 2 },
        ],
      }),
      expect.anything(),
    );

    const line = {
      key: 'p1:',
      productId: 'p1',
      name: 'Burger',
      quantity: 1,
      tax: null,
      modifiers: [{ id: 'mod-1', name: 'Extra Cheese', priceDelta: 2.5 }],
    };
    const totals = cartTotals([{ quantity: 1, unitPrice: 12.5, taxRate: 0 }], null, {
      decimals: 2,
      pricesIncludeTax: false,
    });
    const cash = [{ id: 't1', method: 'cash' as const, amount: 12.5 }];
    const payload = buildCheckoutPayload({
      session: { id: 's1', register_id: 'r1' },
      customer: null,
      lines: [{ line, unitPrice: 12.5 }],
      totals,
      currency: 'USD',
      decimals: 2,
      tenders: cash,
      summary: summarizeTenders(12.5, cash, 2, (n) => `$${n.toFixed(2)}`),
      formatAmount: (n) => `$${n.toFixed(2)}`,
      idempotencyKey: 'k-mod',
    });
    expect((payload['items'] as Record<string, unknown>[])[0]?.['modifier_option_ids']).toEqual([
      'mod-1',
    ]);
  });

  it('blocks Apply when a required modifier group has no selection and succeeds once chosen', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity) => {
      if (entity === 'POSModifierGroup') {
        return {
          items: [
            {
              id: 'grp-req',
              name: 'Doneness',
              selection_mode: 'single',
              required: true,
              min_select: 1,
              max_select: 1,
              product_ids: [],
              category_ids: [],
            },
          ],
          total: 1,
        };
      }
      if (entity === 'POSModifierOption') {
        return {
          items: [{ id: 'opt-med', group_id: 'grp-req', name: 'Medium', price_delta: 0 }],
          total: 1,
        };
      }
      return { items: [], total: 0 };
    });

    const onSave = vi.fn();
    render(
      <ModifierSheet
        line={{ key: 'p1:', productId: 'p1', name: 'Steak', quantity: 1, tax: null }}
        unitPrice={30}
        currency="USD"
        decimals={2}
        onSave={onSave}
        onClose={vi.fn()}
      />,
    );

    const optBtn = await screen.findByRole('button', { name: 'Medium' });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
    expect(onSave).not.toHaveBeenCalled();
    expect(screen.getByText(/requires at least 1 selection/i)).toBeTruthy();

    fireEvent.click(optBtn);
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
    expect(onSave).toHaveBeenCalledTimes(1);
  });

  it('validates customer name and invalidates string prefixes on CustomerQuickCreateSheet', async () => {
    vi.mocked(createEntity).mockResolvedValue({ id: 'cust-99', full_name: 'Nadia' });
    const invSpy = vi.spyOn(erpRes, 'invalidateErpResources');
    const onCreated = vi.fn();
    const onClose = vi.fn();

    try {
      render(<CustomerQuickCreateSheet onCreated={onCreated} onClose={onClose} />);
      fireEvent.click(screen.getByRole('button', { name: /Save & attach/i }));
      expect(screen.getByText('Customer name is required.')).toBeTruthy();
      expect(createEntity).not.toHaveBeenCalled();

      fireEvent.change(screen.getByPlaceholderText(/Nadia Mansour/i), {
        target: { value: 'Nadia' },
      });
      fireEvent.click(screen.getByRole('button', { name: /Save & attach/i }));

      await waitFor(() => expect(onCreated).toHaveBeenCalledWith('cust-99'));
      expect(invSpy).toHaveBeenCalledWith('entity:Customer');
      expect(invSpy).toHaveBeenCalledWith('pos:customer:');
      expect(onClose).toHaveBeenCalledTimes(1);
    } finally {
      invSpy.mockRestore();
    }
  });

  it('matches category_ids modifier groups, re-keys modified lines, and preserves hospitality fields when parked', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity) => {
      if (entity === 'POSModifierGroup') {
        return {
          items: [
            {
              id: 'grp-cat',
              name: 'Milk Choice',
              selection_mode: 'single',
              required: false,
              product_ids: [],
              category_ids: ['cat-coffee'],
            },
          ],
          total: 1,
        };
      }
      if (entity === 'POSModifierOption') {
        return {
          items: [{ id: 'opt-oat', group_id: 'grp-cat', name: 'Oat Milk', price_delta: 0.75 }],
          total: 1,
        };
      }
      return { items: [], total: 0 };
    });

    const onSave = vi.fn();
    render(
      <ModifierSheet
        line={{
          key: 'p-latte:',
          productId: 'p-latte',
          categoryId: 'cat-coffee',
          name: 'Latte',
          quantity: 1,
          tax: null,
        }}
        unitPrice={4.5}
        currency="USD"
        decimals={2}
        onSave={onSave}
        onClose={vi.fn()}
      />,
    );

    const oatBtn = await screen.findByRole('button', { name: /Oat Milk/ });
    fireEvent.click(oatBtn);
    fireEvent.change(screen.getByRole('textbox', { name: 'Seat #' }), { target: { value: '2' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));

    expect(onSave).toHaveBeenCalledTimes(1);
    const savedLine = onSave.mock.calls[0]?.[0];
    expect(savedLine.key).not.toBe('p-latte:');
    expect(savedLine.seatNumber).toBe(2);
    expect(savedLine.modifiers).toEqual([{ id: 'opt-oat', name: 'Oat Milk', priceDelta: 0.75 }]);

    const rawParked = JSON.stringify([
      {
        id: 'park-1',
        registerId: 'reg-1',
        label: 'Table 4',
        parkedAt: '2026-12-07T00:00:00Z',
        customerId: '',
        customerName: '',
        lines: [{ ...savedLine, openPrice: 6.25, firedQuantity: 1 }],
        discount: null,
      },
    ]);
    const restored = parseParked(rawParked, 'reg-1');
    expect(restored[0]?.lines[0]).toMatchObject({
      key: savedLine.key,
      categoryId: 'cat-coffee',
      seatNumber: 2,
      openPrice: 6.25,
      firedQuantity: 1,
      modifiers: [{ id: 'opt-oat', name: 'Oat Milk', priceDelta: 0.75 }],
    });
  });

  it('waits for the priced cart before asking for a split', () => {
    render(
      <SplitCheckSheet items={null} currency="USD" pricesIncludeTax={false} onClose={vi.fn()} />,
    );
    expect(screen.getByLabelText('Calculating split check')).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('keeps the modifiers on a line when the modifier catalog does not load', async () => {
    vi.mocked(listEntities).mockRejectedValue(new Error('offline'));
    const onSave = vi.fn();
    render(
      <ModifierSheet
        line={{
          key: 'p1:s1:main:mmod-1:p:n',
          productId: 'p1',
          name: 'Burger',
          quantity: 1,
          tax: null,
          modifiers: [{ id: 'mod-1', name: 'Extra Cheese', priceDelta: 2.5 }],
        }}
        unitPrice={12.5}
        currency="USD"
        decimals={2}
        onSave={onSave}
        onClose={vi.fn()}
      />,
    );
    await waitFor(() => expect(screen.queryByLabelText('Loading modifiers')).toBeNull());
    fireEvent.change(screen.getByLabelText('Seat #'), { target: { value: '3' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
    expect(onSave).toHaveBeenCalledWith(
      expect.objectContaining({
        seatNumber: 3,
        modifiers: [{ id: 'mod-1', name: 'Extra Cheese', priceDelta: 2.5 }],
      }),
    );
  });

  it('refuses an open price that is not an amount instead of dropping it', async () => {
    vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0 });
    const onSave = vi.fn();
    render(
      <ModifierSheet
        line={{ key: 'p1:', productId: 'p1', name: 'Market fish', quantity: 1, tax: null }}
        unitPrice={0}
        currency="USD"
        decimals={2}
        onSave={onSave}
        onClose={vi.fn()}
      />,
    );
    await waitFor(() =>
      expect(screen.queryByRole('status', { name: 'Loading modifiers' })).toBeNull(),
    );
    fireEvent.change(screen.getByLabelText('Open price'), { target: { value: '12.345' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
    expect(onSave).not.toHaveBeenCalled();
    expect(screen.getByText('Enter an open price above zero, or leave it empty.')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Open price'), { target: { value: '12.34' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ openPrice: 12.34 }));
  });

  it('invokes onPayShare from SplitCheckSheet and forwards settleKitchenTickets payload', async () => {
    vi.mocked(callErpFunction).mockImplementation(async (fn) => {
      if (fn === 'splitCheckBySeat') {
        return {
          mode: 'even',
          currency: 'USD',
          total: 24,
          seats: [
            { seat_number: 1, item_count: 1, subtotal: 12, tax: 0, total: 12 },
            { seat_number: 2, item_count: 1, subtotal: 12, tax: 0, total: 12 },
          ],
        };
      }
      if (fn === 'settleKitchenTickets') {
        return { settled_count: 2, ticket_ids: ['kt-1', 'kt-2'] };
      }
      return null;
    });

    const onPayShare = vi.fn();
    render(
      <SplitCheckSheet
        items={[{ name: 'Pizza', quantity: 1, unit_price: 24, tax_rate: 0, seat_number: 1 }]}
        currency="USD"
        pricesIncludeTax={false}
        onPayShare={onPayShare}
        onClose={vi.fn()}
      />,
    );

    const shareBtns = await screen.findAllByRole('button', { name: /^Pay share of \$12\.00/ });
    fireEvent.click(shareBtns[0]!);
    expect(onPayShare).toHaveBeenCalledWith(12);

    const settled = await settleKitchenTickets({
      saleId: 'sale-42',
      ticketIds: ['kt-1', 'kt-2'],
      tableLayoutId: 'tbl-4',
      tableLabel: 'Table 4',
    });
    expect(settled).toEqual({ settled_count: 2, ticket_ids: ['kt-1', 'kt-2'] });
    expect(callErpFunction).toHaveBeenCalledWith('settleKitchenTickets', {
      sale_id: 'sale-42',
      ticket_ids: ['kt-1', 'kt-2'],
      table_layout_id: 'tbl-4',
      table_label: 'Table 4',
    });
  });

  it('rejects non-positive seat numbers in ModifierSheet instead of coercing to 1', async () => {
    vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0 });
    const onSave = vi.fn();
    render(
      <ModifierSheet
        line={{ key: 'p1:', productId: 'p1', name: 'Soup', quantity: 1, tax: null }}
        unitPrice={9}
        currency="USD"
        decimals={2}
        onSave={onSave}
        onClose={vi.fn()}
      />,
    );
    await waitFor(() =>
      expect(screen.queryByRole('status', { name: 'Loading modifiers' })).toBeNull(),
    );
    fireEvent.change(screen.getByLabelText('Seat #'), { target: { value: '0' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
    expect(onSave).not.toHaveBeenCalled();
    expect(screen.getByText('Enter a seat number of 1 or more.')).toBeTruthy();
  });
});
