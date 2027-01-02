import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { CalendarX2Icon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { hoursText } from '../lib/attendance';
import { nextStep, readDaysNotOnTimesheet, type DayNotOnTimesheet } from '../lib/notOnTimesheet';
import { profileLink, recordLink } from '../lib/links';

const LINK = cn(focusRing, 'text-ink hover:text-[var(--eh-ink)] hover:underline');
const rowKey = (row: DayNotOnTimesheet) => `${row.employeeId}:${row.day}`;

/**
 * Days whose clock times changed after their timesheet was sent or approved.
 * Pay goes by the timesheet, so each says what to do next. Shown only when
 * there are any.
 */
export function NotOnTimesheet({ from, to }: { readonly from: string; readonly to: string }) {
  const can = useErpCan();
  const mayRead = can('timesheets:view') || can('payroll_runs:view');
  const days = useErpResource(
    mayRead ? `entity:Attendance:not-on-timesheet:${from}:${to}` : null,
    async (signal) =>
      readDaysNotOnTimesheet(
        await callErpFunction<unknown>('getAttendanceNotOnTimesheet', { from, to }, signal),
      ),
  );
  const columns = useMemo<readonly DataTableColumn<DayNotOnTimesheet>[]>(
    () => [
      {
        key: 'day',
        header: 'Day',
        render: (r) => (
          <Link className={LINK} to={recordLink('attendance', r.attendanceId)}>
            {dayMediumLabel(r.day)}
          </Link>
        ),
      },
      {
        key: 'employee',
        header: 'Employee',
        render: (r) => (
          <Link className={LINK} to={profileLink(r.employeeId)}>
            {r.employeeName}
          </Link>
        ),
      },
      {
        key: 'worked',
        header: 'Clocked',
        align: 'right',
        render: (r) => hoursText(r.attendanceHours),
      },
      {
        key: 'paid',
        header: 'On the timesheet',
        align: 'right',
        render: (r) => hoursText(r.paidHours),
      },
      {
        key: 'next',
        header: 'What to do',
        render: (r) => {
          const step = nextStep(r, can);
          if (!step) return <span className="text-ink3">{r.paid ? 'Already paid' : 'Locked'}</span>;
          return (
            <span className="flex flex-wrap items-baseline gap-x-2">
              <Link className={LINK} to={step.to}>
                {step.label}
              </Link>
              <span className={cn(chromeText.xs, 'text-ink3')}>{step.hint}</span>
            </span>
          );
        },
      },
    ],
    [can],
  );
  if (days.error && !days.data)
    return (
      <LoadFailed
        quiet
        title="Could not check the timesheets."
        error={days.error}
        onRetry={days.reload}
      />
    );
  if (!days.data?.length) return null;
  return (
    <ErpSection
      title="Hours the timesheet does not have"
      icon={CalendarX2Icon}
      landmark
      count={days.data.length}
      description="These clock times changed after the timesheet was sent or approved. Pay goes by the timesheet until you fix it."
    >
      <DataTable
        label="Hours the timesheet does not have"
        columns={columns}
        rows={days.data}
        rowKey={rowKey}
        empty={{ title: 'Every timesheet has its hours' }}
      />
    </ErpSection>
  );
}
