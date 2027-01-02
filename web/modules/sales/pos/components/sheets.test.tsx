// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { useState, type ComponentProps } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import type { CartLine } from '../lib/cart';
import { CloseTillSheet } from './CloseTillSheet';
import { CartDiscountSheet, LineSheet } from './DiscountSheet';
import { PREPAID_NEEDS_SERVER } from '../lib/firstTenders';
import type { TenderEntry, TenderSummary } from '../lib/tender';
import { PaymentSheet, UNSETTLED_PAYMENT } from './PaymentSheet';
import { ProductSearch } from './ProductSearch';
import { PanelGuard } from './TillPanels';
import { CashSheet } from './TillSheets';

vi.mock('./ApproverPicker', () => ({
  ApproverPicker: ({ onChange }: { onChange: (id: string) => void }) => (
    <button tabIndex={0} type="button" onClick={() => onChange('emp-mona')}>
      Mona
    </button>
  ),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: undefined,
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  fetchEntitiesById: vi.fn(async () => []),
  fetchErpBootstrap: vi.fn(async () => null),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCurrency: () => 'USD',
  useErpRole: () => 'cashier',
}));
vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

afterEach(cleanup);

const session = { id: 'sess-1', register_name: 'Front till', session_number: 'S-001' };

async function settle() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

