import { BanknoteIcon, CheckCircle2Icon, HourglassIcon, TrophyIcon, Undo2Icon } from 'lucide-react';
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
  incomplete,
  busy,
  money,
  windowLabel,
  entriesPath,
}: {
  readonly totals: ReturnType<typeof payoutTotals>;
  readonly owed: Pick<ErpResource<{ readonly total: number }>, 'data' | 'error'>;
  readonly owedTotal: number;
  readonly incomplete: boolean;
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
        icon={TrophyIcon}
        tone="good"
      />
      <StatTile
        label="Waiting for approval"
        value={money(totals.pending)}
        hint={`${countOf(totals.counts.pending, 'entry', 'entries')} · ${windowLabel}`}
        icon={HourglassIcon}
        tone={totals.pending > 0 ? 'warn' : 'neutral'}
        to={`${entriesPath}?status=pending`}
      />
      <StatTile
        label="Approved, not paid"
        value={incomplete ? '—' : owed.data ? money(owedTotal) : owed.error ? '—' : '…'}
        hint={
          incomplete
            ? 'Incomplete history'
            : owed.data
              ? `${countOf(owed.data.total, 'entry', 'entries')} · any date`
              : owed.error
                ? 'Could not load'
                : undefined
        }
        icon={CheckCircle2Icon}
        to={`${entriesPath}?status=approved`}
      />
      <StatTile
        label="Paid out"
        value={money(totals.paid)}
        hint={windowLabel}
        icon={BanknoteIcon}
        to={`${entriesPath}?status=paid`}
      />
      <StatTile
        label="Clawed back"
        value={money(totals.clawedBack)}
        hint="Voids, returns and credit notes"
        icon={Undo2Icon}
        tone={totals.clawedBack > 0 ? 'bad' : 'neutral'}
      />
    </KpiStrip>
  );
}
