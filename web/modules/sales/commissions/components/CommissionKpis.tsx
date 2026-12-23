import { Banknote, CheckCircle2, Hourglass, Trophy, Undo2 } from 'lucide-react';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { countOf } from '@erp/kit/format';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip } from '@erp/components/CommerceBlocks';
import type { payoutTotals } from '../lib/leaderboard';

/** Net earned, waiting for approval, approved but unpaid, paid out and clawed back. */
export function CommissionKpis({
  totals,
  owed,
  owedTotal,
  busy,
  money,
  windowLabel,
  entriesPath,
}: {
  readonly totals: ReturnType<typeof payoutTotals>;
  readonly owed: Pick<ErpResource<{ readonly total: number }>, 'data' | 'error'>;
  readonly owedTotal: number;
  readonly busy: boolean;
  readonly money: (value: number) => string;
  readonly windowLabel: string;
  readonly entriesPath: string;
}) {
  return (
    <KpiStrip label="Commission figures" busy={busy}>
      <StatTile
        label="Net earned"
        value={money(totals.net)}
        hint={windowLabel}
        icon={Trophy}
        tone="good"
      />
      <StatTile
        label="Waiting for approval"
        value={money(totals.pending)}
        hint={`${countOf(totals.counts.pending, 'entry', 'entries')} · ${windowLabel}`}
        icon={Hourglass}
        tone={totals.pending > 0 ? 'warn' : 'neutral'}
        to={`${entriesPath}?status=pending`}
      />
      <StatTile
        label="Approved, not paid"
        value={owed.data ? money(owedTotal) : owed.error ? '—' : '…'}
        hint={
          owed.data
            ? `${countOf(owed.data.total, 'entry', 'entries')} · any date`
            : owed.error
              ? 'Could not load'
              : undefined
        }
        icon={CheckCircle2}
        to={`${entriesPath}?status=approved`}
      />
      <StatTile
        label="Paid out"
        value={money(totals.paid)}
        hint={windowLabel}
        icon={Banknote}
        to={`${entriesPath}?status=paid`}
      />
      <StatTile
        label="Clawed back"
        value={money(totals.clawedBack)}
        hint="Voids, returns and credit notes"
        icon={Undo2}
        tone={totals.clawedBack > 0 ? 'bad' : 'neutral'}
      />
    </KpiStrip>
  );
}
