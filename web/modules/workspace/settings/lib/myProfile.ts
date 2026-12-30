/**
 * Settings → My profile: the signed-in person's ERP account (`GET /auth/me`)
 * and their employee record in the open company
 * (`getMyEmployeeProfile`). Only the self-service fields are theirs to change
 * (`updateMyEmployeeProfile`): an empty value clears one.
 */

import { dayMediumLabel, isoDayOf } from '@erp/kit/days';

export interface MyEmployee {
  readonly id: string;
  readonly fullName: string;
  readonly email: string;
  readonly phone: string;
  readonly badgeId: string;
  readonly employeeNumber: string;
  readonly jobTitle: string;
  readonly emergencyContactName: string;
  readonly emergencyContactPhone: string;
  readonly photoUrl: string;
}

export const SELF_SERVICE_FIELDS = [
  { key: 'phone', label: 'Phone', kind: 'phone' },
  { key: 'emergencyContactName', label: 'Emergency contact', kind: 'name' },
  { key: 'emergencyContactPhone', label: 'Emergency contact phone', kind: 'phone' },
  { key: 'photoUrl', label: 'Photo URL', kind: 'url' },
] as const;

export type SelfServiceKey = (typeof SELF_SERVICE_FIELDS)[number]['key'];
export type SelfServiceDraft = Record<SelfServiceKey, string>;

const API_KEYS: Readonly<Record<SelfServiceKey, string>> = {
  phone: 'phone',
  emergencyContactName: 'emergency_contact_name',
  emergencyContactPhone: 'emergency_contact_phone',
  photoUrl: 'photo_url',
};

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

export function readMyEmployee(payload: unknown): MyEmployee | null {
  const body = payload && typeof payload === 'object' ? (payload as Record<string, unknown>) : {};
  const row = body['employee'];
  if (!row || typeof row !== 'object') return null;
  const e = row as Record<string, unknown>;
  const id = text(e['id']);
  if (!id) return null;
  return {
    id,
    fullName: text(e['full_name']),
    email: text(e['email']),
    phone: text(e['phone']),
    badgeId: text(e['badge_id']),
    employeeNumber: text(e['employee_number']),
    jobTitle: text(e['job_title']),
    emergencyContactName: text(e['emergency_contact_name']),
    emergencyContactPhone: text(e['emergency_contact_phone']),
    photoUrl: text(e['photo_url']),
  };
}

export function selfServiceDraft(employee: MyEmployee): SelfServiceDraft {
  return {
    phone: employee.phone,
    emergencyContactName: employee.emergencyContactName,
    emergencyContactPhone: employee.emergencyContactPhone,
    photoUrl: employee.photoUrl,
  };
}

/** The first problem with a field the server would refuse, or null. */
export function selfServiceError(key: SelfServiceKey, value: string): string | null {
  const v = value.trim();
  if (v === '') return null;
  const field = SELF_SERVICE_FIELDS.find((f) => f.key === key)!;
  if (field.kind === 'phone') {
    if (v.length > 32) return `${field.label} must be at most 32 characters.`;
    if (!/^[0-9+\-(). ]+$/.test(v))
      return `${field.label} may contain only digits, spaces and + - ( ) .`;
    if ((v.match(/\d/g) ?? []).length < 3) return `${field.label} must contain at least 3 digits.`;
  }
  if (field.kind === 'name' && [...v].length > 200)
    return `${field.label} must be at most 200 characters.`;
  if (field.kind === 'url') {
    if (new TextEncoder().encode(v).length > 2048) return 'Photo URL must be at most 2048 bytes.';
    if (
      /[\s\p{Cc}\\]/u.test(v) ||
      !(
        /^https?:\/\/[^/]/i.test(v) ||
        /^\/(?!\/)/.test(v) ||
        /^icon:.{1,59}$/.test(v) ||
        /^default:(avatar|role|product|party|place|logo)\/[a-z0-9]+(?:-[a-z0-9]+)*$/.test(v)
      )
    )
      return `${field.label} must be a web address or an uploaded image path.`;
    if (/^https?:/i.test(v)) {
      try {
        const url = new URL(v);
        if (url.username || url.password) return 'Photo URL cannot include a username or password.';
      } catch {
        return 'Photo URL must be a web address.';
      }
    }
  }
  return null;
}

/** `updateMyEmployeeProfile` payload: only the fields that changed (empty clears). */
export function selfServicePatch(
  saved: SelfServiceDraft,
  draft: SelfServiceDraft,
): Record<string, string> {
  const out: Record<string, string> = {};
  for (const field of SELF_SERVICE_FIELDS) {
    const next = draft[field.key].trim();
    if (next !== saved[field.key].trim()) out[API_KEYS[field.key]] = next;
  }
  return out;
}

export function initialsOf(name: string, email: string): string {
  const source = name.trim() || email.trim();
  const parts = source.split(/[\s@._-]+/).filter(Boolean);
  return (
    parts.length > 1
      ? `${[...parts[0]!][0]}${[...parts[1]!][0]}`
      : [...(parts[0] ?? '?')].slice(0, 2).join('')
  ).toUpperCase();
}

/**
 * A calendar day (a `date` column such as the hire date) as "Nov 18, 2026",
 * read in UTC so it does not shift a day west of Greenwich; "—" when unset.
 */
export function calendarDayLabel(value: unknown): string {
  const day = isoDayOf(value);
  return day && day >= '1971-01-01' ? dayMediumLabel(day) : '—';
}
