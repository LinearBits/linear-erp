import { CalendarClockIcon } from 'lucide-react';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { scheduleReportPath, type SchedulableReport } from '@erp/kit/reportSchedules';
import { ButtonLink } from './ButtonLink';

/**
 * Opens a new email schedule for the report on screen. Nothing for somebody
 * who may not take reports out, or while the reports app is off.
 */
export function ScheduleReportLink({ report }: { readonly report: SchedulableReport }) {
  const can = useErpCan();
  const modules = useErpBootstrap().data?.enabledModules;
  const on = !modules || modules.size === 0 || modules.has('reports');
  if (!on || !can('reports:export')) return null;
  return (
    <ButtonLink
      to={scheduleReportPath(report)}
      variant="quiet"
      icon={<CalendarClockIcon className="size-3.5" />}
      title="Send this report by email on a schedule"
    >
      Email it
    </ButtonLink>
  );
}
