// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useState } from 'react';
import { AmountForm } from './TenderForms';
import { verifyGiftCard } from '../lib/posApi';
import { GiftCardForm, ReceiptView } from './PaymentParts';

vi.mock('../lib/posApi', async (actual) => {
  const real = await actual<typeof import('../lib/posApi')>();
  return { ...real, verifyGiftCard: vi.fn() };
});

const money = (n: number) => `$${n.toFixed(2)}`;

async function checkedCard(left: number, onAdd: (entry: unknown) => void) {
  render(<GiftCardForm left={left} decimals={2} money={money} used={[]} onAdd={onAdd} />);
  fireEvent.change(screen.getByLabelText('Card number'), { target: { value: 'GC-1' } });
  fireEvent.click(screen.getByRole('button', { name: 'Check card' }));
  return (await screen.findByLabelText(/Take from the card/)) as HTMLInputElement;
}

describe('GiftCardForm', () => {
  afterEach(cleanup);

  beforeEach(() => {
    vi.mocked(verifyGiftCard).mockReset();
    vi.mocked(verifyGiftCard).mockResolvedValue({
      id: 'card-1',
      code: 'GC-1',
      balance: 30,
      currency: 'USD',
      status: 'active',
      token: 'token-1',
    });
  });

  it('takes no more than the card holds, and says so', async () => {
    const onAdd = vi.fn();
    const amount = await checkedCard(45, onAdd);
    expect(amount.value).toBe('30');
    expect(screen.getByText('At most $30.00: the balance on the card.')).toBeTruthy();
    fireEvent.change(amount, { target: { value: '50' } });
    expect(
      screen.getByText('$30.00 will be taken, not more: that is the balance on the card.'),
    ).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Add gift card' }));
    expect(onAdd).toHaveBeenCalledWith(expect.objectContaining({ cardId: 'card-1', amount: 30 }));
  });

  it('takes no more than what is left to pay', async () => {
    const onAdd = vi.fn();
    const amount = await checkedCard(12.5, onAdd);
    expect(screen.getByText('At most $12.50: what is left to pay.')).toBeTruthy();
    fireEvent.change(amount, { target: { value: '20' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add gift card' }));
    expect(onAdd).toHaveBeenCalledWith(expect.objectContaining({ amount: 12.5 }));
  });

  it('keeps a smaller amount as typed', async () => {
    const onAdd = vi.fn();
    const amount = await checkedCard(45, onAdd);
    fireEvent.change(amount, { target: { value: '10.25' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add gift card' }));
    expect(onAdd).toHaveBeenCalledWith(expect.objectContaining({ amount: 10.25 }));
  });
});

describe('ReceiptView for a sale taken without a connection', () => {
  afterEach(cleanup);

  it('says it is saved offline with a provisional reference, keeps the change in sight, and offers an offline print copy', () => {
    render(
      <ReceiptView
        currency="USD"
        receipt={{
          saleId: '',
          invoiceNumber: 'OFF-REG1-0001-ABCD',
          subtotal: 30,
          discount: 0,
          tax: 0,
          total: 30,
          tenders: [{ label: 'Cash', amount: 50 }],
          change: 20,
          lines: [{ name: 'Cola', quantity: 2, amount: 30 }],
          customer: 'Walk-in customer',
          warnings: [],
          offline: true,
        }}
      />,
    );
    const status = screen.getByRole('status');
    expect(status.textContent).toContain('Saved offline (OFF-REG1-0001-ABCD)');
    expect(status.textContent).toContain('$20.00');
    expect(screen.getByText(/OFFLINE — PENDING SYNC/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Print offline copy' })).toBeTruthy();
  });
});

describe('cash split preview', () => {
  afterEach(cleanup);
  it('halves the remaining cash balance in minor units and previews the unpaid share or change before adding', () => {
    const add = vi.fn();
    function Cash() {
      const [amount, setAmount] = useState('');
      return (
        <AmountForm
          method="cash"
          amount={amount}
          reference=""
          suggested={7.125}
          decimals={3}
          money={(n) => n.toFixed(3)}
          onAmount={setAmount}
          onReference={vi.fn()}
          onAdd={add}
        />
      );
    }
    render(<Cash />);
    fireEvent.click(screen.getByRole('button', { name: 'Half the remaining balance' }));
    expect(screen.getByText('Left for another payment · 3.562')).toBeTruthy();
    const input = screen.getByLabelText('Cash received');
    fireEvent.change(input, { target: { value: '١٠' } });
    expect(screen.getByText('Change to give · 2.875')).toBeTruthy();
    fireEvent.change(input, { target: { value: 'invalid' } });
    expect(screen.queryByText(/Change to give/)).toBeNull();
    expect(add).not.toHaveBeenCalled();
  });
});
