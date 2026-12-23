import { BanknoteIcon, CalendarClockIcon, GraduationCapIcon, StarIcon } from 'lucide-react';
import { dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { countOf, formatCount, formatDate, formatMoney } from '@erp/kit/format';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow } from '@erp/components/HubParts';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { trainingAlerts } from '../../lib/selfService';
import { timeText } from '../format';
import { useMyReads } from './loaders';

/** The headline tiles: each shares its panel's read. */
export function MyNumbers() {
  const on = useBackendModuleOn();
  const fallback = useErpCurrency();
  const { year, leave, shifts, payslips, reviews, training } = useMyReads();
  const today = localIsoDay();
  const off = (leave.data?.requests ?? [])
    .filter((r) => r.status === 'approved' && r.end >= today)
    .sort((a, b) => a.start.localeCompare(b.start))[0];
  const undecided = (leave.data?.requests ?? []).filter((r) => r.status === 'pending').length;
  const next = (shifts.data ?? []).find((s) => Date.parse(s.start) >= Date.now());
  const last = payslips.data?.payslips[0];
  const toRead = (reviews.data ?? []).filter((r) => r.status === 'approved').length;
  const alerts = training.data
    ? trainingAlerts(training.data.enrollments, training.data.today || localIsoDay())
    : null;
  const busy = [leave, shifts, payslips, reviews, training].some((read) => read.loading);
  return (
    <KpiRow label="Your numbers" busy={busy}>
      <StatTile
        label="Next time off"
        value={leave.data ? (off ? dayRangeLabel(off.start, off.end) : 'None') : '…'}
        hint={
          undecided
            ? `${countOf(undecided, 'request')} waiting for a decision`
            : off
              ? off.typeName
              : leave.data && 'Nothing booked'
        }
      />
      {on('scheduling') && (
        <StatTile
          label="Next shift"
          value={
            next
              ? formatDate(next.start, { year: false, weekday: 'short' })
              : shifts.data
                ? 'None'
                : '…'
          }
          hint={next ? `${timeText(next.start)}–${timeText(next.end)}` : 'Next two weeks'}
          icon={CalendarClockIcon}
        />
      )}
      {on('payroll') && (
        <StatTile
          label="Last net pay"
          value={
            last
              ? formatMoney(last.totals.net, last.currency || fallback)
              : payslips.data
                ? '—'
                : '…'
          }
          hint={last ? dayRangeLabel(last.start, last.end) : `No payslips in ${year}`}
          icon={BanknoteIcon}
        />
      )}
      {on('performance') && (
        <StatTile
          label="Reviews to read"
          value={reviews.data ? formatCount(toRead) : '…'}
          hint="Approved, waiting for you"
          tone={toRead ? 'warn' : 'neutral'}
          icon={StarIcon}
        />
      )}
      {on('training') && (
        <StatTile
          label="Training due"
          value={alerts ? formatCount(alerts.overdue) : '…'}
          hint={
            alerts?.expiring ? `${formatCount(alerts.expiring)} expiring soon` : 'Overdue courses'
          }
          tone={alerts?.overdue ? 'bad' : 'neutral'}
          icon={GraduationCapIcon}
        />
      )}
    </KpiRow>
  );
}
