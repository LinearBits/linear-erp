import { CalendarRangeIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { useReviewResource } from '@erp/components/useReviewResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { BreakdownList } from '@erp/components/charts/StatParts';
import { ErpSection } from '@erp/components/PageKit';
import {
  hasDeferredRevenue,
  loadRevenueSchedule,
  upcomingRecognition,
} from '../lib/revenueSchedule';

/**
 * Revenue of plans that spread it over the billing period: what is
 * recognised, what is still deferred, and the next month ends that move it
 * into revenue. The section stays hidden without invoice access or when finance is off.
 */
export function DeferredRevenue({ enabled }: { readonly enabled: boolean }) {
  const schedule = useReviewResource(
    enabled ? 'finance:revenue-schedule:company' : null,
    (signal) => loadRevenueSchedule(signal),
  );
  const data = schedule.data;
  if (!enabled) return null;
  if (!hasDeferredRevenue(data)) {
    if (!schedule.error || (schedule.errorStatus ?? 0) < 500) return null;
    return (
      <LoadFailed quiet what="deferred revenue" error={schedule.error} onRetry={schedule.reload} />
    );
  }
  const months = upcomingRecognition(data.lines, 6, currencyMinorUnits(data.currency));
  const largest = Math.max(0, ...months.map((m) => Math.abs(m.amount)));
  return (
    <ErpSection
      title="Deferred revenue"
      icon={CalendarRangeIcon}
      padded
      actions={
        <span className={cn(chromeText.xs, 'erp-num text-ink3')}>
          {`${formatMoney(data.recognized, data.currency)} recognized`}
        </span>
      }
    >
      {schedule.error && (
        <LoadFailed
          quiet
          what="the latest deferred revenue"
          error={schedule.error}
          onRetry={schedule.reload}
        />
      )}
      <p className={cn(chromeText.sm, 'mb-2 text-ink2')}>
        {`${formatMoney(data.deferred, data.currency)} billed ahead of the service, moved into revenue at each month end.`}
      </p>
      {months.length > 0 && (
        <BreakdownList
          label="Revenue to recognize by month end"
          rows={months.map((m) => ({
            key: m.day,
            name: dayMediumLabel(m.day),
            value: formatMoney(m.amount, data.currency),
            share: largest > 0 ? Math.abs(m.amount) / largest : 0,
          }))}
        />
      )}
    </ErpSection>
  );
}
