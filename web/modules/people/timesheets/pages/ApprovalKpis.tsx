import { ClockIcon, GitBranchIcon, HourglassIcon, InboxIcon } from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { KpiRow } from '@erp/components/HubParts';
import { hoursLabel } from '../lib/format';

interface ApprovalFigures {
  readonly waiting: number;
  readonly weeks: number;
  /** One week is picked, so the hours tile reads "this week". */
  readonly weekChosen: boolean;
  /** Null when the hours could not load. */
  readonly hoursShown: number | null;
  readonly shown: number;
  readonly waitDays: number | null;
  /** Undefined while the approval chains are checked; null when that check failed. */
  readonly onChains: number | null | undefined;
}

/** The approval queue's summary tiles; a skeleton row until the queue has loaded. */
export function ApprovalKpis({
  figures,
  busy,
}: {
  readonly figures: ApprovalFigures | null;
  /** The queue is being read again. */
  readonly busy: boolean;
}) {
  if (!figures) return <KpiStripSkeleton count={4} />;
  const { waiting, weeks, weekChosen, hoursShown, shown, waitDays, onChains } = figures;
  return (
    <KpiRow label="Approval queue" busy={busy}>
      <StatTile
        label="Awaiting approval"
        value={formatCount(waiting)}
        hint={countOf(weeks, 'week')}
        tone={waiting > 0 ? 'warn' : 'neutral'}
        icon={InboxIcon}
        to={`${erpModulePath('timesheets', 'timesheets')}?status=submitted`}
      />
      <StatTile
        label={weekChosen ? 'Hours this week' : 'Hours waiting'}
        value={hoursShown === null ? '—' : hoursLabel(hoursShown)}
        hint={`${countOf(shown, 'timesheet')} shown`}
        icon={ClockIcon}
      />
      <StatTile
        label="Oldest waiting"
        value={waitDays === null ? '—' : countOf(waitDays, 'day')}
        hint="Since it was submitted"
        tone={waitDays !== null && waitDays > 7 ? 'bad' : 'neutral'}
        icon={HourglassIcon}
      />
      <StatTile
        label="On approval chains"
        value={onChains === undefined ? '…' : onChains === null ? '—' : formatCount(onChains)}
        hint="Decided by the chain’s approvers"
        icon={GitBranchIcon}
      />
    </KpiRow>
  );
}
