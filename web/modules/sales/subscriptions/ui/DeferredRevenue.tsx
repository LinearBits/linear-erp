import { CalendarRange } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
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
 * into revenue. Nothing when no plan spreads its revenue, when the read
 * fails (finance off), or when `enabled` is false (no right to read invoices).
 */
export function DeferredRevenue({ enabled }: { readonly enabled: boolean }) {
  const schedule = useErpResource(enabled ? 'finance:revenue-schedule:company' : null, (signal) =>
    loadRevenueSchedule(signal),
  );
  const data = schedule.data;
  if (!enabled || !hasDeferredRevenue(data)) return null;
  const months = upcomingRecognition(data.lines);
  const largest = Math.max(0, ...months.map((m) => Math.abs(m.amount)));
  return (
    <ErpSection
      title="Deferred revenue"
      icon={CalendarRange}
      padded
      actions={
        <span className={cn(chromeText.xs, 'erp-num text-ink3')}>
          {`${formatMoney(data.recognized, data.currency)} recognised`}
        </span>
      }
    >
      <p className={cn(chromeText.sm, 'mb-2 text-ink2')}>
        {`${formatMoney(data.deferred, data.currency)} billed ahead of the service, moved into revenue at each month end.`}
      </p>
      {months.length > 0 && (
        <BreakdownList
          label="Revenue to recognise by month end"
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
