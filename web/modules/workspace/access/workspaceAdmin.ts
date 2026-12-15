import { formatMinorUnits } from '@erp/kit/format';

/**
 * Pure rules behind the workspace administration screens (security, single
 * sign-on, billing, usage): address-range parsing, billing status tones, and
 * the copy for sign-in policies. No I/O, so they are unit tested.
 */

/* ── Address ranges (IP allow-lists) ─────────────────────────────────────── */

function ipv4(text: string): boolean {
  const parts = text.split('.');
  return (
    parts.length === 4 &&
    parts.every((p) => /^\d{1,3}$/.test(p) && Number(p) <= 255 && (p === '0' || !p.startsWith('0')))
  );
}

function ipv6(text: string): boolean {
  if (!text.includes(':') || !/^[0-9a-f:.]+$/i.test(text)) return false;
  try {
    return new URL(`http://[${text}]/`).hostname.length > 2;
  } catch {
    return false;
  }
}

/**
 * One allow-list entry as the server stores it: a CIDR range. A bare address
 * becomes a single-address range (`/32`, `/128`). Null when it is not one.
 */
export function normalizeCidr(raw: string): string | null {
  const text = raw.trim();
  if (!text) return null;
  const [address = '', prefix, extra] = text.split('/');
  if (extra !== undefined) return null;
  const v4 = ipv4(address);
  const v6 = !v4 && ipv6(address);
  if (!v4 && !v6) return null;
  const max = v4 ? 32 : 128;
  if (prefix === undefined) return `${address.toLowerCase()}/${max}`;
  if (!/^\d{1,3}$/.test(prefix) || Number(prefix) > max) return null;
  return `${address.toLowerCase()}/${Number(prefix)}`;
}

/** Entries from a textarea (one per line, or comma separated): the ranges, and what did not parse. */
export function parseCidrList(text: string): { valid: string[]; invalid: string[] } {
  const valid: string[] = [];
  const invalid: string[] = [];
  for (const entry of text.split(/[\n,]+/)) {
    const trimmed = entry.trim();
    if (!trimmed) continue;
    const cidr = normalizeCidr(trimmed);
    if (!cidr) invalid.push(trimmed);
    else if (!valid.includes(cidr)) valid.push(cidr);
  }
  return { valid, invalid };
}

/* ── Sign-in policies ────────────────────────────────────────────────────── */

export type MfaEnforcement = 'off' | 'admins' | 'all';

export const MFA_OPTIONS: readonly {
  readonly value: MfaEnforcement;
  readonly label: string;
  readonly hint: string;
}[] = [
  { value: 'off', label: 'Optional', hint: 'Members choose whether to use it.' },
  { value: 'admins', label: 'Admins', hint: 'Required for workspace and company admins.' },
  { value: 'all', label: 'Everyone', hint: 'Required for every member.' },
];

export function readMfa(value: unknown): MfaEnforcement {
  return value === 'admins' || value === 'all' ? value : 'off';
}

/** Only a workspace owner changes how the whole workspace signs in (`tenant.IsTenantAdminRole`). */
export function isWorkspaceOwner(role: string | undefined): boolean {
  const r = (role ?? '').trim().toLowerCase();
  return r === 'tenant_admin' || r === 'owner' || r === 'admin' || r === 'platform_admin';
}

/**
 * Deleting the workspace is the owner's alone: a platform operator acting in
 * it is refused (`DeleteTenantWorkspace`), so it is not offered to one.
 */
export function canDeleteWorkspace(role: string | undefined): boolean {
  return isWorkspaceOwner(role) && (role ?? '').trim().toLowerCase() !== 'platform_admin';
}

/**
 * Making another member a workspace admin is open to a workspace admin, not
 * only the owner (`rolelevel.CanGrant`), so a workspace can have a second one
 * before its first leaves. Never for oneself, and a platform operator does it
 * from the platform console.
 */
export function canMakeWorkspaceAdmin(role: string | undefined, isSelf: boolean): boolean {
  return !isSelf && canDeleteWorkspace(role);
}

export type PairingMode = 'any' | 'code_only' | 'admin_only';

export const PAIRING_OPTIONS: readonly {
  readonly value: PairingMode;
  readonly label: string;
  readonly hint: string;
}[] = [
  { value: 'any', label: 'Any method', hint: 'A till pairs with a code or an admin sign-in.' },
  { value: 'code_only', label: 'Pairing code', hint: 'A till pairs only with a one-time code.' },
  { value: 'admin_only', label: 'Admin only', hint: 'Only an admin can pair a till.' },
];

