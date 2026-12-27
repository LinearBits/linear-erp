import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { ErpActionInput, ErpRecord } from '@erp/kit/entity';
import type { CustomerCard } from './merge';

export function refreshEnquiries(): void {
  invalidateErpResources('entity:CustomerEnquiry');
  invalidateErpResources('customers:follow-ups');
}

export const settleEnquiry =
  (outcome: 'won' | 'lost' | 'open') =>
  async (record: ErpRecord, input: ErpActionInput): Promise<unknown> => {
    const result = await callErpFunction('settleEnquiry', {
      enquiry_id: record.id,
      outcome,
      ...(input.reason ? { reason: input.reason } : {}),
    });
    refreshEnquiries();
    return result;
  };

/** Customers reached at the same address or number as whoever asked. */
export async function fetchLikelyCustomers(
  enquiryId: string,
  signal: AbortSignal,
): Promise<readonly CustomerCard[]> {
  const data = await callErpFunction<{ customers?: readonly CustomerCard[] | null } | null>(
    'findEnquiryCustomers',
    { enquiry_id: enquiryId },
    signal,
  );
  return data?.customers ?? [];
}

export interface ConvertedEnquiry {
  readonly customer_id: string;
  readonly customer_added: boolean;
  readonly quotation_id?: string;
  readonly quotation_number?: string;
}

export async function convertEnquiry(
  enquiryId: string,
  choice: { readonly customerId: string; readonly quotation: boolean },
): Promise<ConvertedEnquiry> {
  const done = await callErpFunction<ConvertedEnquiry>('convertEnquiry', {
    enquiry_id: enquiryId,
    ...(choice.customerId ? { customer_id: choice.customerId } : {}),
    quotation: choice.quotation,
  });
  refreshEnquiries();
  invalidateErpResources('entity:Customer');
  invalidateErpResources('entity:Quotation');
  return done;
}

/** Something promised to a customer or to someone who asked (`listFollowUps`). */
export interface FollowUp {
  readonly kind: 'enquiry' | 'contact';
  readonly id: string;
  readonly customer_id?: string;
  readonly name: string;
  readonly phone?: string;
  readonly email?: string;
  readonly about: string;
  readonly todo?: string;
  readonly due_on: string;
  readonly owner_id?: string;
  readonly owner_name?: string;
}

export interface FollowUps {
  readonly today: string;
  readonly follow_ups: readonly FollowUp[];
  readonly total: number;
}

export const followUpsKey = (mine: boolean, days: number) =>
  `customers:follow-ups:${mine ? 'mine' : 'all'}:${days}`;

export async function fetchFollowUps(
  mine: boolean,
  days: number,
  signal: AbortSignal,
  paging?: { readonly limit?: number; readonly offset?: number },
): Promise<FollowUps> {
  const params: Record<string, unknown> = { mine, days };
  if (paging?.limit && paging.limit > 0) params.limit = paging.limit;
  if (paging?.offset && paging.offset > 0) params.offset = paging.offset;
  const data = await callErpFunction<FollowUps>('listFollowUps', params, signal);
  return { ...data, follow_ups: data.follow_ups ?? [] };
}

export async function finishFollowUp(
  item: Pick<FollowUp, 'kind' | 'id'>,
  next: { readonly step: string; readonly on: string } = { step: '', on: '' },
): Promise<void> {
  await callErpFunction('finishFollowUp', {
    kind: item.kind,
    id: item.id,
    ...(item.kind === 'enquiry' ? { next_step: next.step.trim(), next_step_on: next.on } : {}),
  });
  refreshEnquiries();
  invalidateErpResources('customers:interactions:');
}

/** The follow-ups in the order they are worked through, under the day each falls on. */
export function byDay(
  list: readonly FollowUp[],
  today: string,
): readonly {
  readonly title: string;
  readonly late?: boolean;
  readonly items: readonly FollowUp[];
}[] {
  const late = list.filter((f) => f.due_on < today);
  const now = list.filter((f) => f.due_on === today);
  const soon = list.filter((f) => f.due_on > today).toReversed();
  return [
    { title: 'Today', items: now },
    { title: 'Overdue', late: true, items: late },
    { title: 'Coming up', items: soon },
  ].filter((group) => group.items.length > 0);
}
