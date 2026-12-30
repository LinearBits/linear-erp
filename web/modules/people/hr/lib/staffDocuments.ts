import type { ErpFieldOption } from '@erp/kit/entity';
import { dayMediumLabel, isoDayOf } from '@erp/kit/days';
import { list, obj, text } from './raw';

/** Employees' papers, their contracts, and the dates that come up. */

const opt = (value: string, label: string, tone: ErpFieldOption['tone'] = 'neutral') => ({
  value,
  label,
  tone,
});

export const DOCUMENT_TYPES: readonly ErpFieldOption[] = [
  opt('national_id', 'Identity card'),
  opt('passport', 'Passport'),
  opt('residence_permit', 'Residence permit'),
  opt('work_permit', 'Work permit'),
  opt('health_certificate', 'Health certificate'),
  opt('driving_licence', 'Driving licence'),
  opt('qualification', 'Qualification'),
  opt('insurance', 'Insurance'),
  opt('other', 'Other document'),
];

/** Only the server moves these: checking a document, or changing what it says. */
export const DOCUMENT_STATUS: readonly ErpFieldOption[] = [
  { ...opt('pending', 'To be checked', 'warn'), selectable: false },
  { ...opt('verified', 'Checked', 'good'), selectable: false },
  { ...opt('rejected', 'Sent back', 'bad'), selectable: false },
];

export const CONTRACT_TYPES: readonly ErpFieldOption[] = [
  opt('permanent', 'Permanent'),
  opt('fixed_term', 'Fixed term'),
  opt('part_time', 'Part time'),
  opt('seasonal', 'Seasonal'),
  opt('internship', 'Internship'),
  opt('freelance', 'Freelance'),
];

const labelOf = (options: readonly ErpFieldOption[], value: string) =>
  options.find((o) => o.value === value)?.label ?? value;

export interface StaffDocument {
  readonly id: string;
  readonly type: string;
  readonly label: string;
  readonly number: string;
  readonly expires: string | null;
  readonly status: string;
  readonly reason: string;
}

export const DOCUMENT_FIELDS = [
  'id',
  'employee_id',
  'doc_type',
  'title',
  'id_number',
  'expires_on',
  'status',
  'rejection_reason',
];

export function toStaffDocument(raw: unknown): StaffDocument | null {
  const row = obj(raw);
  const id = text(row?.['id']);
  if (!row || !id) return null;
  const type = text(row['doc_type']);
  return {
    id,
    type,
    label: (type === 'other' && text(row['title'])) || labelOf(DOCUMENT_TYPES, type),
    number: text(row['id_number']),
    expires: isoDayOf(row['expires_on']) ?? null,
    status: text(row['status']) || 'pending',
    reason: text(row['rejection_reason']),
  };
}

export interface StaffContract {
  readonly id: string;
  readonly label: string;
  readonly starts: string | null;
  readonly ends: string | null;
}

export const CONTRACT_FIELDS = ['id', 'employee_id', 'contract_type', 'starts_on', 'ends_on'];

export function toStaffContract(raw: unknown): StaffContract | null {
  const row = obj(raw);
  const id = text(row?.['id']);
  if (!row || !id) return null;
  return {
    id,
    label: labelOf(CONTRACT_TYPES, text(row['contract_type'])),
    starts: isoDayOf(row['starts_on']) ?? null,
    ends: isoDayOf(row['ends_on']) ?? null,
  };
}

export type StaffDateKind = 'document' | 'contract' | 'probation' | 'training';

/** A date that comes up, or passed and was not dealt with. */
export interface StaffDate {
  readonly kind: StaffDateKind;
  readonly recordId: string;
  readonly employeeId: string;
  readonly employeeName: string;
  /** What runs out: "Work permit", "Fixed term contract", "Probation", "First aid". */
  readonly what: string;
  readonly due: string;
  readonly daysLeft: number;
}

function whatRunsOut(kind: string, what: string): string {
  switch (kind) {
    case 'document':
      return labelOf(DOCUMENT_TYPES, what);
    case 'contract':
      return `${labelOf(CONTRACT_TYPES, what)} contract`;
    case 'probation':
      return 'Probation';
    default:
      return what || 'Training';
  }
}

export function readStaffDates(raw: unknown): StaffDate[] {
  const response = obj(raw);
  const today = isoDayOf(response?.['today']);
  return list(response?.['dates']).flatMap((row) => {
    const due = isoDayOf(row['due_on']);
    const kind = text(row['kind']);
    if (!due || !['document', 'contract', 'probation', 'training'].includes(kind)) return [];
    const rawDays = row['days_left'];
    const daysLeft = today
      ? daysUntil(due, today)
      : typeof rawDays === 'number' || text(rawDays)
        ? Number(rawDays)
        : NaN;
    if (!Number.isSafeInteger(daysLeft)) return [];
    return [
      {
        kind: kind as StaffDateKind,
        recordId: text(row['record_id']),
        employeeId: text(row['employee_id']),
        employeeName: text(row['employee_name']) || 'Employee',
        what: whatRunsOut(kind, text(row['what'])),
        due,
        daysLeft,
      },
    ];
  });
}

/** When something runs out, in words, with how urgent it is. */
export function dueLabel(daysLeft: number, day: string): ErpFieldOption {
  const tone = daysLeft <= 7 ? 'bad' : daysLeft <= 30 ? 'warn' : 'neutral';
  const label =
    daysLeft < 0
      ? `Ran out ${dayMediumLabel(day)}`
      : daysLeft === 0
        ? 'Runs out today'
        : daysLeft === 1
          ? 'Runs out tomorrow'
          : `${daysLeft} days left`;
  return { value: day, label, tone };
}

/** Whole days from `today` to `day`, both `YYYY-MM-DD`. */
export function daysUntil(day: string, today: string): number {
  return Math.round(
    (Date.parse(`${day}T00:00:00Z`) - Date.parse(`${today}T00:00:00Z`)) / 86_400_000,
  );
}