describe('CashSheet', () => {
  it('puts a bad amount on its field and focuses it', async () => {
    render(<CashSheet session={session} direction="in" onClose={vi.fn()} />);
    const amount = screen.getByRole('textbox', { name: 'Amount' });
    fireEvent.change(amount, { target: { value: 'abc' } });
    fireEvent.submit(amount.closest('form') as HTMLFormElement);
    await settle();
    expect(screen.getByText('Enter an amount above zero.')).toBeTruthy();
    expect(amount.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(amount);
  });

  it('leaves an empty amount to its own field error, not the browser’s', async () => {
    render(<CashSheet session={session} direction="in" onClose={vi.fn()} />);
    const amount = screen.getByRole('textbox', { name: 'Amount' });
    const form = amount.closest('form') as HTMLFormElement;
    expect(form.noValidate).toBe(true);
    fireEvent.submit(form);
    await settle();
    expect(screen.getByText('Enter an amount above zero.')).toBeTruthy();
  });

  it('closes at once while pristine and asks before dropping a typed amount', () => {
    const onClose = vi.fn();
    render(<CashSheet session={session} direction="out" onClose={onClose} />);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.change(screen.getByRole('textbox', { name: 'Amount' }), {
      target: { value: '20' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});

const line: CartLine = { key: 'l1', productId: 'p1', name: 'Mug', quantity: 1, tax: null };

describe('LineSheet', () => {
  it('marks the discount fields required without a literal asterisk and needs a reason', async () => {
    const onApply = vi.fn();
    render(
      <LineSheet
        line={line}
        unitPrice={10}
        currency="USD"
        decimals={2}
        pricesIncludeTax={false}
        onApply={onApply}
        onRemove={vi.fn()}
        onClose={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: '% off' }));
    const percent = screen.getByRole('textbox', { name: 'Percent off' });
    expect(percent.getAttribute('aria-required')).toBe('true');
    fireEvent.change(percent, { target: { value: '10' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
    await settle();
    expect(onApply).not.toHaveBeenCalled();
    const reason = screen.getByRole('combobox', { name: 'Reason' });
    expect(reason.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(reason);
  });
});

describe('CartDiscountSheet', () => {
  it('asks before Cancel drops a changed discount', () => {
    const onClose = vi.fn();
    render(
      <MemoryRouter>
        <CartDiscountSheet
          discount={null}
          left={50}
          currency="USD"
          decimals={2}
          onApply={vi.fn()}
          onClose={onClose}
        />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByRole('textbox', { name: 'Percent off' }), {
      target: { value: '5' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByText('Discard changes?')).toBeTruthy();
  });
});

describe('PaymentSheet', () => {
  it('goes back to the cart at once with no payment, and asks once one is added', () => {
    const onClose = vi.fn();
    render(
      <PaymentSheet
        total={20}
        currency="USD"
        decimals={2}
        hasCustomer={false}
        loyalty={null}
        accepted={{ cash: true, card: true }}
        receipt={null}
        error={null}
        busy={false}
        onPay={vi.fn()}
        onClose={onClose}
        onNewSale={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Back to the cart' }));
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: 'Add cash' }));
    fireEvent.click(screen.getByRole('button', { name: 'Back to the cart' }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(screen.getByText('Drop these payments?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  const sheet = (props: Partial<Parameters<typeof PaymentSheet>[0]>) => (
    <PaymentSheet
      total={20}
      currency="USD"
      decimals={2}
      hasCustomer
      loyalty={null}
      accepted={{ cash: true, card: true, giftCard: false }}
      receipt={null}
      error={null}
      busy={false}
      onPay={vi.fn()}
      onClose={vi.fn()}
      onNewSale={vi.fn()}
      {...props}
    />
  );

  it('tells which way to pay is on screen, from the start and at each change', () => {
    const onMethod = vi.fn();
    render(sheet({ onMethod }));
    fireEvent.click(screen.getByRole('button', { name: 'Card' }));
    expect(onMethod.mock.calls).toEqual([['cash'], ['card']]);
  });

  it('takes what the guest paid online first, with nothing more to collect', () => {
    const onPay = vi.fn();
    render(sheet({ total: 80, prepaid: 80, onPay }));
    expect(screen.getByRole('heading', { name: 'Complete the sale' })).toBeTruthy();
    expect(screen.getByText('The guest paid $80.00 online. Nothing more to collect.')).toBeTruthy();
    const payments = within(screen.getByRole('list', { name: 'Payments' }));
    expect(payments.getByText('Paid online')).toBeTruthy();
    expect(payments.queryByRole('button', { name: /^Remove/ })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Add cash' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Complete sale' }));
    const [tenders, summary] = onPay.mock.calls[0] as [TenderEntry[], TenderSummary];
    expect(tenders).toEqual([{ id: 'prepaid', method: 'prepaid_order', amount: 80, balance: 80 }]);
    expect(summary).toMatchObject({ prepaid: 80, cash: 0, card: 0, change: 0, ready: true });
  });

  it('collects only what a paid order costs more, and gives back what it costs less', () => {
    const onPay = vi.fn();
    const { unmount } = render(sheet({ total: 95, prepaid: 80, onPay }));
    expect(screen.getByRole('heading', { name: 'Take $15.00' })).toBeTruthy();
    expect(screen.getByText(/This sale comes to \$95\.00: collect \$15\.00 more\./)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Complete sale' })).toHaveProperty('disabled', false);
    fireEvent.click(screen.getByRole('button', { name: 'Complete sale' }));
    const [tenders, summary] = onPay.mock.calls[0] as [TenderEntry[], TenderSummary];
    expect(tenders.map((t) => [t.method, t.amount])).toEqual([
      ['prepaid_order', 80],
      ['cash', 15],
    ]);
    expect(summary).toMatchObject({ prepaid: 80, cash: 15, change: 0 });
    unmount();

    onPay.mockClear();
    render(sheet({ total: 50, prepaid: 80, onPay }));
    expect(
      screen.getByText(/This sale comes to \$50\.00: \$30\.00 goes back to their card by itself\./),
    ).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Complete sale' }));
    expect((onPay.mock.calls[0] as [TenderEntry[]])[0]).toEqual([
      { id: 'prepaid', method: 'prepaid_order', amount: 50, balance: 80 },
    ]);
  });

  it('does not complete a paid order without a connection', () => {
    const onPay = vi.fn();
    render(sheet({ total: 80, prepaid: 80, online: false, onPay }));
    fireEvent.click(screen.getByRole('button', { name: 'Complete sale' }));
    expect(onPay).not.toHaveBeenCalled();
    expect(screen.getByText(PREPAID_NEEDS_SERVER)).toBeTruthy();
  });

  it('offers a check only when the company does, and completes only with its number', () => {
    const onPay = vi.fn();
    const { unmount } = render(sheet({}));
    expect(screen.queryByRole('button', { name: 'Check' })).toBeNull();
    unmount();
    render(sheet({ onPay, accepted: { cash: true, card: true, giftCard: false, check: true } }));
    fireEvent.click(screen.getByRole('button', { name: 'Check' }));
    const complete = screen.getByRole('button', { name: 'Complete sale' }) as HTMLButtonElement;
    expect(complete.disabled).toBe(true);
    expect(screen.getAllByText('Type the number on the check.').length).toBeGreaterThan(0);
    fireEvent.change(screen.getByRole('textbox', { name: /Check number/ }), {
      target: { value: '004512' },
    });
    fireEvent.click(complete);
    expect(onPay.mock.calls[0]?.[0]).toEqual([
      { id: 'last', method: 'check', amount: 20, reference: '004512' },
    ]);
  });

  it('charges the account up to the credit limit and takes the rest in cash', () => {
    const onPay = vi.fn();
    render(sheet({ onPay, account: { owes: 85, limit: 100, left: 15 } }));
    fireEvent.click(screen.getByRole('button', { name: 'On account' }));
    const facts = screen.getByLabelText('Customer account');
    expect(facts.textContent).toBe('Owes now$85.00Credit limit$100.00Can still charge$15.00');
    fireEvent.click(screen.getByRole('button', { name: 'Add to account' }));
    fireEvent.click(screen.getByRole('button', { name: 'Cash' }));
    fireEvent.click(screen.getByRole('button', { name: 'Complete sale' }));
    expect(onPay.mock.calls[0]?.[0]).toEqual([
      expect.objectContaining({ method: 'account_credit', amount: 15 }),
      { id: 'last', method: 'cash', amount: 5 },
    ]);
    expect(onPay.mock.calls[0]?.[1]).toMatchObject({ account: 15, cash: 5, ready: true });
  });

  it('charges any amount to an account that the company’s own credit rule decides on', () => {
    const onPay = vi.fn();
    render(sheet({ onPay, account: { owes: 85, limit: null, left: null } }));
    fireEvent.click(screen.getByRole('button', { name: 'On account' }));
    expect(screen.getByLabelText('Customer account').textContent).toBe(
      'Owes now$85.00Credit limitNoneCan still chargeYour credit rule decides',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Complete sale' }));
    expect(onPay.mock.calls[0]?.[0]).toEqual([
      { id: 'last', method: 'account_credit', amount: 20, balance: null },
    ]);
    expect(onPay.mock.calls[0]?.[1]).toMatchObject({ account: 20, ready: true });
  });

  it('without a connection keeps cash and checks, and says what needs one', () => {
    render(
      sheet({
        online: false,
        account: { owes: 0, limit: 100, left: 100 },
        accepted: { cash: true, card: true, giftCard: true, check: true },
      }),
    );
    const disabled = (name: string) =>
      (screen.getByRole('button', { name }) as HTMLButtonElement).disabled;
    expect(['Cash', 'Card', 'Check'].map(disabled)).toEqual([false, false, false]);
    expect(['On account', 'Gift card'].map(disabled)).toEqual([true, true]);
    expect(
      screen.getByText(/On account, store credit, gift cards and points need one/),
    ).toBeTruthy();
  });

  it('lands focus, ringed, on the payment summary when a payment is removed', () => {
    render(
      <PaymentSheet
        total={20}
        currency="USD"
        decimals={2}
        hasCustomer={false}
        loyalty={null}
        accepted={{ cash: true, card: true }}
        receipt={null}
        error={null}
        busy={false}
        onPay={vi.fn()}
        onClose={vi.fn()}
        onNewSale={vi.fn()}
      />,
    );
    fireEvent.change(screen.getByRole('textbox', { name: /Cash received/ }), {
      target: { value: '5' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Add cash' }));
    const remove = within(screen.getByRole('list', { name: 'Payments' })).getByRole('button', {
      name: /^Remove /,
    });
    remove.focus();
    fireEvent.click(remove);
    const landed = document.activeElement as HTMLElement;
    expect(landed.textContent).toMatch(/Left to pay/);
    expect(landed.hasAttribute('data-erp-landing')).toBe(true);
    expect(screen.queryByRole('list', { name: 'Payments' })).toBeNull();
  });

  it('adds tips to the due amount; store and exchange credit pay the sale, cash the tip', () => {
    const onPay = vi.fn();
    render(
      <PaymentSheet
        total={20}
        currency="USD"
        decimals={2}
        hasCustomer={true}
        loyalty={null}
        storeCreditBalance={12}
        exchangeCredit={{
          amount: 10,
          returnId: 'ret-1',
          originalSaleId: 'sale-0',
          returnNumber: 'RET-1',
        }}
        accepted={{ cash: true, card: true, storeCredit: true }}
        receipt={null}
        error={null}
        busy={false}
        onPay={onPay}
        onClose={vi.fn()}
        onNewSale={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: '10%' }));
    expect(screen.getByRole('heading', { name: /Take \$22\.00/ })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Store credit' }));
    fireEvent.click(screen.getByRole('button', { name: 'Apply credit' }));

    fireEvent.click(screen.getByRole('button', { name: 'Cash' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add cash' }));

    fireEvent.click(screen.getByRole('button', { name: 'Complete sale' }));
    expect(onPay).toHaveBeenCalledTimes(1);
    const methods = (onPay.mock.calls[0]?.[0] as { method: string; amount: number }[]).map((e) => [
      e.method,
      e.amount,
    ]);
    expect(methods).toEqual([
      ['exchange_credit', 10],
      ['store_credit', 10],
      ['cash', 2],
    ]);
    expect(onPay.mock.calls[0]?.[3]).toBe(2);
  });

  it('pays with the exchange credit first, then offers what is left of it back', () => {
    const onPay = vi.fn();
    const onPayOutExchange = vi.fn();
    const props = {
      total: 170,
      currency: 'USD',
      decimals: 2,
      hasCustomer: false,
      loyalty: null,
      exchangeCredit: {
        amount: 240,
        returnId: 'ret-1',
        originalSaleId: 'sale-0',
        returnNumber: 'RET-1',
      },
      accepted: { cash: true, card: true },
      initialMethod: 'cash' as const,
      error: null,
      busy: false,
      onPay,
      onPayOutExchange,
      onClose: vi.fn(),
      onNewSale: vi.fn(),
    };
    const { rerender } = render(<PaymentSheet {...props} receipt={null} />);
    fireEvent.click(screen.getByRole('button', { name: 'Complete sale' }));
    expect(onPay.mock.calls[0]?.[0]).toEqual([
      expect.objectContaining({ method: 'exchange_credit', amount: 170, returnId: 'ret-1' }),
    ]);
    rerender(
      <PaymentSheet
        {...props}
        receipt={{
          saleId: 'sale-1',
          invoiceNumber: 'INV-1',
          subtotal: 170,
          discount: 0,
          tax: 0,
          total: 170,
          tenders: [{ label: 'Exchange credit', amount: 170 }],
          change: 0,
          lines: [],
          customer: 'Walk-in customer',
          warnings: [],
        }}
      />,
    );
    expect(screen.getByText('$70.00')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Give it back' }));
    expect(onPayOutExchange).toHaveBeenCalledExactlyOnceWith('sale-0');
  });
});

describe('PaymentSheet in one step', () => {
  const open = (props: Partial<ComponentProps<typeof PaymentSheet>> = {}) => {
    const onPay = vi.fn();
    render(
      <PaymentSheet
        total={18}
        currency="USD"
        decimals={2}
        hasCustomer={false}
        loyalty={null}
        accepted={{ cash: true, card: true }}
        receipt={null}
        error={null}
        busy={false}
        onPay={onPay}
        onClose={vi.fn()}
        onNewSale={vi.fn()}
        {...props}
      />,
    );
    return onPay;
  };

  it('takes exact cash with nothing typed', () => {
    const onPay = open();
    fireEvent.click(screen.getByRole('button', { name: 'Complete sale' }));
    expect(onPay.mock.calls[0]?.[0]).toMatchObject([{ method: 'cash', amount: 18 }]);
    expect(onPay.mock.calls[0]?.[1]).toMatchObject({ change: 0, ready: true });
  });

  it('shows the change for a note before the sale is completed', () => {
    const onPay = open();
    fireEvent.click(screen.getByRole('button', { name: '$20.00' }));
    expect(screen.getByText('Change due').nextSibling?.textContent).toBe('$2.00');
    fireEvent.click(screen.getByRole('button', { name: 'Complete · change $2.00' }));
    expect(onPay.mock.calls[0]?.[0]).toMatchObject([{ method: 'cash', amount: 20 }]);
  });

  it('will not complete on less than the total', () => {
    open();
    fireEvent.click(screen.getByRole('button', { name: '5' }));
    expect(screen.getByText('Left to pay').nextSibling?.textContent).toBe('$13.00');
    expect(
      (screen.getByRole('button', { name: 'Complete sale' }) as HTMLButtonElement).disabled,
    ).toBe(true);
  });

  it('opens on the card, and splits it with cash already added', () => {
    const onPay = open({ initialMethod: 'card' });
    expect(screen.getByRole('button', { name: 'Card' }).getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: 'Cash' }));
    fireEvent.click(screen.getByRole('button', { name: '8' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add cash' }));
    fireEvent.click(screen.getByRole('button', { name: 'Card' }));
    fireEvent.click(screen.getByRole('button', { name: 'Complete sale' }));
    expect(onPay.mock.calls[0]?.[0]).toMatchObject([
      { method: 'cash', amount: 8 },
      { method: 'card', amount: 10 },
    ]);
  });
});

describe('PaymentSheet after a payment that may have booked', () => {
  it('stays open, freezes the payments, and only retries the same request', () => {
    const onClose = vi.fn();
    const onRetry = vi.fn();
    const onPay = vi.fn();
    render(
      <PaymentSheet
        total={20}
        currency="USD"
        decimals={2}
        hasCustomer={false}
        loyalty={null}
        accepted={{ cash: true, card: true }}
        receipt={null}
        error="The request timed out. Try again: the same sale is never booked twice."
        busy={false}
        unsettled
        onRetry={onRetry}
        onPay={onPay}
        onClose={onClose}
        onNewSale={vi.fn()}
      />,
    );
    expect(screen.queryByRole('button', { name: 'Back to the cart' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Complete sale' })).toBeNull();
    expect(screen.getByRole('status').textContent).toBe(UNSETTLED_PAYMENT);
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape' });
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Retry payment' }));
    expect(onRetry).toHaveBeenCalledTimes(1);
    expect(onPay).not.toHaveBeenCalled();
  });
});

describe('PaymentSheet points and gift cards', () => {
  const base = {
    total: 20,
    currency: 'USD',
    decimals: 2,
    hasCustomer: true,
    accepted: { cash: true, card: true },
    error: null,
    busy: false,
    onPay: vi.fn(),
    onClose: vi.fn(),
    onNewSale: vi.fn(),
  };

  it('offers gift cards as a tender only when the till takes them', () => {
    const { rerender } = render(<PaymentSheet {...base} receipt={null} loyalty={null} />);
    expect(screen.getByRole('button', { name: 'Gift card' })).toBeTruthy();
    rerender(
      <PaymentSheet
        {...base}
        accepted={{ ...base.accepted, giftCard: false }}
        receipt={null}
        loyalty={null}
      />,
    );
    expect(screen.queryByRole('button', { name: 'Gift card' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Cash' })).toBeTruthy();
  });

  it("offers points only at the server's rate, and says why not when it is 0", () => {
    const { rerender } = render(
      <PaymentSheet {...base} receipt={null} loyalty={{ points: 500, tier: '', rate: 0 }} />,
    );
    expect(screen.queryByRole('button', { name: 'Points' })).toBeNull();
    expect(screen.getByText(/can’t be redeemed right now/)).toBeTruthy();
    rerender(
      <PaymentSheet {...base} receipt={null} loyalty={{ points: 500, tier: '', rate: 0.02 }} />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Points' }));
    expect(screen.getByText(/each worth \$0\.02/)).toBeTruthy();
    expect(screen.queryByText(/can’t be redeemed right now/)).toBeNull();
  });

  it('lets the keyboard finish a sale: amount, Enter, Enter, then New sale', () => {
    const receipt = {
      saleId: 's1',
      invoiceNumber: 'INV-1',
      subtotal: 20,
      discount: 0,
      tax: 0,
      total: 20,
      tenders: [{ label: 'Cash', amount: 20 }],
      change: 0,
      lines: [{ name: 'Tea', quantity: 1, amount: 20 }],
      customer: 'Walk-in customer',
      warnings: [],
    };
    const { rerender } = render(<PaymentSheet {...base} receipt={null} loyalty={null} />);
    const cash = screen.getByRole('textbox', { name: /Cash received/ });
    expect(document.activeElement).toBe(cash);
    fireEvent.submit(cash.closest('form') as HTMLFormElement);
    expect(screen.queryByRole('textbox', { name: /Cash received/ })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Complete sale' }));
    rerender(<PaymentSheet {...base} busy receipt={null} loyalty={null} />);
    rerender(<PaymentSheet {...base} receipt={receipt} loyalty={null} />);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'New sale' }));
  });

  it("shows the issued cards' PINs on the receipt screen", () => {
    render(
      <PaymentSheet
        {...base}
        loyalty={null}
        receipt={{
          saleId: '',
          invoiceNumber: 'INV-1',
          subtotal: 20,
          discount: 0,
          tax: 0,
          total: 20,
          tenders: [{ label: 'Cash', amount: 20 }],
          change: 0,
          lines: [{ name: 'New gift card', quantity: 1, amount: 20 }],
          customer: 'Walk-in customer',
          warnings: [],
        }}
        issuedCards={[
          {
            cardId: 'c1',
            number: 'GC-NEW',
            pin: '4821',
            amount: 20,
            balance: 20,
            reloaded: false,
            pinWithheld: false,
          },
        ]}
      />,
    );
    expect(screen.getByText('Shown once.')).toBeTruthy();
    expect(screen.getByText('4821')).toBeTruthy();
  });
});

describe('ProductSearch', () => {
  it('says an empty category has no product and clears it', () => {
    const onCategory = vi.fn();
    render(
      <ProductSearch
        onPick={vi.fn()}
        category="cat-1"
        onCategory={onCategory}
        clearKey={0}
        scannerReady
      />,
    );
    expect(screen.getByText('No product in this category')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show every category' }));
    expect(onCategory).toHaveBeenCalledWith('');
  });
});

function Broken(): never {
  throw new Error('boom');
}

function Till({ onClose }: { readonly onClose: () => void }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      {!open && (
        <button tabIndex={0} type="button" onClick={() => setOpen(true)}>
          Return
        </button>
      )}
      <PanelGuard panel={open ? 'return' : undefined} onClose={onClose}>
        {open && <Broken />}
      </PanelGuard>
    </>
  );
}

describe('PanelGuard', () => {
  it('opens a panel that fails to render as a sheet, with a retry and a way to close it', () => {
    const onClose = vi.fn();
    const spy = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    render(<Till onClose={onClose} />);
    const trigger = screen.getByRole('button', { name: 'Return' });
    trigger.focus();
    fireEvent.click(trigger);
    spy.mockRestore();
    const sheet = screen.getByRole('dialog', { name: 'Could not show this panel' });
    expect(within(sheet).getByText(/The sale is kept/)).toBeTruthy();
    expect(within(sheet).getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(sheet.contains(document.activeElement)).toBe(true);
    fireEvent.click(within(sheet).getByRole('button', { name: 'Close the panel' }));
    expect(onClose).toHaveBeenCalled();
  });
});

describe('CloseTillSheet', () => {
  it('preserves the counted cash and retries the same close with a manager token', async () => {
    const call = vi.mocked(callErpFunction);
    const refusal = new ErpApiError('Supervisor approval required', 422, 'validation_error', {
      reason: 'variance_approval_required',
      approval_action: 'close_session_with_variance',
      resource_id: 'sess-1',
      amount: 11,
    });
    call
      .mockRejectedValueOnce(refusal)
      .mockResolvedValueOnce({ approval_token: 'approved' })
      .mockResolvedValueOnce({});
    const onClose = vi.fn();
    render(<CloseTillSheet session={session} onClose={onClose} />);
    const counted = screen.getByRole('textbox', { name: /Counted cash/ });
    fireEvent.change(counted, { target: { value: '119' } });
    fireEvent.change(screen.getByRole('textbox', { name: 'Notes' }), {
      target: { value: 'Recount confirmed' },
    });
    fireEvent.submit(counted.closest('form')!);
    await settle();
    const panel = within(screen.getByRole('region', { name: 'Manager approval' }));
    expect(panel.getByText('Approve drawer difference')).toBeTruthy();
    expect(
      counted.closest('form')!.contains(panel.getByRole('button', { name: 'Ask a manager' })),
    ).toBe(false);
    fireEvent.click(panel.getByRole('button', { name: 'Manager PIN' }));
    fireEvent.click(panel.getByRole('button', { name: 'Mona' }));
    fireEvent.change(panel.getByLabelText('Their PIN'), { target: { value: '4321' } });
    fireEvent.submit(panel.getByRole('button', { name: 'Approve' }).closest('form')!);
    await settle();
    expect(call).toHaveBeenLastCalledWith('sessionOperations', {
      action: 'close_session',
      session_id: 'sess-1',
      session_update: { closing_balance: 119, notes: 'Recount confirmed' },
      approval_token: 'approved',
    });
    expect(onClose).toHaveBeenCalledOnce();
    call.mockReset();
  });

  it('moves to the next count on Enter instead of closing the till', () => {
    render(<CloseTillSheet session={session} onClose={vi.fn()} />);
    fireEvent.click(screen.getByRole('switch', { name: /Count by notes and coins/ }));
    const counts = within(
      screen.getByRole('list', { name: 'Drawer count by denomination' }),
    ).getAllByRole('textbox');
    const [first, second] = counts;
    if (!first || !second) throw new Error('expected denomination counts');
    first.focus();
    fireEvent.change(first, { target: { value: '2' } });
    expect(fireEvent.keyDown(first, { key: 'Enter' })).toBe(false);
    expect(document.activeElement).toBe(second);
  });

  it('switches away from an online-only payment method when the till goes offline', () => {
    const props = {
      total: 20,
      currency: 'USD',
      decimals: 2,
      hasCustomer: true,
      loyalty: { points: 500, tier: 'Gold', rate: 0.02 },
      accepted: {
        cash: true,
        card: true,
        mobileMoney: false,
        giftCard: true,
        loyalty: true,
        storeCredit: false,
        onAccount: false,
        layaway: false,
      },
      initialMethod: 'gift_card' as const,
      receipt: null,
      error: null,
      busy: false,
      onPay: vi.fn(),
      onClose: vi.fn(),
      onNewSale: vi.fn(),
    };
    const { rerender } = render(<PaymentSheet {...props} online />);
    expect(screen.getByRole('textbox', { name: 'Card number' })).toBeTruthy();
    rerender(<PaymentSheet {...props} online={false} />);
    expect(screen.queryByRole('textbox', { name: 'Card number' })).toBeNull();
    expect(screen.getByRole('textbox', { name: /Cash received/ })).toBeTruthy();
  });
});
