// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { usePayWhenPriced } from './usePayWhenPriced';

const setup = () => {
  const onPay = vi.fn();
  const view = renderHook(
    (props: { sale: number; priced: boolean; blocked: boolean }) =>
      usePayWhenPriced({ ...props, onPay }),
    { initialProps: { sale: 1, priced: false, blocked: false } },
  );
  act(() => view.result.current.wait('cash'));
  return { onPay, ...view };
};

describe('usePayWhenPriced', () => {
  it('pays once, the way asked for, when the price arrives', () => {
    const { onPay, result, rerender } = setup();
    expect(result.current.waiting).toBe(true);
    expect(onPay).not.toHaveBeenCalled();
    rerender({ sale: 1, priced: true, blocked: false });
    expect(onPay).toHaveBeenCalledTimes(1);
    expect(onPay).toHaveBeenCalledWith('cash');
    expect(result.current.waiting).toBe(false);
    rerender({ sale: 1, priced: true, blocked: false });
    expect(onPay).toHaveBeenCalledTimes(1);
  });

  it('forgets the request when payment is blocked before the price arrives', () => {
    const { onPay, rerender } = setup();
    rerender({ sale: 1, priced: false, blocked: true });
    rerender({ sale: 1, priced: true, blocked: false });
    expect(onPay).not.toHaveBeenCalled();
  });

  it('never pays for another sale', () => {
    const { onPay, result, rerender } = setup();
    rerender({ sale: 2, priced: true, blocked: false });
    expect(onPay).not.toHaveBeenCalled();
    expect(result.current.waiting).toBe(false);
  });
});
