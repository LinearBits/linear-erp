// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { CartLine } from '../lib/cart';
import { useLineRemoval } from './useLineRemoval';

const toast = vi.hoisted(() => ({ push: vi.fn() }));
vi.mock('@linearbits/sdk/ui', () => ({ useToast: () => toast }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpRole: () => 'cashier' }));
const policy = vi.hoisted(() => vi.fn());
vi.mock('../lib/posPolicies', () => ({ evaluateOverringPolicy: policy }));

beforeEach(() => void policy.mockReset().mockResolvedValue({ requiresManagerPin: false }));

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

function till() {
  const at = { cart: [line('tea'), line('cumin')] as readonly CartLine[] };
  const onNeedsManager = vi.fn();
  const onCovered = vi.fn();
  const hook = renderHook(
    ({ order, covered }: { order: number; covered: boolean }) =>
      useLineRemoval({
        order,
        covered,
        onCovered,
        lines: at.cart,
        amountOf: () => 10,
        onLines: (change) => {
          at.cart = change(at.cart);
        },
        onNeedsManager,
      }),
    { initialProps: { order: 1, covered: false } },
  );
  const press = (label: string) =>
    act(() => {
      const shown = toast.push.mock.calls.findLast((call) => call[2]?.label === label);
      if (!shown) throw new Error(`no toast offers ${label}`);
      shown[2].onClick();
    });
  return {
    ...hook,
    at,
    press,
    undo: () => press('Undo'),
    onNeedsManager,
    onCovered,
    keys: () => at.cart.map((l) => l.key),
  };
}

it('puts a removed line back on its own order, never on the next one', async () => {
  const { result, rerender, at, undo, keys } = till();
  await act(() => result.current('tea'));
  expect(keys()).toEqual(['cumin']);
  undo();
  expect(keys()).toEqual(['tea', 'cumin']);

  toast.push.mockClear();
  rerender({ order: 1, covered: false });
  await act(() => result.current('tea'));
  at.cart = [line('rice')];
  rerender({ order: 2, covered: false });
  undo();
  expect(keys()).toEqual(['rice']);
});

it.each([false, true])(
  'changes nothing under a payment opened before the policy answered (manager needed: %s)',
  async (requiresManagerPin) => {
    let answer!: (value: unknown) => void;
    policy.mockReturnValue(new Promise((resolve) => (answer = resolve)));
    const { result, rerender, onNeedsManager, onCovered, keys } = till();
    let removal!: Promise<void>;
    act(() => {
      removal = result.current('tea');
    });
    rerender({ order: 1, covered: true });
    await act(async () => {
      answer({ requiresManagerPin });
      await removal;
    });
    expect(keys()).toEqual(['tea', 'cumin']);
    expect(onNeedsManager).not.toHaveBeenCalled();
    expect(onCovered).toHaveBeenCalledWith(expect.stringContaining('still on the order'));
  },
);

it('keeps a line the policy could not be asked about until it is removed anyway', async () => {
  policy.mockRejectedValue(new Error('offline'));
  const { result, rerender, at, press, undo, onNeedsManager, onCovered, keys } = till();
  await act(() => result.current('cumin'));
  expect(keys()).toEqual(['tea', 'cumin']);
  expect(onNeedsManager).not.toHaveBeenCalled();
  expect(toast.push).toHaveBeenCalledExactlyOnceWith(
    'Could not check whether removing cumin needs a manager.',
    'warn',
    expect.objectContaining({ label: 'Remove anyway' }),
  );

  rerender({ order: 1, covered: true });
  press('Remove anyway');
  expect(keys()).toEqual(['tea', 'cumin']);
  expect(onCovered).toHaveBeenCalledWith(expect.stringContaining('still on the order'));

  rerender({ order: 1, covered: false });
  press('Remove anyway');
  expect(keys()).toEqual(['tea']);
  undo();
  expect(keys()).toEqual(['tea', 'cumin']);

  at.cart = [line('rice'), line('cumin')];
  rerender({ order: 2, covered: false });
  press('Remove anyway');
  expect(keys()).toEqual(['rice', 'cumin']);
});
