import { localDayStart } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import {
  callErpFunction,
  fetchEntitiesById,
  listEntities,
  type EntityListParams,
} from '@erp-platform/api/client';
import {
  CURRENT_EMPLOYMENT,
  DEPARTMENT_FIELDS,
  EMPLOYEE_FIELDS,
  LEAVE_FIELDS,
  ONBOARDING_LINK_TYPE,
  TASK_FIELDS,
  toChecklistItem,
  toDepartment,
  toLeave,
  toPerson,
  type ChecklistItem,
  type DepartmentRow,
  type LeaveRow,
  type Person,
} from './people';
import { toHoliday, type HolidayRow } from './leaveCalendar';
import { ATTENDANCE_FIELDS, toAttendance, type AttendanceRow } from './attendance';
import { toBalanceRow, type BalanceRow } from './selfService';
import { readReviewDetails, type ReviewDetails } from './leaveApprovals';

/** Reads for the HR screens. Lists go through `/filter` with explicit fields. */

const PAGE = 200;
/** The most employees an HR screen reads (five pages); larger staffs are flagged. */
const STAFF_CAP = 1000;

export interface Capped<T> {
  readonly rows: readonly T[];
  readonly total: number;
  readonly truncated: boolean;
}

async function listAll(
  entity: string,
  params: Omit<EntityListParams, 'page' | 'size'>,
  cap: number,
): Promise<Capped<ErpRecord>> {
  const result = await collectPages(
    (page, size) => listEntities(entity, { ...params, page, size }),
    { size: PAGE, maxPages: Math.ceil(cap / PAGE) },
  );
  return {
    rows: result.items.slice(0, cap),
    total: result.total,
    truncated: result.truncated || result.items.length > cap,
  };
}

function mapRows<T>(rows: readonly ErpRecord[], read: (r: ErpRecord) => T | null): T[] {
  return rows.map(read).filter((row): row is T => row !== null);
}

/** Everyone still on staff (active, on probation, or on leave), by name. */
export async function loadStaff(signal: AbortSignal): Promise<Capped<Person>> {
  const page = await listAll(
    'Employee',
    {
      sort: 'full_name',
      fields: EMPLOYEE_FIELDS,
      filter: { employment_status: { $in: [...CURRENT_EMPLOYMENT] } },
      signal,
    },
    STAFF_CAP,
  );
  return { ...page, rows: mapRows(page.rows, toPerson) };
}

export async function loadDepartments(signal: AbortSignal): Promise<DepartmentRow[]> {
  const page = await listAll(
    'Department',
    { sort: 'name', fields: DEPARTMENT_FIELDS, signal },
    STAFF_CAP,
  );
  if (page.truncated)
    throw new Error('Only part of the department list loaded. Refresh to try again.');
  return mapRows(page.rows, toDepartment);
}

export async function loadLeaveTypes(signal: AbortSignal): Promise<Map<string, string>> {
  const page = await listAll('LeaveType', { sort: 'name', fields: ['id', 'name'], signal }, PAGE);
  return new Map(
    page.rows
      .filter((r) => typeof r.id === 'string')
      .map((r) => [r.id as string, typeof r['name'] === 'string' ? r['name'] : 'Leave']),
  );
}

/** Leave in `status` that overlaps `from`–`to` (both days included). */
export async function loadLeaveOverlapping(
  from: string,
  to: string,
  statuses: readonly string[],
  signal: AbortSignal,
): Promise<Capped<LeaveRow>> {
  const page = await listAll(
    'LeaveRequest',
    {
      sort: 'start_date',
      fields: LEAVE_FIELDS,
      filter: {
        status: statuses.length === 1 ? statuses[0] : { $in: [...statuses] },
        start_date: { $lte: to },
        end_date: { $gte: from },
      },
      signal,
    },
    STAFF_CAP,
  );
  return { ...page, rows: mapRows(page.rows, toLeave) };
}

/** Requests waiting for a decision: the soonest few and how many there are. */
export async function loadPendingLeave(
  limit: number,
  signal: AbortSignal,
): Promise<{ rows: LeaveRow[]; total: number }> {
  const page = await listEntities('LeaveRequest', {
    size: limit,
    sort: 'start_date',
    fields: LEAVE_FIELDS,
    filter: { status: 'pending' },
    signal,
  });
  return { rows: mapRows(page.items, toLeave), total: page.total };
}

/** Names of the given employees, whatever their status (leave can outlive employment). */
export async function loadEmployeeNames(
  ids: readonly string[],
  signal: AbortSignal,
): Promise<Map<string, string>> {
  const names = new Map<string, string>();
  const unique = [...new Set(ids.filter(Boolean))];
  for (let i = 0; i < unique.length; i += 100) {
    const rows = await fetchEntitiesById('Employee', unique.slice(i, i + 100), signal);
    for (const row of rows) {
      const person = toPerson(row);
      if (person) names.set(person.id, person.name);
    }
  }
  return names;
}

/** Public holidays that can land in `from`–`to`: dated in it, or repeating every year. */
export async function loadHolidays(
  from: string,
  to: string,
  signal: AbortSignal,
): Promise<HolidayRow[]> {
  const fields = ['id', 'name', 'holiday_date', 'repeats_yearly'];
  const [dated, yearly] = await Promise.all([
    listEntities('CompanyHoliday', {
      size: PAGE,
      sort: 'holiday_date',
      fields,
      filter: { holiday_date: { $gte: from, $lte: to } },
      signal,
    }),
    listEntities('CompanyHoliday', {
      size: PAGE,
      sort: 'holiday_date',
      fields,
      filter: { repeats_yearly: true },
      signal,
    }),
  ]);
  return mapRows([...dated.items, ...yearly.items], toHoliday);
}

