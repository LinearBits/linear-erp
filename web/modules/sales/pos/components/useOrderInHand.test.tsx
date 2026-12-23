// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import type { CartLine } from '../lib/cart';
import type { ParkedCart } from '../lib/parked';
import { useOrderInHand } from './useOrderInHand';

const toast = vi.hoisted(() => ({ push: vi.fn() }));
vi.mock('@linearbits/sdk/ui', () => ({ useToast: () => toast }));

afterEach(() => {
  cleanup();
  toast.push.mockClear();
});

const line = (key: string): CartLine => ({
  key,
  productId: key,
  name: key,
  quantity: 1,
  tax: null,
});
const credit = { amount: 40, returnId: 'r1', originalSaleId: 's0', returnNumber: 'RET-1' };
const parked: ParkedCart = {
  id: 'p1',
  registerId: 'reg',
  label: '',
  parkedAt: '2026-12-20T10:00:00Z',
  customerId: 'mona',
  customerName: 'Mona',
  lines: [line('tea')],
  discount: { kind: 'percent', value: 10, reason: 'Staff' },
  couponCode: 'SAVE5',
  exchangeCredit: { ...credit, customerId: 'mona' },
};

it('swaps the whole order, leaving nothing of the last one', () => {
  const { result } = renderHook(useOrderInHand);
  act(() => result.current.replace(parked));
  expect(result.current).toMatchObject({
    generation: 1,
    lines: parked.lines,
    discount: parked.discount,
    customerId: 'mona',
    couponCode: 'SAVE5',
    exchangeCredit: parked.exchangeCredit,
  });
  act(() => result.current.replace(null));
  expect(result.current).toMatchObject({
    generation: 2,
    lines: [],
    discount: null,
    customerId: '',
    couponCode: '',
    exchangeCredit: null,
    selected: null,
  });
});

it('lets go of an online order once its cart is emptied, so the next sale does not finish it', () => {
  const { result } = renderHook(useOrderInHand);
  const onlineOrder = { id: 'o1', number: 'WEB-7', total: 220 };
  act(() => result.current.replace({ ...parked, onlineOrder }));
  expect(result.current.onlineOrder).toEqual(onlineOrder);
  act(() => result.current.setLines([line('rice')]));
  expect(result.current.onlineOrder).toEqual(onlineOrder);
  act(() => result.current.setLines([]));
  act(() => result.current.setLines([line('rice')]));
  expect(result.current.onlineOrder).toBeNull();

  act(() => result.current.replace({ ...parked, onlineOrder }));
  act(() => result.current.releaseOnlineOrder());
  expect(result.current).toMatchObject({ onlineOrder: null, lines: parked.lines });
  act(() => result.current.replace({ ...parked, onlineOrder }));
  act(() => result.current.replace(parked));
  expect(result.current.onlineOrder).toBeNull();
});

it('acts on the last line until one is picked, and on none once that one is gone', () => {
  const { result } = renderHook(useOrderInHand);
  const selected = () => result.current.selected?.key;
  act(() => result.current.setLines([line('tea'), line('cumin'), line('rice')]));
  expect(selected()).toBe('rice');
  act(() => result.current.setSelectedKey('cumin'));
  act(() => result.current.changeLine('cumin', { ...line('cumin:whole'), quantity: 2 }));
  expect(selected()).toBe('cumin:whole');
  act(() => result.current.setLines([line('tea'), line('rice')]));
  expect(selected()).toBeUndefined();
});

it('keeps an exchange with the customer the goods came back from', () => {
  const { result } = renderHook(useOrderInHand);
  act(() => result.current.changeCustomer('omar'));
  act(() => result.current.startExchange({ ...credit, customerId: 'mona' }));
  expect(result.current.customerId).toBe('mona');
  act(() => result.current.changeCustomer('omar'));
  expect(result.current.customerId).toBe('mona');
  expect(toast.push).toHaveBeenCalledWith(expect.stringContaining('belongs to this'), 'warn');
  act(() => result.current.setExchangeCredit(null));
  act(() => result.current.changeCustomer('omar'));
  expect(result.current.customerId).toBe('omar');
});
