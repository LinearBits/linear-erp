import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

export type ConsentKind = 'marketing' | 'data_processing';

/** One yes or no the customer gave (`listCustomerConsents`), the latest first. */
export interface ConsentAnswer {
  readonly kind: ConsentKind;
  readonly granted: boolean;
  readonly source: string;
  readonly recorded_by?: string;
  readonly recorded_at: string;
}

export const CONSENTS: readonly {
  readonly kind: ConsentKind;
  readonly field: string;
  readonly label: string;
  readonly hint: string;
}[] = [
  {
    kind: 'marketing',
    field: 'consent_marketing',
    label: 'Offers and news',
    hint: 'May you send them offers?',
  },
  {
    kind: 'data_processing',
    field: 'consent_data_processing',
    label: 'Keeping their details',
    hint: 'Did they agree that you keep their details?',
  },
];

export const CONSENT_SOURCES = [
  { value: 'in_person', label: 'In person' },
  { value: 'paper', label: 'On a paper form' },
  { value: 'phone', label: 'By phone' },
  { value: 'message', label: 'By message or email' },
  { value: 'website', label: 'On the website' },
] as const;

export function sourceLabel(source: string): string {
  if (source === 'email') return 'By the link in an email';
  return CONSENT_SOURCES.find((s) => s.value === source)?.label ?? 'Not stated how';
}

/** What the customer record says now, which is also right for answers older than the history. */
export const consentGiven = (record: ErpRecord, field: string): boolean => record[field] === true;

export const consentsKey = (customerId: string) => `customers:consents:${customerId}`;

export async function fetchConsents(
  customerId: string,
  signal: AbortSignal,
): Promise<readonly ConsentAnswer[]> {
  const data = await callErpFunction<{ consents?: ConsentAnswer[] | null } | null>(
    'listCustomerConsents',
    { customer_id: customerId },
    signal,
  );
  return data?.consents ?? [];
}

export async function recordConsent(input: {
  readonly customerId: string;
  readonly kind: ConsentKind;
  readonly granted: boolean;
  readonly source: string;
}): Promise<void> {
  await callErpFunction('recordCustomerConsent', {
    customer_id: input.customerId,
    kind: input.kind,
    granted: input.granted,
    source: input.source,
  });
  invalidateErpResources(consentsKey(input.customerId));
  invalidateErpResources('entity:Customer');
}
