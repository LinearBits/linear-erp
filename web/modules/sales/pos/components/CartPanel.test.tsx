// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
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
    fireEvent.click(screen.getByRole('button', { name: 'Coupon' }));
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

describe('CartPanel lines', () => {
  const lines = [
    { key: 'p1', productId: 'p1', name: 'Mug', quantity: 2, tax: null },
    { key: 'p2', productId: 'p2', name: 'Cumin', quantity: 0.25, unit: 'kg', tax: null },
  ];
  const totals = {
    lines: [
      { gross: 20, lineDiscount: 0, cartShare: 0, net: 20, tax: 0 },
      { gross: 50, lineDiscount: 0, cartShare: 0, net: 50, tax: 0 },
    ],
    subtotal: 70,
    lineDiscounts: 0,
    cartDiscount: 0,
    discount: 0,
    tax: 0,
    total: 70,
  };

  it('changes the selected line only, by the piece or by its weight', () => {
    const onQuantity = vi.fn();
    const onMeasure = vi.fn();
    const onSelect = vi.fn();
    const shown = (selectedKey: string) =>
      cart({ lines, units: [10, 200], totals, selectedKey, onQuantity, onMeasure, onSelect });
    const { rerender } = render(shown('p1'));
    expect(screen.getByText('250 g')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'One more Mug' }));
    expect(onQuantity).toHaveBeenCalledWith('p1', 3);
    expect(screen.queryByRole('button', { name: 'Amount of Cumin' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /^250 g Cumin/ }));
    expect(onSelect).toHaveBeenCalledWith('p2');
    rerender(shown('p2'));
    expect(screen.queryByRole('button', { name: 'One more Mug' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Amount of Cumin' }));
    expect(onMeasure).toHaveBeenCalledWith('p2');
  });

  it('pays the total in one tap, or asks how', () => {
    const onPay = vi.fn();
    render(cart({ lines, units: [10, 200], totals, accepted: { cash: true, card: true }, onPay }));
    fireEvent.click(screen.getByRole('button', { name: /^Cash/ }));
    expect(onPay).toHaveBeenLastCalledWith('cash');
    fireEvent.click(screen.getByRole('button', { name: 'Card' }));
    expect(onPay).toHaveBeenLastCalledWith('card');
    fireEvent.click(screen.getByRole('button', { name: 'Split or other' }));
    expect(onPay).toHaveBeenLastCalledWith();
  });

  it('completes an order its guest paid online in one tap, and asks only for the rest', () => {
    const onPay = vi.fn();
    const props = { lines, units: [10, 200], totals, accepted: { cash: true, card: true }, onPay };
    const view = render(cart({ ...props, prepaid: 70 }));
    expect(screen.queryByRole('button', { name: /^Cash/ })).toBeNull();
    const done = screen.getByRole('button', { name: /^Complete/ });
    expect(done.textContent).toContain('Paid online');
    fireEvent.click(done);
    expect(onPay).toHaveBeenLastCalledWith();
    view.rerender(cart({ ...props, prepaid: 45 }));
    expect(screen.getByRole('button', { name: /^Cash/ }).textContent).toContain('$25.00');
  });

  it('shows the estimate, marked as updating, and the server figures once they are in', () => {
    const estimate = {
      units: [10, 200],
      totals: { ...totals, subtotal: 777, total: 777 },
    };
    const priced = cart({ lines, units: [10, 200], totals });
    const { rerender } = render(priced);
    const total = () => screen.getByText('Total').parentElement!;
    const figures = () => total().parentElement!;
    const before = total().querySelector('strong')?.textContent;
    expect(figures().getAttribute('aria-busy')).toBeNull();

    rerender(cart({ lines, units: [], totals: null, estimate, pricing: true }));
    expect(total().querySelector('strong')?.textContent).toContain('777');
    expect(figures().getAttribute('aria-busy')).toBe('true');
    // Prices are in but the promotions are not: still an estimate.
    rerender(cart({ lines, units: [10, 200], totals, estimate, pricing: true }));
    expect(total().querySelector('strong')?.textContent).toContain('777');

    rerender(priced);
    expect(total().querySelector('strong')?.textContent).toBe(before);
    expect(figures().getAttribute('aria-busy')).toBeNull();
  });
});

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

  it('keeps receipt total rows visible when empty and labels the active keypad target', () => {
    const { rerender } = render(
      cart({
        keypad: { enabled: false, decimals: false, press: vi.fn() },
      }),
    );
    expect(screen.getByText('Subtotal')).toBeTruthy();
    expect(screen.getByText('Total').parentElement?.querySelector('strong')?.textContent).toBe(
      '$0.00',
    );
    expect(screen.getByText('Quantity pad')).toBeTruthy();

    rerender(
      cart({
        lines: [{ key: 'p1', productId: 'p1', name: 'Mug', quantity: 1, tax: null }],
        units: [10],
        selectedKey: 'p1',
        keypad: { enabled: true, decimals: false, press: vi.fn() },
      }),
    );
    expect(screen.getByText(/Quantity for/)).toBeTruthy();
    expect(screen.getByText(/Quantity for/).textContent).toContain('Mug');
    const titleBdi = within(screen.getByRole('list', { name: 'Cart' })).getByText('Mug', {
      selector: 'bdi',
    });
    expect(titleBdi.getAttribute('dir')).toBe('auto');
    expect(titleBdi.className).not.toContain('block');
  });
});
