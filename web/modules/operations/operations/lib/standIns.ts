import { dayMediumLabel } from '@erp/kit/days';
import { requestLabel } from './approvalChain';

/** One approver's stand-in (`listApprovalStandIns`): days are company days. */
export interface StandIn {
  readonly id: string;
  readonly approver_id: string;
  readonly approver_name: string;
  readonly stand_in_id: string;
  readonly stand_in_name: string;
  readonly starts_on: string;
  readonly ends_on: string;
  readonly record_types: readonly string[];
  readonly state: 'upcoming' | 'active' | 'over' | 'ended';
  readonly can_change: boolean;
  readonly can_edit?: boolean;
  readonly can_end?: boolean;
}

export interface StandInPerson {
  readonly id: string;
  readonly name: string;
  readonly can_name_for: boolean;
}

export interface StandInList {
  readonly today: string;
  readonly items: readonly StandIn[];
  readonly people: readonly StandInPerson[];
  readonly record_types: readonly string[];
}

export interface StandInDraft {
  readonly id: string;
  readonly approver: string;
  readonly standIn: string;
  readonly from: string;
  readonly to: string;
  readonly types: readonly string[];
}

export const isCurrent = (row: StandIn) => row.state === 'active' || row.state === 'upcoming';

/** "24 Dec 2026", or "24 Dec 2026 to 3 Jan 2027". */
export function standInDays(row: Pick<StandIn, 'starts_on' | 'ends_on'>): string {
  const from = dayMediumLabel(row.starts_on);
  return row.starts_on === row.ends_on ? from : `${from} to ${dayMediumLabel(row.ends_on)}`;
}

/** What it covers: "every request", or the kinds named. */
export function standInCovers(types: readonly string[]): string {
  if (types.length === 0) return 'Every request';
  return types
    .map((type, i) => (i ? requestLabel(type).toLowerCase() : requestLabel(type)))
    .join(', ');
}

export function newDraft(list: StandInList, userId: string): StandInDraft {
  const own = list.people.find((p) => p.id === userId && p.can_name_for);
  return {
    id: '',
    approver: own?.id ?? list.people.find((p) => p.can_name_for)?.id ?? '',
    standIn: '',
    from: list.today,
    to: list.today,
    types: [],
  };
}

export const draftOf = (row: StandIn): StandInDraft => ({
  id: row.id,
  approver: row.approver_id,
  standIn: row.stand_in_id,
  from: row.starts_on,
  to: row.ends_on,
  types: row.record_types,
});

/** What keeps a draft from being saved, in words; '' when nothing does. */
export function draftProblem(draft: StandInDraft): string {
  if (!draft.approver) return 'Choose who is away.';
  if (!draft.standIn) return 'Choose who stands in.';
  if (!draft.from || !draft.to) return 'Choose the first and the last day.';
  if (draft.to < draft.from) return 'The last day is before the first.';
  return '';
}

/** The stand-ins in force that concern the viewer: whom they decide for, and who decides for them. */
export function myStandIns(list: StandInList | undefined, userId: string) {
  const active = (list?.items ?? []).filter((row) => row.state === 'active');
  return {
    decidesFor: active.filter((row) => row.stand_in_id === userId),
    decidedBy: active.filter((row) => row.approver_id === userId),
  };
}
