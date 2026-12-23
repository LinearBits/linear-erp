import { useMemo } from 'react';
import { ArrowLeftRightIcon, HistoryIcon, SparklesIcon, TrendingUpIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import type { TrendPoint } from '@erp/kit/trendChart';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { TrendChart } from '@erp/components/charts/TrendChart';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { Timestamp } from '@erp/components/Timestamp';
import { CUSTOMER_REF } from '../lib/customerLinks';
import { isVoided, recentEntries, type LedgerSummary, type SourceTotals } from '../lib/loyaltyHub';
import { ledgerEntryType } from '../lib/loyaltyOptions';
import type { ReadState } from '../lib/readState';

const RECENT = 8;
const SOURCES = 8;

const signed = (value: number) =>
  `${value > 0 ? '+' : value < 0 ? '−' : ''}${formatCount(Math.abs(value))}`;

function WindowLabel({ children }: { readonly children: string }) {
  return <span className={cn(chromeText.xs, 'text-ink3')}>{children}</span>;
}

/**
 * The ledger read failed: an alert with the retry in the trend panel, a quiet
 * status without one in the panels below it.
 */
function LedgerFailed({
  state,
  quiet = false,
}: {
  readonly state: ReadState;
  readonly quiet?: boolean;
}) {
  if (!state.error) return null;
  return (
    <LoadFailed
      title="Could not load the points ledger."
      error={state.error}
      onRetry={quiet ? undefined : state.onRetry}
      bare
      quiet={quiet}
    />
  );
}

/** Points customers earned each day of the window. */
export function PointsTrendPanel({
  trend,
  summary,
  state,
  windowLabel,
  note,
}: {
  readonly trend: readonly TrendPoint[];
  readonly summary: LedgerSummary | null;
  readonly state: ReadState;
  readonly windowLabel: string;
  /** Shown when the ledger read stopped at its cap. */
  readonly note?: string | undefined;
}) {
  return (
    <ErpSection
      title="Points awarded per day"
      icon={TrendingUpIcon}
      padded
      landmark
      resetKeys={[windowLabel]}
      actions={<WindowLabel>{windowLabel}</WindowLabel>}
    >
      {state.error ? (
        <LedgerFailed state={state} />
      ) : state.loading ? (
        <Skeleton className="h-48 w-full" />
      ) : summary && summary.awarded > 0 ? (
        <TrendChart
          points={trend}
          title={`Points awarded per day, ${windowLabel}`}
          description={`Points customers earned each day, ${formatCount(summary.awarded)} in all.`}
          valueLabel="Points"
          formatValue={(v) => countOf(v, 'pt', 'pts')}
          formatAxis={(v) => formatCount(v)}
        />
      ) : (
        <EmptyState
          className="py-8"
          icon={<SparklesIcon />}
          title="No points awarded in this window"
          hint="Sales to enrolled customers earn points at checkout. Try a longer window."
        />
      )}
      {note && <p className={cn(chromeText.xs, 'mt-2 text-ink3')}>{note}</p>}
    </ErpSection>
  );
}

/** Points earned and spent per ledger source, largest movement first. */
export function SourcesPanel({
  sources,
  state,
  windowLabel,
}: {
  readonly sources: readonly SourceTotals[];
  readonly state: ReadState;
  readonly windowLabel: string;
}) {
  const shown = sources.slice(0, SOURCES);
  const top = Math.max(1, ...shown.map((s) => s.earned + s.spent));
  return (
    <ErpSection
      title="Earned and spent by source"
      icon={ArrowLeftRightIcon}
      count={state.loading || state.error ? undefined : sources.length}
      padded
      resetKeys={[windowLabel]}
      actions={<WindowLabel>{windowLabel}</WindowLabel>}
    >
      {state.error ? (
        <LedgerFailed state={state} quiet />
      ) : state.loading ? (
        <Skeleton className="h-24 w-full" />
      ) : shown.length === 0 ? (
        <EmptyState
          className="py-4"
          title="No points moved in this window"
          hint="Each sale, return, and adjustment shows here by its source."
        />
      ) : (
        <ErpStack as="ul" tight aria-label="Points by source">
          {shown.map((row) => (
            <li key={row.source} className="flex flex-col gap-1">
              <span className="flex items-baseline gap-2">
                <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink capitalize')}>
                  {row.source.replace(/_/g, ' ')}
                </span>
                <span className={cn(chromeText.xs, 'erp-num min-w-14 text-good')}>
                  <span className="sr-only">Earned </span>
                  {`+${formatCount(row.earned)}`}
                </span>
                <span className={cn(chromeText.xs, 'erp-num min-w-14 text-ink2')}>
                  <span className="sr-only">Spent </span>
                  {`−${formatCount(row.spent)}`}
                </span>
              </span>
              <span
                aria-hidden="true"
                className="flex h-1.5 overflow-hidden rounded-full bg-panel2"
              >
                <span
                  className="h-full bg-[var(--eh)]"
                  style={{ width: `${(row.earned / top) * 100}%` }}
                />
                <span
                  className="h-full bg-[var(--eh-soft-2,var(--eh-soft))]"
                  style={{ width: `${(row.spent / top) * 100}%` }}
                />
              </span>
            </li>
          ))}
        </ErpStack>
      )}
    </ErpSection>
  );
}

/**
 * The newest ledger entries in the window, with whose points moved. A voided
 * sale is its own VOID row; the switch hides those. Points taken back by hand
 * are VOID rows too, but they are adjustments, so they always show.
 */
export function ActivityPanel({
  rows,
  state,
  windowLabel,
}: {
  readonly rows: readonly ErpRecord[];
  readonly state: ReadState;
  /** The window the entries come from; picking another retries a failed panel. */
  readonly windowLabel: string;
}) {
  const [showVoided, setShowVoided] = useScreenPref<boolean>('activity:voided', true);
  const recent = useMemo(() => recentEntries(rows, RECENT, showVoided), [rows, showVoided]);
  const hiddenVoided = useMemo(
    () => !showVoided && recent.length === 0 && rows.some(isVoided),
    [showVoided, recent, rows],
  );
  const names = useRefLabels(CUSTOMER_REF, recent);
  return (
    <ErpSection
      title="Latest points activity"
      icon={HistoryIcon}
      landmark
      padded
      resetKeys={[windowLabel, showVoided]}
      actions={
        <>
          <ErpSwitch label="Show voided sales" checked={showVoided} onChange={setShowVoided} />
          <SeeAll to={erpModulePath('loyalty', 'ledger')}>Full ledger</SeeAll>
        </>
      }
    >
      {state.error ? (
        <LedgerFailed state={state} quiet />
      ) : state.loading ? (
        <Skeleton className="h-24" />
      ) : hiddenVoided ? (
        <EmptyState
          className="py-4"
          title="Only voided sales in this window"
          hint="Every entry here undoes a voided sale, and those are hidden."
          action={<Btn onClick={() => setShowVoided(true)}>Show voided sales</Btn>}
        />
      ) : recent.length === 0 ? (
        <EmptyState
          className="py-4"
          title="No points moved in this window"
          hint="Earning at checkout, redeeming, and adjustments show here as they happen."
        />
      ) : (
        <ErpGrid as="ul" min="20rem" label="Latest ledger entries">
          {recent.map((row) => {
            const value = Number(row['points']) || 0;
            return (
              <li
                key={String(row.id)}
                className="flex items-center gap-2 rounded-[calc(var(--radius)-2px)] py-1"
              >
                <StatusChip option={ledgerEntryType(row)} />
                <span className="min-w-0 flex-1">
                  <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                    {names.get(String(row['customer_id'] ?? '')) ?? 'Customer'}
                  </span>
                  <Timestamp
                    value={row['created_at']}
                    show="relative"
                    className={cn(chromeText.xs, 'block truncate text-ink3')}
                  />
                </span>
                <span
                  className={cn(
                    chromeText.sm,
                    'erp-num shrink-0 font-medium',
                    value >= 0 ? 'text-good' : 'text-ink2',
                  )}
                >
                  {signed(value)}
                </span>
              </li>
            );
          })}
        </ErpGrid>
      )}
    </ErpSection>
  );
}
