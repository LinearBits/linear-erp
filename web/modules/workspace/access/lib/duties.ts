import { callErpFunction } from '@erp-platform/api/client';
import { sortRowsBy } from '@erp/kit/sort';
import { roleLabel } from './roles';
import { formatDay } from './format';
import { actionLabel, resourceLabel } from './permissionAreas';

/** Two permissions one person should not hold together (`listPermissionPairs`). */
export interface PermissionPair {
  /** Permissions as `resource:action`. */
  readonly first: string;
  readonly second: string;
  readonly reason: string;
  readonly mode: 'warn' | 'off';
  /** A pair every company starts with: switched off, never removed. */
  readonly starting: boolean;
}

export interface PairList {
  readonly pairs: readonly PermissionPair[];
  readonly can_change: boolean;
}

export interface HeldRole {
  readonly role_type: string;
  readonly role_name?: string;
  readonly role_id?: string;
  readonly every_company: boolean;
  readonly branches: readonly string[];
  readonly ends_at?: string;
}

export interface PersonAccess {
  readonly user_id: string;
  readonly name?: string;
  readonly email?: string;
  readonly can_sign_in: boolean;
  readonly last_sign_in?: string;
  readonly roles: readonly HeldRole[];
  readonly administrator: boolean;
  readonly pairs: readonly PermissionPair[];
}

export interface SignedReview {
  readonly id: string;
  readonly signed_off_by: string;
  readonly signed_off_name: string;
  readonly at: string;
  readonly note: string;
  readonly people_count: number;
  readonly conflict_count: number;
  readonly people?: readonly PersonAccess[];
}

/** Who has access to the company now (`getAccessReview`). */
export interface AccessReview {
  readonly people: readonly PersonAccess[];
  readonly fingerprint: string;
  readonly at: string;
  readonly signed: readonly SignedReview[];
  readonly can_sign_off: boolean;
}

/** What `previewPermissionPairs` is asked: roles for somebody, or a role being written. */
export type PairQuestion = Readonly<Record<string, unknown>>;

export interface PairAnswer {
  readonly pairs: readonly PermissionPair[];
  readonly already: readonly PermissionPair[];
  readonly everything: boolean;
}

export const askPairs = (question: PairQuestion, signal?: AbortSignal) =>
  callErpFunction<PairAnswer | null>('previewPermissionPairs', question, signal);

export const pairKey = (pair: Pick<PermissionPair, 'first' | 'second'>) =>
  `${pair.first}+${pair.second}`;

/** "Create suppliers" for `vendor:create`. */
export function permissionLabel(permission: string): string {
  const [resource = '', action = ''] = permission.split(':');
  const area = resourceLabel(resource);
  return `${actionLabel(action)} ${area.charAt(0).toLowerCase()}${area.slice(1)}`;
}

/** "Create payments and create suppliers". */
export function pairLabel(pair: Pick<PermissionPair, 'first' | 'second'>): string {
  const second = permissionLabel(pair.second);
  return `${permissionLabel(pair.first)} and ${second.charAt(0).toLowerCase()}${second.slice(1)}`;
}

export function personName(person: Pick<PersonAccess, 'name' | 'email'>): string {
  return person.name || person.email || 'Someone whose account was removed';
}

export const heldRoleName = (role: HeldRole) => role.role_name || roleLabel(role.role_type);

/** Where a role counts: every company, some branches, or the whole company. */
export function heldRoleReach(role: HeldRole): string {
  const branches = role.branches.length > 0 ? role.branches.join(', ') : 'Every branch';
  return role.every_company ? 'Every company' : branches;
}

const DAY_MS = 86_400_000;

/** Longer ago than this, an account nobody uses is worth asking about. */
export const QUIET_DAYS = 90;

/** Whether somebody who may sign in never did, or not for `QUIET_DAYS`. */
export function isQuiet(person: PersonAccess, now: Date = new Date()): boolean {
  if (!person.can_sign_in) return false;
  if (!person.last_sign_in) return true;
  return now.getTime() - new Date(person.last_sign_in).getTime() > QUIET_DAYS * DAY_MS;
}

export const EXPIRING_DAYS = 30;

export function endsSoon(role: HeldRole, now: Date): boolean {
  if (!role.ends_at) return false;
  const remaining = Date.parse(role.ends_at) - now.getTime();
  return remaining >= 0 && remaining <= EXPIRING_DAYS * DAY_MS;
}

export const REVIEW_FILTERS = ['all', 'pairs', 'admins', 'quiet', 'blocked', 'expiring'] as const;
export type ReviewFilter = (typeof REVIEW_FILTERS)[number];

export function filterPeople(
  people: readonly PersonAccess[],
  filter: ReviewFilter,
  query: string,
  now: Date = new Date(),
): readonly PersonAccess[] {
  const q = query.trim().toLowerCase();
  return people.filter((p) => {
    if (filter === 'pairs' && p.pairs.length === 0) return false;
    if (filter === 'admins' && !p.administrator) return false;
    if (filter === 'quiet' && !isQuiet(p, now)) return false;
    if (filter === 'blocked' && p.can_sign_in) return false;
    if (filter === 'expiring' && !p.roles.some((role) => endsSoon(role, now))) return false;
    if (!q) return true;
    return [p.name, p.email, ...p.roles.flatMap((r) => [heldRoleName(r), heldRoleReach(r)])]
      .join(' ')
      .toLowerCase()
      .includes(q);
  });
}

export const REVIEW_SORTS = [
  'person',
  '-person',
  'roles',
  '-roles',
  'last',
  '-last',
  'pairs',
  '-pairs',
] as const;
export type ReviewSort = (typeof REVIEW_SORTS)[number];

export function sortPeople(people: readonly PersonAccess[], sort: ReviewSort | '') {
  return sortRowsBy(people, sort || undefined, {
    person: personName,
    roles: (person) => person.roles.length,
    last: (person) =>
      person.can_sign_in && person.last_sign_in ? Date.parse(person.last_sign_in) : null,
    pairs: (person) => person.pairs.length,
  });
}

export const REVIEW_CSV_HEADER = [
  'Person',
  'Email',
  'Can sign in',
  'Last sign-in',
  'Role',
  'Branches',
  'Role ends',
  'Holds together',
];

/** One line per role, retaining accounts without any assigned roles. */
export function reviewCsvRows(people: readonly PersonAccess[]): string[][] {
  return people.flatMap((p) => {
    const roles = p.roles.length > 0 ? p.roles : [null];
    return roles.map((role) => [
      personName(p),
      p.email ?? '',
      p.can_sign_in ? 'Yes' : 'No',
      p.last_sign_in ? formatDay(p.last_sign_in) : 'Never',
      role ? heldRoleName(role) : '',
      role ? heldRoleReach(role) : '',
      role?.ends_at ? formatDay(role.ends_at) : '',
      p.administrator ? 'Everything (administrator)' : p.pairs.map(pairLabel).join('; '),
    ]);
  });
}
