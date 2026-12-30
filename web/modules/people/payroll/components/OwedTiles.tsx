import type { Ref } from 'react';
import { CalendarClockIcon, SendIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { monthLabel } from '@erp/kit/format';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow } from '@erp/components/HubParts';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import {
  LIABILITY_OPTIONS,
  totalOutstanding,
  type LiabilityKey,
  type OpenBalances,
} from '../lib/liabilities';

/**
 * What payroll owes, one tile per liability (each with its Remit button for
 * someone who may pay), and the oldest month still owed.
 */
export function OwedTiles({
  owed,
  open,
  money,
  onRemit,
  busy,
  ref,
}: {
  /** Outstanding per liability; null while it loads. */
  readonly owed: Readonly<Record<LiabilityKey, number>> | null;
  readonly open: OpenBalances | null;
  readonly money: (value: number) => string;
  /** Opens the Remit sheet; absent without payment access. */
  readonly onRemit: ((liability: LiabilityKey) => void) | undefined;
  readonly busy: boolean;
  /** The row, so focus can land on the figures once a remittance removes its button. */
  readonly ref?: Ref<HTMLDListElement> | undefined;
}) {
  if (!owed) return <KpiStripSkeleton essential count={LIABILITY_OPTIONS.length + 1} />;
  const totalOwed = totalOutstanding(owed);
  return (
    <KpiRow ref={ref} label="Outstanding payroll liabilities" essential>
      {LIABILITY_OPTIONS.map(({ value, label }) => (
        <StatTile
          key={value}
          label={label}
          value={money(owed[value])}
          tone={owed[value] > 0 ? 'warn' : 'neutral'}
          hint={owed[value] > 0 ? 'Outstanding' : 'Nothing owed'}
          footer={
            onRemit && owed[value] > 0 ? (
              <Btn
                variant="ghost"
                className="self-start"
                icon={<SendIcon className="size-3.5" />}
                disabled={busy}
                data-print="hide"
                aria-label={`Remit ${label.toLowerCase()}`}
                onClick={() => onRemit(value)}
              >
                Remit
              </Btn>
            ) : undefined
          }
        />
      ))}
      <StatTile
        label="Owed since"
        value={
          open?.since ? monthLabel(open.since, 'long') : totalOwed > 0 && open ? 'Earlier' : '—'
        }
        hint={
          totalOwed <= 0
            ? 'Everything is remitted'
            : !open
              ? 'Waiting for approved runs'
              : open.unattributed > 0
                ? `${money(open.unattributed)} predates the runs read`
                : 'Oldest month not yet paid over'
        }
        tone={totalOwed > 0 ? 'warn' : 'good'}
        icon={CalendarClockIcon}
      />
    </KpiRow>
  );
}
