import type { Ref } from 'react';
import { CheckSquareIcon, Clock3Icon, SirenIcon } from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatDate } from '@erp/kit/format';
import { KpiRow } from '@erp/components/HubParts';
import { Timestamp } from '@erp/components/Timestamp';
import { StatTile } from '@erp/components/charts/StatParts';
import type { InboxSummary } from '../lib/approvalInbox';

/**
 * The inbox's headline figures: what waits, what is overdue or escalated, and
 * the oldest. `ref` reaches the focusable row.
 */
export function InboxKpis({
  total,
  summary,
  ref,
}: {
  readonly total: number;
  readonly summary: InboxSummary;
  readonly ref?: Ref<HTMLDListElement> | undefined;
}) {
  const asked = formatDate(summary.oldest);
  return (
    <KpiRow ref={ref} label="Approvals at a glance">
      <StatTile
        label="Waiting"
        value={formatCount(total)}
        icon={CheckSquareIcon}
        hint={`${formatCount(summary.chained)} through a chain`}
        to={erpModulePath('operations', 'inbox')}
      />
      <StatTile
        label="Overdue"
        value={formatCount(summary.overdue)}
        icon={Clock3Icon}
        tone={summary.overdue > 0 ? 'bad' : 'good'}
        hint="Past their stage’s time limit"
      />
      <StatTile
        label="Escalated"
        value={formatCount(summary.escalated)}
        icon={SirenIcon}
        tone={summary.escalated > 0 ? 'warn' : 'neutral'}
        hint="Now also open to the escalation"
      />
      <StatTile
        label="Oldest waiting"
        value={asked ? <Timestamp value={summary.oldest} show="age" /> : '—'}
        hint={asked ? `Asked ${asked}` : 'Nothing waiting'}
      />
    </KpiRow>
  );
}
