import {
  AlertTriangleIcon,
  CalendarClockIcon,
  FileTextIcon,
  HandCoinsIcon,
  UsersIcon,
  WalletIcon,
} from 'lucide-react';
import { dayMediumLabel } from '@erp/kit/days';
import { formatCount } from '@erp/kit/format';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { KpiRow } from '@erp/components/HubParts';
import { StatTile } from '@erp/components/charts/StatParts';
import type { OpenItemsSummary } from '../lib/aging';
import { financePath } from '../lib/links';
import type { SideCopy } from './openItemsCopy';

export function OpenItemsKpis({
  copy,
  summary,
  asOf,
  money,
  loading,
  busy,
}: {
  readonly copy: SideCopy;
  readonly summary: OpenItemsSummary;
  readonly asOf: string;
  readonly money: (value: number) => string;
  readonly loading: boolean;
  readonly busy: boolean;
}) {
  if (loading) return <KpiStripSkeleton count={6} />;
  return (
    <KpiRow label={`${copy.title} summary`} busy={busy}>
      <StatTile
        icon={WalletIcon}
        label="Outstanding"
        value={money(summary.outstanding)}
        hint={`As of ${dayMediumLabel(asOf)}`}
      />
      <StatTile icon={UsersIcon} label={copy.parties} value={formatCount(summary.parties)} />
      <StatTile icon={FileTextIcon} label={copy.documents} value={formatCount(summary.documents)} />
      <StatTile
        icon={AlertTriangleIcon}
        label="Overdue"
        value={money(summary.overdueAmount)}
        hint={`${formatCount(summary.overdueCount)} past due`}
        tone={summary.overdueCount > 0 ? 'bad' : 'neutral'}
        to={financePath(copy.agingPath)}
      />
      <StatTile
        icon={CalendarClockIcon}
        label="Due in 7 days"
        value={money(summary.dueSoonAmount)}
        tone={summary.dueSoonAmount > 0 ? 'warn' : 'neutral'}
      />
      <StatTile
        icon={HandCoinsIcon}
        label="Unapplied credits"
        value={money(summary.credits)}
        hint="Credit notes and payments on account"
      />
    </KpiRow>
  );
}
