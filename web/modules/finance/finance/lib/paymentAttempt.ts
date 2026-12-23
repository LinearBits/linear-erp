import { createRetryKey, isSettledFailure } from '@erp/kit/retryKey';

const STORE_KEY = 'linear-erp.payment-attempt';
/** How long the same details are taken for the same payment. */
const ATTEMPT_MS = 60 * 60 * 1000;

interface Attempt {
  readonly details: string;
  readonly key: string;
  readonly paidAt: unknown;
  readonly at: number;
}

type Payload = Readonly<Record<string, unknown>>;

/**
 * The details without the time of day, which the form fills in anew on a
 * reload, or the tax worked out for the payment, which its own posting can
 * change. The server refuses the same payment with another tax.
 */
function detailsOf(payload: Payload): string {
  return JSON.stringify({
    ...payload,
    paid_at: String(payload['paid_at'] ?? '').slice(0, 10),
    withholding_base: undefined,
    withholding_amount: undefined,
  });
}

function read(): Attempt | null {
  try {
    const stored = JSON.parse(sessionStorage.getItem(STORE_KEY) ?? 'null') as Attempt | null;
    return stored && Date.now() - stored.at < ATTEMPT_MS ? stored : null;
  } catch {
    return null;
  }
}

function write(attempt: Attempt | null): void {
  try {
    if (attempt) sessionStorage.setItem(STORE_KEY, JSON.stringify(attempt));
    else sessionStorage.removeItem(STORE_KEY);
  } catch {
    // Storage is blocked or full: the key then lasts as long as the page.
  }
}

/**
 * The payment to send for what the form holds. While the answer to a payment is
 * unknown, the same details name that payment again, also after the page was
 * reloaded, so the server records it once.
 */
export function createPaymentAttempt() {
  let held: Attempt | null = null;
  const header = createRetryKey();
  return {
    payload(payload: Payload): Record<string, unknown> {
      const details = detailsOf(payload);
      held ??= read();
      if (held?.details !== details) {
        held = {
          details,
          key: createRetryKey().keyFor(details),
          paidAt: payload['paid_at'],
          at: Date.now(),
        };
        write(held);
      }
      return { ...payload, paid_at: held.paidAt, idempotency_key: held.key };
    },
    headerKey: (payload: Payload): string => header.keyFor(JSON.stringify(payload)),
    settle(error?: unknown): void {
      header.settle(error);
      if (error !== undefined && !isSettledFailure(error)) return;
      held = null;
      write(null);
    },
  };
}
