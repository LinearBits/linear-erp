import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { formatCount } from '@erp/kit/format';

/** A customer card, without the details the viewer's role hides. */
export interface CustomerCard {
  readonly id: string;
  readonly full_name?: string | null;
  readonly customer_number?: string | null;
  readonly phone?: string | null;
  readonly email?: string | null;
  readonly tax_id?: string | null;
  readonly account_balance?: number | null;
  readonly store_credit_balance?: number | null;
  readonly loyalty_points?: number | null;
  readonly last_purchase_date?: string | null;
  readonly created_at?: string | null;
}

export interface MergePreview {
  readonly keep: CustomerCard;
  readonly joined: CustomerCard;
  readonly records: readonly { readonly label: string; readonly count: number }[] | null;
  readonly takes_over: readonly string[];
  readonly blocked?: string;
}

/** Customers that share a detail only one customer should have. */
export interface DoubleGroup {
  readonly by: readonly string[];
  readonly customers: readonly CustomerCard[];
}

export const previewKey = (keep: string, join: string) => `customers:merge:${keep}:${join}`;

export function fetchMergePreview(
  keep: string,
  join: string,
  signal: AbortSignal,
): Promise<MergePreview> {
  return callErpFunction<MergePreview>(
    'previewCustomerMerge',
    { keep_id: keep, join_id: join },
    signal,
  );
}

export async function mergeCustomers(keep: string, join: string): Promise<void> {
  await callErpFunction('mergeCustomers', { keep_id: keep, join_id: join });
  invalidateErpResources('entity:Customer');
  invalidateErpResources('customers:');
}

export const DOUBLES_KEY = 'customers:doubles';

export async function fetchDoubles(signal: AbortSignal): Promise<readonly DoubleGroup[]> {
  const data = await callErpFunction<{ groups?: readonly DoubleGroup[] | null } | null>(
    'findDoubleCustomers',
    {},
    signal,
  );
  return data?.groups ?? [];
}

const SAME: Readonly<Record<string, string>> = {
  tax_id: 'tax number',
  email: 'email address',
  phone: 'phone number',
  full_name: 'name',
};

const list = (words: readonly string[]) =>
  words.length < 2 ? words.join('') : `${words.slice(0, -1).join(', ')} and ${words.at(-1)}`;

/** Why these customers may be one: "Same email address and name". */
export const sharedBy = (by: readonly string[]) =>
  `Same ${list(by.map((field) => SAME[field] ?? field.replaceAll('_', ' ')))}`;

/** What moves to the kept customer: "2 invoices, 1 sale". */
export function movedRecords(records: MergePreview['records']): string {
  return list((records ?? []).map((r) => `${r.label.toLowerCase()} (${formatCount(r.count)})`));
}

const DETAILS: Readonly<Record<string, string>> = {
  ...SAME,
  mobile: 'mobile number',
  whatsapp: 'WhatsApp number',
  other_mobile: 'second mobile number',
  photo_url: 'photo',
  address_line_2: 'address',
  billing_city: 'billing address',
  billing_country: 'billing address',
  shipping_city: 'shipping address',
  shipping_country: 'shipping address',
};

/** The details the kept customer lacks and takes from the other. */
export function takenOver(fields: readonly string[]): string {
  const words = fields.map((field) => DETAILS[field] ?? field.replaceAll('_', ' '));
  return list([...new Set(words)]);
}
