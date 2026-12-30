import { useMemo } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { fetchEntitiesById, getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { loadAttendanceBetween, loadBalances, loadChecklists, loadLeaveOverlapping } from './data';
import { calendarWindow } from './leaveCalendar';

/**
 * Reads behind the employee profile. Other modules' records (payslips,
 * reviews, goals, training, benefits) are read through the ERP API by entity
 * name and the employee filter their lists allow. Leave requests and
 * attendance cannot be filtered by employee on the server, so the company's
 * year (or month) is read once, cached, and cut down here.
 */

const ALL_LEAVE = ['pending', 'approved', 'rejected', 'cancelled'] as const;

export function useProfileEmployee(id: string) {
  return useReviewResource(`entity:Employee:hr-profile:${id}`, (signal) =>
    getEntity('Employee', id, signal),
  );
}

export function useProfileBalances(id: string, year: number) {
  return useReviewResource(`entity:LeaveBalance:hr-profile:${id}:${year}`, (signal) =>
    loadBalances(id, year, signal),
  );
}

/** The company's leave of a year (shared by every profile), and this employee's part. */
export function useProfileLeave(id: string, year: number) {
  const resource = useReviewResource(`entity:LeaveRequest:hr-year:${year}`, (signal) =>
    loadLeaveOverlapping(`${year}-01-01`, `${year}-12-31`, ALL_LEAVE, signal),
  );
  const rows = useMemo(
    () =>
      (resource.data?.rows ?? [])
        .filter((r) => r.employeeId === id)
        .sort((a, b) => b.start.localeCompare(a.start)),
    [resource.data, id],
  );
  return { ...resource, rows, truncated: resource.data?.truncated ?? false };
}

/** The company's attendance of a `YYYY-MM` month (shared with the time clock), and this employee's. */
export function useProfileAttendance(id: string, month: string) {
  const span = calendarWindow(`${month}-01`, 'month');
  const resource = useReviewResource(`entity:Attendance:hr-month:${month}`, (signal) =>
    loadAttendanceBetween(span.from, span.to, signal),
  );
  const rows = useMemo(
    () => (resource.data?.rows ?? []).filter((r) => r.employeeId === id),
    [resource.data, id],
  );
  return { ...resource, rows, days: span.days, truncated: resource.data?.truncated ?? false };
}

export function useProfileChecklist(id: string) {
  return useReviewResource(`entity:Task:hr-profile:${id}`, (signal) =>
    loadChecklists([id], signal),
  );
}

/** One employee's records of `entity`, newest first (`enabled` false skips the read). */
export function useEmployeeRecords(
  entity: string,
  id: string,
  fields: readonly string[],
  sort: string,
  enabled: boolean,
  size = 50,
) {
  return useReviewResource(
    enabled ? `entity:${entity}:hr-profile:${id}:${sort}:${size}` : null,
    (signal) => listEntities(entity, { filter: { employee_id: id }, fields, sort, size, signal }),
  );
}

/** Names of the records `ids` point to (`course_id` → course name), for cards. */
export function useNames(entity: string, ids: readonly string[], enabled: boolean) {
  const unique = useMemo(() => [...new Set(ids.filter(Boolean))].sort(), [ids]);
  return useErpResource(
    enabled && unique.length ? `entity:${entity}:hr-names:${unique.join(',')}` : null,
    async (signal) => {
      const rows: readonly ErpRecord[] = await fetchEntitiesById(entity, unique, signal);
      return new Map(
        rows.filter((r) => typeof r.id === 'string').map((r) => [r.id as string, r] as const),
      );
    },
  );
}
