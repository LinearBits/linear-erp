// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { giftCardBalance } from '../lib/posApi';
import { GiftCardSaleSheet, IssuedGiftCards } from './GiftCardSale';

vi.mock('../lib/posApi', () => ({ giftCardBalance: vi.fn() }));

const money = (n: number) => `$${n.toFixed(2)}`;

beforeEach(() => vi.mocked(giftCardBalance).mockReset());
afterEach(cleanup);

async function settle() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

function sheet(props: { online?: boolean; topUps?: readonly string[] } = {}) {
  const onAdd = vi.fn();
  render(
    <GiftCardSaleSheet
      currency="USD"
      decimals={2}
      money={money}
      topUps={props.topUps ?? []}
      online={props.online ?? true}
      onAdd={onAdd}
      onClose={vi.fn()}
    />,
  );
  return onAdd;
}

const amountBox = () => screen.getByRole('textbox', { name: /Amount/ });
const numberBox = () => screen.getByRole('textbox', { name: /Card number/ });

describe('GiftCardSaleSheet', () => {
  it('adds a new card for the amount typed, and refuses none or too much', () => {
    const onAdd = sheet();
    fireEvent.click(screen.getByRole('button', { name: 'Add gift card' }));
    expect(onAdd).not.toHaveBeenCalled();
    expect(screen.getByText('Enter the amount to load.')).toBeTruthy();
    fireEvent.change(amountBox(), { target: { value: '200000' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add gift card' }));
    expect(screen.getByText('One card holds at most $100000.00.')).toBeTruthy();
    fireEvent.change(amountBox(), { target: { value: '50' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add gift card' }));
    expect(onAdd.mock.calls[0]?.[0]).toMatchObject({
      productId: 'gift_card',
      quantity: 1,
      giftCard: { amount: 50 },
    });
  });

  it('tops up a card by its upper-case number once the server knows it', async () => {
    const onAdd = sheet({ topUps: ['GC-OLD'] });
    fireEvent.click(screen.getByRole('button', { name: 'Top up a card' }));
    fireEvent.change(numberBox(), { target: { value: ' gc-old ' } });
    fireEvent.change(amountBox(), { target: { value: '20' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add top-up' }));
    expect(screen.getByText('This card is already topped up on this sale.')).toBeTruthy();

    vi.mocked(giftCardBalance).mockResolvedValueOnce(null);
    fireEvent.change(numberBox(), { target: { value: 'gc-404' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add top-up' }));
    await settle();
    expect(giftCardBalance).toHaveBeenLastCalledWith('GC-404');
    expect(screen.getByText('No gift card has the number GC-404.')).toBeTruthy();

    vi.mocked(giftCardBalance).mockResolvedValueOnce({
      code: 'GC-7',
      balance: 0,
      currency: 'USD',
      status: 'cancelled',
    });
    fireEvent.change(numberBox(), { target: { value: 'gc-7' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add top-up' }));
    await settle();
    expect(screen.getByText('This card is cancelled: it cannot be topped up.')).toBeTruthy();

    vi.mocked(giftCardBalance).mockResolvedValueOnce({
      code: 'GC-7',
      balance: 0,
      currency: 'USD',
      status: 'exhausted',
    });
    fireEvent.click(screen.getByRole('button', { name: 'Add top-up' }));
    await settle();
    expect(onAdd.mock.calls[0]?.[0]).toMatchObject({
      name: 'Gift card top-up · GC-7',
      giftCard: { amount: 20, number: 'GC-7' },
    });
  });

  it('lets a cashier who may not look cards up top one up: checkout checks it', async () => {
    const onAdd = sheet();
    fireEvent.click(screen.getByRole('button', { name: 'Top up a card' }));
    fireEvent.change(numberBox(), { target: { value: 'gc-1' } });
    fireEvent.change(amountBox(), { target: { value: '5' } });
    vi.mocked(giftCardBalance).mockRejectedValueOnce(new ErpApiError('forbidden', 403));
    fireEvent.click(screen.getByRole('button', { name: 'Add top-up' }));
    await settle();
    expect(onAdd.mock.calls[0]?.[0]).toMatchObject({ giftCard: { amount: 5, number: 'GC-1' } });
  });

  it('sells nothing while the till is offline, and says why', () => {
    const onAdd = sheet({ online: false });
    expect(screen.getByText(/The till is offline: gift cards are sold/)).toBeTruthy();
    expect(
      (screen.getByRole('button', { name: 'Add gift card' }) as HTMLButtonElement).disabled,
    ).toBe(true);
    fireEvent.change(amountBox(), { target: { value: '10' } });
    fireEvent.submit(amountBox().closest('form')!);
    expect(onAdd).not.toHaveBeenCalled();
  });
});

describe('IssuedGiftCards', () => {
  it("shows a new card's number and PIN with a shown-once note, and a top-up's balance", () => {
    render(
      <IssuedGiftCards
        money={money}
        cards={[
          {
            cardId: 'c1',
            number: 'GC-NEW',
            pin: '4821',
            amount: 50,
            balance: 50,
            reloaded: false,
            pinWithheld: false,
          },
          {
            cardId: 'c2',
            number: 'GC-OLD',
            pin: '',
            amount: 20,
            balance: 35,
            reloaded: true,
            pinWithheld: false,
          },
        ]}
      />,
    );
    expect(screen.getByText('Shown once.')).toBeTruthy();
    expect(screen.getByText('GC-NEW')).toBeTruthy();
    expect(screen.getByText('4821')).toBeTruthy();
    expect(screen.getByText('Topped up · balance $35.00')).toBeTruthy();
  });

  it('says a PIN shown before cannot be shown again, and shows nothing without cards', () => {
    const { container, rerender } = render(<IssuedGiftCards money={money} cards={[]} />);
    expect(container.textContent).toBe('');
    rerender(
      <IssuedGiftCards
        money={money}
        cards={[
          {
            cardId: 'c1',
            number: 'GC-NEW',
            pin: '',
            amount: 50,
            balance: 50,
            reloaded: false,
            pinWithheld: true,
          },
        ]}
      />,
    );
    expect(screen.queryByText('Shown once.')).toBeNull();
    expect(screen.getByText(/cannot be shown again/)).toBeTruthy();
  });
});
