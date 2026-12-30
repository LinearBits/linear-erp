import { apiUrl } from '@linearbits/shared/api/request';
import { isIsoDay, localIsoDay } from '@erp/kit/days';
import { countOf, formatCount } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

/** Everything the privacy screens read starts with this. */
export const PRIVACY_KEY = 'access:privacy:';

export type PersonKind = 'customer' | 'employee';
export type PrivacyRequestKind = 'export' | 'erase';
export type PrivacyStatus = 'open' | 'completed' | 'refused';

/** One kind of record the company keeps about the person. */
export interface HeldRecords {
  readonly label: string;
  readonly records: number;
  /** Documents that keep the name for the years the company set. */
  readonly name_stays?: number;
}

export interface PrivacyRequest {
  readonly id: string;
  readonly person_kind: PersonKind;
  readonly person_id: string;
  readonly person_name: string;
  readonly kind: PrivacyRequestKind;
  readonly status: PrivacyStatus;
  readonly received_on: string;
  readonly due_on: string;
  readonly note?: string;
  readonly requested_by?: string;
  readonly decided_by?: string;
  readonly decided_at?: string;
  readonly decision_note?: string;
  readonly names_kept_until?: string;
  readonly removed: readonly HeldRecords[];
}

export interface PrivacyRequestDetails extends PrivacyRequest {
  readonly held: readonly HeldRecords[];
  /** What has to be settled before the person can be erased. */
  readonly blockers: readonly string[];
  readonly replacement: string;
  readonly keep_names_years: number;
  readonly can_approve: boolean;
  /** Nobody else can approve, so the caller says why. */
  readonly needs_reason: boolean;
}

export interface PrivacyPage {
  readonly requests: readonly PrivacyRequest[];
  readonly total: number;
  readonly open: number;
  readonly overdue: number;
  readonly partial?: boolean;
}

export interface PrivacySettings {
  readonly customer_name: string;
  readonly employee_name: string;
  readonly keep_names_years: number;
  readonly answer_days: number;
}

export const PRIVACY_PAGE_SIZE = 50;

export async function listPrivacyRequests(
  status: PrivacyStatus | '',
  page: number,
  signal: AbortSignal,
  search = false,
): Promise<PrivacyPage> {
  const read = (index: number) =>
    callErpFunction<PrivacyPage>(
      'listPrivacyRequests',
      { status, offset: (index - 1) * PRIVACY_PAGE_SIZE },
      signal,
    );
  const first = await read(search ? 1 : page);
  if (!search || first.total <= first.requests.length) return first;
  const requests = new Map(first.requests.map((request) => [request.id, request]));
  let partial = false;
  for (let index = 2; index <= 5 && requests.size < first.total; index++) {
    const more = await read(index);
    if (more.total !== first.total || more.requests.length === 0) {
      partial = true;
      break;
    }
    for (const item of more.requests) requests.set(item.id, item);
  }
  return {
    ...first,
    requests: [...requests.values()],
    partial: partial || requests.size < first.total,
  };
}

export function getPrivacyRequest(id: string, signal: AbortSignal): Promise<PrivacyRequestDetails> {
  return callErpFunction<PrivacyRequestDetails>('getPrivacyRequest', { id }, signal);
}

export async function createPrivacyRequest(input: {
  readonly person_kind: PersonKind;
  readonly person_id: string;
  readonly kind: PrivacyRequestKind;
  readonly received_on: string;
  readonly note: string;
}): Promise<PrivacyRequest> {
  const request = await callErpFunction<PrivacyRequest>('createPrivacyRequest', { ...input });
  invalidateErpResources(PRIVACY_KEY);
  return request;
}

export async function decidePrivacyRequest(
  id: string,
  decision: 'erase' | 'refuse',
  reason: string,
): Promise<PrivacyRequest> {
  const request = await callErpFunction<PrivacyRequest>('decidePrivacyRequest', {
    id,
    decision,
    reason: reason.trim(),
  });
  invalidateErpResources(PRIVACY_KEY);
  // The person's name changes wherever it is shown.
  if (decision === 'erase') invalidateErpResources('entity:');
  return request;
}

/** A link that starts the download of the person's copy; it works for a few minutes. */
export async function privacyCopyLink(id: string): Promise<string> {
  const data = await callErpFunction<{ url?: string } | null>('getPrivacyCopyLink', { id });
  if (!data?.url) throw new Error('The server gave no download link.');
  invalidateErpResources(PRIVACY_KEY);
  return apiUrl(data.url);
}

export function getPrivacySettings(signal: AbortSignal): Promise<PrivacySettings> {
  return callErpFunction<PrivacySettings>('getPrivacySettings', {}, signal);
}

export async function savePrivacySettings(settings: PrivacySettings): Promise<PrivacySettings> {
  const saved = await callErpFunction<PrivacySettings>('savePrivacySettings', { ...settings });
  invalidateErpResources(PRIVACY_KEY);
  return saved;
}

export const KIND_LABEL: Readonly<Record<PrivacyRequestKind, string>> = {
  export: 'Copy of their data',
  erase: 'Erase their details',
};

export const PERSON_LABEL: Readonly<Record<PersonKind, string>> = {
  customer: 'Customer',
  employee: 'Employee',
};

export const isPersonKind = (value: string): value is PersonKind =>
  value === 'customer' || value === 'employee';

/** Whether an open request is past the day it had to be answered by. */
export function isOverdue(request: PrivacyRequest, today = localIsoDay()): boolean {
  return request.status === 'open' && isIsoDay(request.due_on) && request.due_on < today;
}

/** "12 sales · 3 invoices, name kept on 2". */
export function heldText(held: HeldRecords): string {
  const records = countOf(held.records, 'record');
  if (!held.name_stays) return records;
  return `${records}, the name stays on ${formatCount(held.name_stays)}`;
}

/** What the company's rule does to the name on invoices, payments and payslips. */
export function namesRule(years: number, replacement: string): string {
  if (years === 0) return `The name becomes “${replacement}” everywhere, on old documents too.`;
  return `The name becomes “${replacement}”. Invoices, payments and payslips keep the name for ${countOf(years, 'year')} from their date, because the law asks for complete records, and lose it after that.`;
}
