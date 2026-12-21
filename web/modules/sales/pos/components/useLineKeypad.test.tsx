// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { useState } from 'react';
import type { CartLine } from '../lib/cart';
import type { PadKey } from '../lib/keypad';
import { useLineKeypad } from './useLineKeypad';

function pad(line: CartLine) {
  const onRemove = vi.fn();
  const { result } = renderHook(() => {
    const [current, setCurrent] = useState(line);
    const keypad = useLineKeypad({
      line: current,
      onQuantity: (_key, quantity) => setCurrent((l) => ({ ...l, quantity })),
      onRemove,
    });
    return { ...keypad, quantity: current.quantity };
  });
  const press = (...keys: PadKey[]) => {
    for (const key of keys) act(() => result.current.press(key));
  };
  return { result, press, onRemove };
}

const mug: CartLine = { key: 'p1', productId: 'p1', name: 'Mug', quantity: 3, tax: null };

it('replaces the quantity with the first digit, then follows it', () => {
  const { result, press } = pad(mug);
  press('1', '2');
  expect(result.current.quantity).toBe(12);
  act(() => result.current.reset());
  press('5');
  expect(result.current.quantity).toBe(5);
});

it('takes a weighed line in grams', () => {
  const { result, press } = pad({ ...mug, quantity: 1, unit: 'kg' });
  press('2', '5', '0');
  expect(result.current.quantity).toBe(0.25);
  expect(result.current.decimals).toBe(false);
});

it('keeps the last quantity while the number typed is not one yet', () => {
  const { result, press } = pad(mug);
  press('0');
  expect(result.current.quantity).toBe(3);
  expect(result.current.pending).toBe('0');
  press('.', '5');
  expect(result.current.quantity).toBe(0.5);
  expect(result.current.pending).toBeNull();
});

it('deletes down to 0 and waits there for the new number', () => {
  const { result, press, onRemove } = pad({ ...mug, quantity: 1 });
  press('back');
  expect(result.current.pending).toBe('0');
  expect(result.current.quantity).toBe(1);
  press('3');
  expect(onRemove).not.toHaveBeenCalled();
  expect(result.current.quantity).toBe(3);
});

it('takes the line off on one more delete after 0', () => {
  const { press, onRemove } = pad({ ...mug, quantity: 12 });
  press('back', 'back');
  expect(onRemove).not.toHaveBeenCalled();
  press('back');
  expect(onRemove).toHaveBeenCalledWith('p1');
});
