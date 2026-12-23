import { GitBranchIcon, HourglassIcon, TriangleAlertIcon } from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { KpiRow } from '@erp/components/HubParts';
import type { StartWindow } from '../../lib/leaveApprovals';

const counted = (value: number | undefined) => (value === undefined ? '…' : formatCount(value));

/**
 * The approvals board's headline figures. `waiting` undefined means the
 * pending read has not landed (skeleton tiles); the other figures show "…"
 * until theirs do.
 */
export function ApprovalTiles({
  waiting,
  windowCounts,
  short,
  chained,
  decided,
  decidedDays,
  busy,
}: {
  readonly waiting: number | undefined;
  readonly windowCounts: Readonly<Record<StartWindow, number>>;
  readonly short: number | undefined;
  readonly chained: number | undefined;
  readonly decided: number | undefined;
  readonly decidedDays: number;
  /** The figures are being read again. */
  readonly busy: boolean;
}) {
  if (waiting === undefined) return <KpiStripSkeleton count={5} />;
  return (
    <KpiRow label="Leave to decide" busy={busy}>
      <StatTile
        label="Waiting"
        value={formatCount(waiting)}
        icon={HourglassIcon}
        tone={waiting > 0 ? 'warn' : 'neutral'}
        to={`${erpModulePath('hr', 'leave-requests')}?status=pending`}
      />
      <StatTile
        label="Starting within a week"
        value={formatCount(windowCounts.started + windowCounts.week)}
        hint={
          windowCounts.started ? `${formatCount(windowCounts.started)} already started` : undefined
        }
        tone={windowCounts.started > 0 ? 'bad' : 'neutral'}
      />
      <StatTile
        label="Would overdraw"
        value={counted(short)}
        icon={TriangleAlertIcon}
        hint="More days than are available"
        tone={short ? 'bad' : 'neutral'}
      />
      <StatTile
        label="On approval chains"
        value={counted(chained)}
        icon={GitBranchIcon}
        hint="Decided through their approval request"
      />
      <StatTile
        label={`Decided in ${decidedDays} days`}
        value={counted(decided)}
        to={`${erpModulePath('hr', 'leave-requests')}?status=approved`}
      />
    </KpiRow>
  );
}