/** Onboarding checklist items of the given employees, oldest first. */
export async function loadChecklists(
  employeeIds: readonly string[],
  signal: AbortSignal,
): Promise<ChecklistItem[]> {
  const ids = [...new Set(employeeIds.filter(Boolean))];
  const items: ChecklistItem[] = [];
  for (let i = 0; i < ids.length; i += 100) {
    const batch = ids.slice(i, i + 100);
    const page = await listAll(
      'Task',
      {
        sort: 'created_at',
        fields: TASK_FIELDS,
        filter: {
          linked_entity_type: ONBOARDING_LINK_TYPE,
          linked_entity_id: batch.length === 1 ? batch[0] : { $in: batch },
        },
        signal,
      },
      STAFF_CAP * 4,
    );
    if (page.truncated)
      throw new Error('Only part of the onboarding checklist data loaded. Refresh to try again.');
    items.push(...mapRows(page.rows, toChecklistItem));
  }
  return items;
}

/** Attendance on `from`–`to` for everyone (Attendance filters by day, never by employee). */
export async function loadAttendanceBetween(
  from: string,
  to: string,
  signal: AbortSignal,
): Promise<Capped<AttendanceRow>> {
  const page = await listAll(
    'Attendance',
    {
      sort: 'work_date',
      fields: ATTENDANCE_FIELDS,
      filter: { work_date: { $gte: from, $lte: to } },
      signal,
    },
    STAFF_CAP * 3,
  );
  return { ...page, rows: mapRows(page.rows, toAttendance) };
}

/** One employee's leave balances of a year. */
export async function loadBalances(
  employeeId: string,
  year: number,
  signal: AbortSignal,
): Promise<BalanceRow[]> {
  const page = await listEntities('LeaveBalance', {
    size: PAGE,
    sort: '-year',
    fields: ['id', 'employee_id', 'leave_type_id', 'year', 'balance', 'used_days'],
    filter: { employee_id: employeeId, year },
    signal,
  });
  return mapRows(page.items, toBalanceRow);
}

/** Balances of many employees in the given years (approvals board), keyed `employee|type|year`. */
export async function loadBalancesOf(
  employeeIds: readonly string[],
  years: readonly number[],
  signal: AbortSignal,
): Promise<Map<string, BalanceRow>> {
  const out = new Map<string, BalanceRow>();
  const ids = [...new Set(employeeIds.filter(Boolean))];
  for (const year of new Set(years)) {
    for (let i = 0; i < ids.length; i += 100) {
      const batch = ids.slice(i, i + 100);
      const page = await listAll(
        'LeaveBalance',
        {
          sort: '-year',
          fields: ['id', 'employee_id', 'leave_type_id', 'year', 'balance', 'used_days'],
          filter: { employee_id: batch.length === 1 ? batch[0] : { $in: batch }, year },
          signal,
        },
        STAFF_CAP,
      );
      for (const record of page.rows) {
        const row = toBalanceRow(record);
        const employee = typeof record['employee_id'] === 'string' ? record['employee_id'] : '';
        if (row && employee) out.set(`${employee}|${row.typeId}|${year}`, row);
      }
    }
  }
  return out;
}

export interface LeaveWithReasons extends Capped<LeaveRow> {
  readonly reasons: ReadonlyMap<string, string>;
}

/** Leave in `statuses` (changed on or after `since`, when given), soonest start first, with each reason. */
export async function loadLeaveByStatus(
  statuses: readonly string[],
  since: string | null,
  signal: AbortSignal,
): Promise<LeaveWithReasons> {
  const sinceBoundary = since
    ? since.includes('T')
      ? since
      : localDayStart(since)
    : null;
  const page = await listAll(
    'LeaveRequest',
    {
      sort: since ? '-updated_at' : 'start_date',
      fields: [...LEAVE_FIELDS, 'reason', 'rejection_reason', 'updated_at'],
      filter: {
        status: statuses.length === 1 ? statuses[0] : { $in: [...statuses] },
        ...(sinceBoundary ? { updated_at: { $gte: sinceBoundary } } : {}),
      },
      signal,
    },
    STAFF_CAP,
  );
  const reasons = new Map<string, string>();
  for (const record of page.rows) {
    const note = record['rejection_reason'] || record['reason'];
    if (typeof record.id === 'string' && typeof note === 'string' && note.trim())
      reasons.set(record.id, note.trim());
  }
  return { ...page, rows: mapRows(page.rows, toLeave), reasons };
}

/** Who may decide each pending request and what it leaves of the balance (50 ids per call). */
export async function loadReviewDetails(
  ids: readonly string[],
  signal: AbortSignal,
): Promise<Map<string, ReviewDetails>> {
  const out = new Map<string, ReviewDetails>();
  for (let i = 0; i < ids.length; i += 50) {
    const payload = await callErpFunction<unknown>(
      'getLeaveReviewDetails',
      { ids: ids.slice(i, i + 50) },
      signal,
    );
    for (const [id, details] of readReviewDetails(payload)) out.set(id, details);
  }
  return out;
}
