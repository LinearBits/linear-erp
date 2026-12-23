import { afterEach, describe, expect, it, vi } from 'vitest';
import { createPaymentAttempt } from './paymentAttempt';

const payment = { amount: 25, customer_id: 'c1', paid_at: '2026-12-22T10:00:00.000Z' };

afterEach(() => {
  sessionStorage.clear();
  vi.useRealTimers();
});

describe('payment attempt', () => {
  it('names the same payment again after a reload, with its first time', () => {
    const lost = createPaymentAttempt().payload(payment);
    const later = { ...payment, paid_at: '2026-12-22T10:07:00.000Z' };
    expect(createPaymentAttempt().payload(later)).toEqual(lost);
  });

  it('keeps the key when only the tax worked out for it changes', () => {
    const first = createPaymentAttempt().payload({ ...payment, withholding_amount: 0.5 });
    const again = createPaymentAttempt().payload({ ...payment, withholding_amount: 0.51 });
    expect(again).toEqual({ ...first, withholding_amount: 0.51 });
  });

  it('takes other details, another day or an hour later for a new payment', () => {
    const first = createPaymentAttempt().payload(payment)['idempotency_key'];
    for (const changed of [{ amount: 26 }, { paid_at: '2026-12-23T10:00:00.000Z' }]) {
      const next = createPaymentAttempt().payload({ ...payment, ...changed });
      expect(next['idempotency_key']).not.toBe(first);
    }
    vi.useFakeTimers({ now: Date.now() });
    const held = createPaymentAttempt().payload(payment)['idempotency_key'];
    vi.advanceTimersByTime(60 * 60 * 1000);
    expect(createPaymentAttempt().payload(payment)['idempotency_key']).not.toBe(held);
  });

  it('keeps the key while the outcome is unknown and drops it once answered', () => {
    const attempt = createPaymentAttempt();
    const key = attempt.payload(payment)['idempotency_key'];
    attempt.settle(new Error('Network error'));
    attempt.settle(Object.assign(new Error('Busy'), { status: 503 }));
    expect(attempt.payload(payment)['idempotency_key']).toBe(key);
    attempt.settle(Object.assign(new Error('Closed period'), { status: 422 }));
    const corrected = attempt.payload(payment)['idempotency_key'];
    expect(corrected).not.toBe(key);
    attempt.settle();
    expect(createPaymentAttempt().payload(payment)['idempotency_key']).not.toBe(corrected);
  });
});
