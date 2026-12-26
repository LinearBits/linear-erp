import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

/** A company's own account with a payment provider (`getOnlinePayments`). It never carries a key. */
export interface OnlinePaymentAccount {
  readonly provider: string;
  readonly provider_title: string;
  /** The end of the secret key, to tell keys apart. */
  readonly key_hint: string;
  /** False for a key of the provider's test mode. */
  readonly live: boolean;
  /** Where the provider sends its messages; empty on a server that does not know its address. */
  readonly webhook_url: string;
  readonly webhook_events: readonly string[];
  readonly webhook_secret_set: boolean;
  readonly webhook_seen_at: string | null;
  readonly pay_invoices: boolean;
  /** Guests of the online ordering page can pay there. */
  readonly pay_orders: boolean;
  readonly checked_at: string | null;
}

export interface OnlinePayments {
  readonly account: OnlinePaymentAccount | null;
}

export interface OnlinePaymentsChange {
  readonly secret_key?: string;
  readonly webhook_secret?: string;
  readonly pay_invoices?: boolean;
  readonly pay_orders?: boolean;
}

export const ONLINE_PAYMENTS_KEY = 'settings:online-payments';

/** What is wrong with a secret key as typed, before the provider is asked. */
export function keyProblem(key: string): string | null {
  const typed = key.trim();
  if (!typed) return 'Paste your secret key.';
  if (typed.startsWith('pk_'))
    return 'This is the publishable key. Paste the secret key or a restricted key: it starts with sk_ or rk_.';
  if (typed.startsWith('whsec_'))
    return 'This is a signing secret. It goes in step 2. Paste the key that starts with sk_ or rk_.';
  if (!/^(sk|rk)_(test|live)_\S+$/.test(typed))
    return 'A secret key starts with sk_ or rk_. Copy it again from Stripe.';
  return null;
}

export function signingSecretProblem(secret: string): string | null {
  const typed = secret.trim();
  if (!typed) return 'Paste the signing secret.';
  if (!/^whsec_\S+$/.test(typed))
    return 'A signing secret starts with whsec_. Stripe shows it on the page of the endpoint you added.';
  return null;
}

export const loadOnlinePayments = (signal?: AbortSignal) =>
  callErpFunction<OnlinePayments>('getOnlinePayments', {}, signal);

async function changed(name: string, payload: Record<string, unknown>): Promise<OnlinePayments> {
  const next = await callErpFunction<OnlinePayments>(name, payload);
  invalidateErpResources(ONLINE_PAYMENTS_KEY);
  return next;
}

export const saveOnlinePayments = (change: OnlinePaymentsChange) =>
  changed('saveOnlinePayments', {
    ...(change.secret_key === undefined ? {} : { secret_key: change.secret_key.trim() }),
    ...(change.webhook_secret === undefined
      ? {}
      : { webhook_secret: change.webhook_secret.trim() }),
    ...(change.pay_invoices === undefined ? {} : { pay_invoices: change.pay_invoices }),
    ...(change.pay_orders === undefined ? {} : { pay_orders: change.pay_orders }),
  });

export const removeOnlinePayments = () => changed('removeOnlinePayments', {});
