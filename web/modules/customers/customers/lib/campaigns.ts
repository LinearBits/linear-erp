import { callErpFunction, createEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { ErpRecord } from '@erp/kit/entity';
import type { CustomerCard } from './merge';

/** How many of a segment a campaign gets to, and why not the others. */
export interface CampaignPreview {
  readonly members: number;
  readonly will_get: number;
  readonly no_consent: number;
  readonly no_email: number;
  readonly doubles: number;
  readonly mail_ready: boolean;
  readonly mail_problem?: string;
  readonly per_day: number;
}

export const PERSON_STATUSES = [
  { value: 'waiting', label: 'Waiting', tone: 'muted' },
  { value: 'queued', label: 'On its way', tone: 'accent' },
  { value: 'sent', label: 'Sent', tone: 'good' },
  { value: 'failed', label: 'Not delivered', tone: 'bad' },
  { value: 'skipped', label: 'Left out', tone: 'warn' },
] as const;

export type PersonStatus = (typeof PERSON_STATUSES)[number]['value'];

/** One web address of a campaign's email, and who followed it. */
export interface CampaignLink {
  readonly url: string;
  readonly label?: string;
  /** People who followed it, each counted once. */
  readonly people: number;
  /** Every time it was followed. */
  readonly clicks: number;
}

export interface CampaignProgress {
  readonly status: string;
  readonly waiting_for: string;
  readonly people: Partial<Record<PersonStatus, number>>;
  readonly unsubscribed: number;
  /** Whether this campaign counts opens and clicks at all. */
  readonly counted: boolean;
  readonly opened: number;
  readonly clicked: number;
  readonly links: readonly CampaignLink[];
}

export interface CampaignPerson {
  readonly customer: CustomerCard;
  readonly status: PersonStatus;
  readonly reason?: string;
  readonly settled_at?: string;
  readonly opened_at?: string;
  readonly clicked_at?: string;
  readonly opens?: number;
  readonly clicks?: number;
}

export const READ_FILTERS = [
  { value: 'opened', label: 'Opened it' },
  { value: 'clicked', label: 'Followed a link' },
  { value: 'unopened', label: 'Got it, not opened' },
] as const;

/** The email as a customer gets it, written by the server that sends it. */
export interface CampaignMailPreview {
  readonly subject: string;
  readonly html: string;
  readonly counted: boolean;
}

/** Part of a whole as a percent, for "34% of those sent". */
export const shareOf = (part: number, whole: number) => (whole > 0 ? (part / whole) * 100 : 0);

export const previewKey = (segmentId: string) => `customers:campaign-preview:${segmentId}`;
export const progressKey = (id: string) => `customers:campaign-progress:${id}`;
export const peopleKey = (id: string, status: string, read: string, page: number) =>
  `customers:campaign-people:${id}:${status}:${read}:${page}`;
export const mailKey = (id: string, saved: string) => `customers:campaign-mail:${id}:${saved}`;

export function refreshCampaigns(): void {
  invalidateErpResources('entity:CustomerCampaign');
  invalidateErpResources('customers:campaign-');
}

export const fetchPreview = (segmentId: string, signal: AbortSignal) =>
  callErpFunction<CampaignPreview>('previewCampaign', { segment_id: segmentId }, signal);

export async function fetchProgress(id: string, signal: AbortSignal): Promise<CampaignProgress> {
  const data = await callErpFunction<CampaignProgress>(
    'getCampaignProgress',
    { campaign_id: id },
    signal,
  );
  return {
    ...data,
    people: data.people ?? {},
    counted: data.counted === true,
    opened: data.opened ?? 0,
    clicked: data.clicked ?? 0,
    links: data.links ?? [],
  };
}

export const fetchMailPreview = (id: string, signal: AbortSignal) =>
  callErpFunction<CampaignMailPreview>('previewCampaignMail', { campaign_id: id }, signal);

export async function fetchPeople(
  id: string,
  status: string,
  read: string,
  offset: number,
  limit: number,
  signal: AbortSignal,
): Promise<{ readonly people: readonly CampaignPerson[]; readonly total: number }> {
  const data = await callErpFunction<{ people?: CampaignPerson[] | null; total?: number }>(
    'listCampaignPeople',
    { campaign_id: id, limit, offset, ...(status ? { status } : {}), ...(read ? { read } : {}) },
    signal,
  );
  return { people: data.people ?? [], total: data.total ?? 0 };
}

export async function sendCampaignTest(id: string): Promise<string> {
  const { to } = await callErpFunction<{ to: string }>('sendCampaignTest', { campaign_id: id });
  return to;
}

export async function moveCampaign(
  step: 'startCampaign' | 'stopCampaign',
  id: string,
): Promise<CampaignProgress> {
  const progress = await callErpFunction<CampaignProgress>(step, { campaign_id: id });
  refreshCampaigns();
  return progress;
}

const COPIED = ['subject', 'message', 'button_label', 'button_url', 'segment_id'] as const;

/**
 * A new draft with the same words, for the next time. It counts opens and
 * clicks only if the one it came from did: a choice not to count stays made.
 */
export async function copyCampaign(record: ErpRecord): Promise<string> {
  const made = await createEntity('CustomerCampaign', {
    name: `${String(record['name'] ?? 'Campaign')} (copy)`,
    ...Object.fromEntries(COPIED.filter((k) => record[k]).map((k) => [k, record[k]])),
    track_engagement: record['track_engagement'] === true,
  });
  refreshCampaigns();
  return String(made.id ?? '');
}
