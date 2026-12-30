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

export interface OnlinePaymentProviderInfo {
  readonly name: string;
  readonly title: string;
  readonly webhook_events: readonly string[];
}

export interface OnlinePayments {
  readonly account: OnlinePaymentAccount | null;
  readonly providers?: readonly OnlinePaymentProviderInfo[];
}

export interface OnlinePaymentsChange {
  readonly provider?: string;
  readonly secret_key?: string;
  readonly webhook_secret?: string;
  readonly pay_invoices?: boolean;
  readonly pay_orders?: boolean;
  /** Which account a key is from that does not say so itself. */
  readonly live?: boolean;
}

export const ONLINE_PAYMENTS_KEY = 'settings:online-payments';

export const DEFAULT_PROVIDERS: readonly OnlinePaymentProviderInfo[] = [
  { name: 'stripe', title: 'Stripe', webhook_events: [] },
  { name: 'revolut', title: 'Revolut', webhook_events: [] },
];

export interface ProviderCopy {
  readonly title: string;
  readonly keySectionDescription: string;
  readonly keyHint: string;
  readonly webhookSectionDescription: (title: string) => string;
  readonly webhookSecretHint: string;
}

export function providerCopy(provider: string, title?: string): ProviderCopy {
  if (provider === 'revolut') {
    const name = title || 'Revolut';
    return {
      title: name,
      keySectionDescription:
        'In Revolut Business, open APIs, then Merchant API, and copy a Secret API key. Saving asks Revolut whether the key works.',
      keyHint: 'It starts with sk_. It is stored encrypted and never shown again.',
      webhookSectionDescription: (n) =>
        `In ${n}, open Merchant API webhooks and add an endpoint with this address and these events. ${n} then shows a signing secret starting with wsk_: paste it here.`,
      webhookSecretHint: 'It starts with wsk_. Without it a payment cannot be confirmed.',
    };
  }
  const name = title || 'Stripe';
  return {
    title: name,
    keySectionDescription:
      'In Stripe, open Developers, then API keys. A restricted key is safest: give it Write access to Checkout Sessions, and to Refunds if guests pay online orders, and nothing else. Saving asks Stripe whether the key works.',
    keyHint: 'It starts with sk_ or rk_. It is stored encrypted and never shown again.',
    webhookSectionDescription: (n) =>
      `In ${n}, open Developers, then Webhooks, and add an endpoint with this address and these events. ${n} then shows a signing secret: paste it here.`,
    webhookSecretHint: 'It starts with whsec_. Without it a payment cannot be confirmed.',
  };
}

/** What is wrong with a secret key as typed, before the provider is asked. */
export function keyProblem(key: string, provider = 'stripe'): string | null {
  const typed = key.trim();
  if (!typed) return 'Paste your secret key.';
  if (provider === 'revolut') {
    if (typed.startsWith('pk_'))
      return 'This is the public key. Paste the secret API key from Revolut.';
    if (typed.startsWith('wsk_') || typed.startsWith('whsec_'))
      return 'This is a signing secret. It goes in step 2. Paste the secret API key from Revolut.';
    if (typed.startsWith('sk_test_') || typed.startsWith('rk_'))
      return 'This looks like a Stripe key. Paste a Revolut Merchant API secret key.';
    if (!/^sk_\S+$/.test(typed))
      return 'A Revolut secret key starts with sk_. Copy it again from Revolut.';
    return null;
  }
  if (typed.startsWith('pk_'))
    return 'This is the publishable key. Paste the secret key or a restricted key: it starts with sk_ or rk_.';
  if (typed.startsWith('whsec_') || typed.startsWith('wsk_'))
    return 'This is a signing secret. It goes in step 2. Paste the key that starts with sk_ or rk_.';
  if (!/^(sk|rk)_(test|live)_\S+$/.test(typed))
    return 'A secret key starts with sk_ or rk_. Copy it again from Stripe.';
  return null;
}

/** True for a key that does not say whether it is from the sandbox or the live account. */
export function keyModeUnknown(key: string, provider: string): boolean {
  return (
    provider === 'revolut' &&
    keyProblem(key, provider) === null &&
    !/^sk_(sandbox|rev_test|rev_prod|live)_/.test(key.trim())
  );
}

export function keyMode(key: string, provider: string): 'live' | 'sandbox' | null {
  if (keyProblem(key, provider) || keyModeUnknown(key, provider)) return null;
  return /^(sk|rk)_(live|rev_prod)_/.test(key.trim()) ? 'live' : 'sandbox';
}

export function signingSecretProblem(secret: string, provider = 'stripe'): string | null {
  const typed = secret.trim();
  if (!typed) return 'Paste the signing secret.';
  if (provider === 'revolut') {
    if (!/^wsk_\S+$/.test(typed))
      return 'A Revolut signing secret starts with wsk_. Revolut shows it when you add the webhook endpoint.';
    return null;
  }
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
    ...(change.provider === undefined ? {} : { provider: change.provider }),
    ...(change.secret_key === undefined ? {} : { secret_key: change.secret_key.trim() }),
    ...(change.webhook_secret === undefined
      ? {}
      : { webhook_secret: change.webhook_secret.trim() }),
    ...(change.pay_invoices === undefined ? {} : { pay_invoices: change.pay_invoices }),
    ...(change.pay_orders === undefined ? {} : { pay_orders: change.pay_orders }),
    ...(change.live === undefined ? {} : { live: change.live }),
  });

export const removeOnlinePayments = () => changed('removeOnlinePayments', {});