export function readPairingMode(value: unknown): PairingMode {
  return value === 'code_only' || value === 'admin_only' ? value : 'any';
}

/** Email domains for single sign-on: lower case, no `@`, deduplicated; and what is not a domain. */
export function parseDomains(text: string): { valid: string[]; invalid: string[] } {
  const valid: string[] = [];
  const invalid: string[] = [];
  for (const entry of text.split(/[\s,]+/)) {
    const domain = entry.trim().replace(/^@/, '').toLowerCase();
    if (!domain) continue;
    if (!/^(?=.{1,253}$)([a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/.test(domain)) {
      invalid.push(entry.trim());
    } else if (!valid.includes(domain)) {
      valid.push(domain);
    }
  }
  return { valid, invalid };
}

/* ── Billing ─────────────────────────────────────────────────────────────── */

export type BillingTone = 'good' | 'warn' | 'bad' | 'muted' | 'accent';

/** Stripe subscription statuses, in the words and tones the billing screen uses. */
export function billingStatus(status: string | undefined): { label: string; tone: BillingTone } {
  switch ((status ?? '').toLowerCase()) {
    case 'active':
      return { label: 'Active', tone: 'good' };
    case 'trialing':
      return { label: 'Trial', tone: 'accent' };
    case 'past_due':
      return { label: 'Payment overdue', tone: 'bad' };
    case 'unpaid':
      return { label: 'Unpaid', tone: 'bad' };
    case 'incomplete':
      return { label: 'Awaiting payment', tone: 'warn' };
    case 'incomplete_expired':
      return { label: 'Payment expired', tone: 'bad' };
    case 'canceled':
    case 'cancelled':
      return { label: 'Cancelled', tone: 'muted' };
    case 'paused':
      return { label: 'Paused', tone: 'warn' };
    case '':
      return { label: 'No subscription', tone: 'muted' };
    default:
      return { label: status ?? '', tone: 'muted' };
  }
}

export interface BillingRenewal {
  /** What the period-end date means: the next charge, the last day, or the day it stopped. */
  readonly label: 'Renews' | 'Ends' | 'Ended' | 'Period ends';
  readonly hint: string | undefined;
  /** The subscription is over; nothing more will be charged. */
  readonly ended: boolean;
}

/**
 * What happens at the end of a subscription's period, from its status and its
 * cancel-at-period-end flag: only a live subscription that is not set to
 * cancel renews.
 */
export function billingRenewal(
  sub: { readonly status: string; readonly cancelAtPeriodEnd: boolean } | null | undefined,
): BillingRenewal {
  if (!sub) return { label: 'Renews', hint: undefined, ended: false };
  const status = sub.status.toLowerCase();
  if (status === 'canceled' || status === 'cancelled' || status === 'incomplete_expired')
    return { label: 'Ended', hint: 'Will not renew', ended: true };
  if (sub.cancelAtPeriodEnd) return { label: 'Ends', hint: 'Cancels at period end', ended: false };
  switch (status) {
    case 'active':
    case 'trialing':
      return { label: 'Renews', hint: 'Renews automatically', ended: false };
    case 'past_due':
      return { label: 'Renews', hint: 'Renewal payment is overdue', ended: false };
    case 'unpaid':
      return { label: 'Period ends', hint: 'On hold until the invoice is paid', ended: false };
    case 'incomplete':
      return { label: 'Period ends', hint: 'Starts once the first payment clears', ended: false };
    case 'paused':
      return { label: 'Period ends', hint: 'Will not renew while paused', ended: false };
    default:
      return { label: 'Period ends', hint: undefined, ended: false };
  }
}

export function invoiceTone(status: string): BillingTone {
  switch (status.toLowerCase()) {
    case 'paid':
      return 'good';
    case 'open':
      return 'warn';
    case 'uncollectible':
      return 'bad';
    default:
      return 'muted';
  }
}

/** Stripe amounts are in the currency's minor unit: cents, fils, or whole yen. */
export function formatCents(cents: number, currency: string | undefined): string {
  return formatMinorUnits(cents, currency);
}

/** Whole days from `now` until `iso` (negative once past); null without a date. */
export function daysUntil(iso: string | null | undefined, now: Date = new Date()): number | null {
  if (!iso) return null;
  const at = new Date(iso).getTime();
  if (Number.isNaN(at)) return null;
  return Math.ceil((at - now.getTime()) / 86_400_000);
}
