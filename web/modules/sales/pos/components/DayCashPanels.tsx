import { ScaleIcon, WalletIcon } from 'lucide-react';
import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { ErpSection } from '@erp/components/PageKit';
import { BreakdownList } from '@erp/components/charts/StatParts';
import type { EndOfDaySummary } from '../lib/endOfDay';

/** The day's cash: takings by tender and the counted drawers against what they expected. */
export function DayCashPanels({
  summary,
  money,
  varianceTone,
  waiting,
  resetKeys,
}: {
  readonly summary: EndOfDaySummary;
  readonly money: (n: number) => string;
  readonly varianceTone: 'good' | 'bad' | 'warn';
  /** The day's tills are still loading. */
  readonly waiting: boolean;
  /** The day and register the panels show: a new pick retries a panel that failed. */
  readonly resetKeys: readonly unknown[];
}) {
  const tenders = [
    { key: 'cash', name: 'Cash', value: summary.tenders.cash },
    { key: 'card', name: 'Card', value: summary.tenders.card },
    { key: 'mobile', name: 'Mobile wallet', value: summary.tenders.mobile },
    {
      key: 'other',
      name: 'Other',
      detail: 'Bank transfers, cheques, on account, credit, gift cards and points',
      value: summary.tenders.other,
    },
  ];
  const largest = Math.max(...tenders.map((t) => t.value), 0);
  return (
    <>
      <ErpSection
        id="takings-by-tender"
        title="Takings by tender"
        icon={WalletIcon}
        padded
        resetKeys={resetKeys}
      >
        {waiting ? (
          <Skeleton className="h-24 w-full" ariaLabel="Loading takings by tender" />
        ) : (
          <BreakdownList
            label="Takings by tender"
            rows={tenders.map((t) => ({
              key: t.key,
              name: t.name,
              detail: t.detail,
              value: money(t.value),
              share: largest > 0 ? t.value / largest : 0,
            }))}
          />
        )}
      </ErpSection>
      <ErpSection
        id="counted-drawers"
        title="Counted drawers"
        icon={ScaleIcon}
        padded
        resetKeys={resetKeys}
      >
        {waiting ? (
          <Skeleton className="h-20 w-full" ariaLabel="Loading the drawer counts" />
        ) : (
          <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[1fr_auto] gap-x-4 gap-y-2')}>
            <dt className="text-ink3">Expected cash</dt>
            <dd className="erp-num m-0 text-ink">{money(summary.expected)}</dd>
            <dt className="text-ink3">Counted cash</dt>
            <dd className="erp-num m-0 text-ink">{money(summary.counted)}</dd>
            <dt className="font-semibold text-ink">Difference</dt>
            <dd
              className={cn(
                'erp-num m-0 font-semibold',
                varianceTone === 'good'
                  ? 'text-good'
                  : varianceTone === 'bad'
                    ? 'text-bad'
                    : 'text-warn',
              )}
            >
              {money(summary.variance)}
            </dd>
          </dl>
        )}
      </ErpSection>
    </>
  );
}
