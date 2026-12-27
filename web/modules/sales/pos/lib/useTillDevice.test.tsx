// @vitest-environment happy-dom
import { act, useState } from 'react';
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { useScanGuard } from './useTillDevice';

afterEach(cleanup);

function Panel({ onBlocked }: { readonly onBlocked: (code: string) => void }) {
  const [amount, setAmount] = useState('');
  useScanGuard(onBlocked, true);
  return (
    <input
      aria-label="Amount"
      inputMode="decimal"
      value={amount}
      onChange={(e) => setAmount(e.target.value)}
    />
  );
}

it('takes the digits of a slow scan back out of the amount', () => {
  const onBlocked = vi.fn();
  render(<Panel onBlocked={onBlocked} />);
  const box = screen.getByLabelText<HTMLInputElement>('Amount');
  const setValue = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set;
  let at = 1000;
  const press = (key: string, gap: number) => {
    at += gap;
    const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
    Object.defineProperty(event, 'timeStamp', { value: at });
    act(() => {
      box.dispatchEvent(event);
      if (key.length === 1) {
        setValue?.call(box, box.value + key);
        box.dispatchEvent(new Event('input', { bubbles: true }));
      }
    });
  };
  press('5', 0);
  press('0', 300);
  [...'6291041500213'].forEach((key, i) => press(key, i === 0 ? 900 : 90));
  expect(box.value).toBe('506291041500213');
  press('Enter', 90);
  expect(onBlocked).toHaveBeenCalledWith('6291041500213');
  expect(box.value).toBe('50');
});
