import { isIsoDay, localDayStart } from '@erp/kit/days';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { formatTime } from '@erp/kit/format';
import { weekStart } from './rota';

/** How the week rota reads shift and schedule records, and which of them it shows. */

export type StatusView = 'live' | 'published' | 'draft' | 'all';

export const STATUS_VIEWS: readonly { readonly value: StatusView; readonly label: string }[] = [
  { value: 'live', label: 'Live' },
  { value: 'published', label: 'Published' },
  { value: 'draft', label: 'Drafts' },
  { value: 'all', label: 'All' },
];

export const STATUS_VIEW_IDS: readonly StatusView[] = STATUS_VIEWS.map((v) => v.value);

export const STATUS_FIELD: ErpEntityField = {
  key: 'status',
  label: 'Status',
  type: 'enum',
  options: [
    { value: 'draft', label: 'Draft', tone: 'warn' },
    { value: 'published', label: 'Published', tone: 'good' },
    { value: 'cancelled', label: 'Cancelled', tone: 'bad' },
  ],
};

export const EMPLOYEE_REF: readonly ErpEntityField[] = [
  { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee' },
  { key: 'schedule_id', label: 'Schedule', type: 'ref', refEntity: 'Schedule' },
];

export const SHIFT_FIELDS = [
  'id',
  'employee_id',
  'schedule_id',
  'shift_start',
  'shift_end',
  'role',
  'location',
  'status',
  'description',
] as const;

export const SCHEDULE_FIELDS = [
  'id',
  'name',
  'schedule_code',
  'start_date',
  'end_date',
  'status',
  'timezone',
  'published_at',
] as const;

export const SHIFT_SHEET: readonly ErpEntityField[] = [
  STATUS_FIELD,
  { key: 'shift_start', label: 'Starts', type: 'datetime' },
  { key: 'shift_end', label: 'Ends', type: 'datetime' },
  ...EMPLOYEE_REF,
  { key: 'role', label: 'Role', type: 'text' },
  { key: 'location', label: 'Location', type: 'text' },
  { key: 'description', label: 'Notes', type: 'longtext' },
];

export const SCHEDULE_SHEET: readonly ErpEntityField[] = [
  STATUS_FIELD,
  { key: 'start_date', label: 'From', type: 'date' },
  { key: 'end_date', label: 'To', type: 'date' },
  { key: 'timezone', label: 'Time zone', type: 'text' },
  { key: 'published_at', label: 'Published', type: 'datetime' },
];

/** The Sunday starting the week of a `?week=` day, or of today when it is missing or malformed. */
export function anchorFrom(param: string | null): Date {
  if (param && isIsoDay(param)) return weekStart(new Date(localDayStart(param)));
  return weekStart(new Date());
}

export function statusOf(record: ErpRecord): string {
  return String(record['status'] ?? '').toLowerCase();
}

/** Whether a shift belongs in the chosen status view ("live" leaves out cancelled shifts). */
export function inView(record: ErpRecord, view: StatusView): boolean {
  const status = statusOf(record);
  if (view === 'all') return true;
  if (view === 'live') return status !== 'cancelled';
  return status === view;
}

/** Shifts of one schedule (every schedule for `''`) that the status view shows. */
export function scopeShifts(
  shifts: readonly ErpRecord[],
  scheduleId: string,
  view: StatusView,
): ErpRecord[] {
  return shifts.filter(
    (shift) => (!scheduleId || shift['schedule_id'] === scheduleId) && inView(shift, view),
  );
}

/** A shift's local start–end times ("9:00 AM–5:00 PM"), its start alone without an end. */
export function shiftSpan(record: ErpRecord): string {
  const start = formatTime(record['shift_start']);
  if (!start) return '—';
  const end = formatTime(record['shift_end']);
  return end ? `${start}–${end}` : start;
}

export function scheduleName(record: ErpRecord | undefined): string {
  return typeof record?.['name'] === 'string' && record['name'].trim()
    ? record['name'].trim()
    : 'Schedule';
}
