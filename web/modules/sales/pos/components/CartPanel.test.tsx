// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ComponentProps, Ref } from 'react';
import { giftCardLine } from '../lib/giftCardSale';
import { CartPanel } from './CartPanel';

vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ inputRef }: { inputRef?: Ref<HTMLInputElement> }) => (
    <input aria-label="Customer" role="combobox" ref={inputRef} />
  ),
}));
vi.mock('./CustomerQuickCreateSheet', () => ({ CustomerQuickCreateSheet: () => null }));

afterEach(cleanup);

const money = (n: number) => `$${n.toFixed(2)}`;

function panel(couponCode: string, onCoupon: (code: string) => void) {
  return (
    <CartPanel
      lines={[{ key: 'p1', productId: 'p1', name: 'Mug', quantity: 1, tax: null }]}
      units={[10]}
      totals={{
        lines: [{ gross: 10, lineDiscount: 0, cartShare: 0, net: 10, tax: 0 }],
        subtotal: 10,
        lineDiscounts: 0,
        cartDiscount: 0,
        discount: 0,
        tax: 0,
        total: 10,
      }}
      cartDiscount={null}
      customerId=""
      exempt={false}
      loyalty={null}
      couponCode={couponCode}
      pricesIncludeTax={false}
      problem={null}
      pricing={false}
      money={money}
      onCustomer={vi.fn()}
      onCoupon={onCoupon}
      onQuantity={vi.fn()}
      onEditLine={vi.fn()}
      onCartDiscount={vi.fn()}
      onPark={vi.fn()}
      onClear={vi.fn()}
      onPay={vi.fn()}
    />
  );
}

describe('CartPanel coupon box', () => {
  it('follows the code on the sale when it changes outside the box', () => {
    const onCoupon = vi.fn();
    const { rerender } = render(panel('', onCoupon));
    const box = () => screen.getByLabelText('Coupon code') as HTMLInputElement;
    fireEvent.change(box(), { target: { value: 'SAVE10' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
    expect(onCoupon).toHaveBeenCalledWith('SAVE10');
    rerender(panel('SAVE10', onCoupon));
    expect(box().value).toBe('SAVE10');
    rerender(panel('', onCoupon));
    expect(box().value).toBe('');
    rerender(panel('SCAN5', onCoupon));
    expect(box().value).toBe('SCAN5');
  });
});

it('moves keyboard focus into the customer picker and back when it closes', () => {
  render(cart());
  const trigger = () => screen.getByRole('button', { name: 'Walk-in customer' });
  trigger().focus();
  fireEvent.click(trigger());
  expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Customer' }));

  const close = screen.getByRole('button', { name: 'Collapse customer picker' });
  close.focus();
  fireEvent.click(close);
  expect(document.activeElement).toBe(trigger());
});

function cart(overrides: Partial<ComponentProps<typeof CartPanel>> = {}) {
  return (
    <CartPanel
      lines={[]}
      units={[]}
      totals={null}
      cartDiscount={null}
      customerId=""
      exempt={false}
      loyalty={null}
      pricesIncludeTax={false}
      problem={null}
      pricing={false}
      money={money}
      onCustomer={vi.fn()}
      onQuantity={vi.fn()}
      onEditLine={vi.fn()}
      onCartDiscount={vi.fn()}
      onPark={vi.fn()}
      onClear={vi.fn()}
      onPay={vi.fn()}
      {...overrides}
    />
  );
}

describe('CartPanel gift cards', () => {
  it('offers a gift card on an empty cart, and says plainly why not while offline', () => {
    const onGiftCard = vi.fn();
    const { rerender } = render(cart({ onGiftCard }));
    fireEvent.click(screen.getByRole('button', { name: 'Gift card' }));
    expect(onGiftCard).toHaveBeenCalledTimes(1);
    rerender(cart({ onGiftCard, giftCardBlocked: 'The till is offline.' }));
    expect((screen.getByRole('button', { name: 'Gift card' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect(screen.getByText('The till is offline.')).toBeTruthy();
    rerender(cart());
    expect(screen.queryByRole('button', { name: 'Gift card' })).toBeNull();
  });

  it('shows a gift card line at its value, with no quantity or discount to change', () => {
    const line = giftCardLine({ amount: 25, number: 'gc-5', decimals: 2 });
    const onQuantity = vi.fn();
    const onEditLine = vi.fn();
    render(
      cart({
        lines: [line],
        units: [25],
        totals: {
          lines: [{ gross: 25, lineDiscount: 0, cartShare: 0, net: 25, tax: 0 }],
          subtotal: 25,
          lineDiscounts: 0,
          cartDiscount: 0,
          discount: 0,
          tax: 0,
          total: 25,
        },
        onQuantity,
        onEditLine,
      }),
    );
    expect(screen.getByText('Gift card top-up · GC-5')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /One more/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Remove Gift card top-up · GC-5' }));
    expect(onQuantity).toHaveBeenCalledWith(line.key, 0);
    expect(onEditLine).not.toHaveBeenCalled();
  });

  it("says points can't be redeemed when the program gives them no value", () => {
    render(cart({ customerId: 'c1', loyalty: { points: 300, tier: '', rate: 0 } }));
    expect(screen.getByText(/can’t be redeemed right now/)).toBeTruthy();
    expect(screen.queryByText(/worth/)).toBeNull();
  });
});
