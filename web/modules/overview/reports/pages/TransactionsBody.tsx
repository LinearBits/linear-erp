import { Link } from 'react-router-dom';
import {
  ArrowDownLeftIcon,
  ArrowUpRightIcon,
  BookOpenTextIcon,
  ListOrderedIcon,
  ScaleIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayLongLabel, dayRangeLabel } from '@erp/kit/days';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { shareOfMax } from '@erp/kit/salesAnalytics';
import { KpiRow } from '@erp/components/HubParts';
import { ErpColumns, ErpGrid, ErpSection } from '@erp/components/PageKit';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { TrendChart } from '@erp/components/charts/TrendChart';
import type { ParamPatch } from '../lib/params';
import type { ReportWindow } from '../lib/salesReport';
import {
  accountLedgerLink,
  accountText,
  type AccountName,
  type LedgerLine,
  type TransactionsView,
} from '../lib/transactions';
import { EmptyPanel, Notice, ShareBar } from '../components/ReportParts';
import { LedgerLines, type LedgerFilter } from './LedgerLines';

const BUSIEST = 8;
/** The daily trend beside what posted it, two parts to one. */
export const LEDGER_COLUMNS = '2fr 1fr';

/** The transactions report once read: totals, the daily trend, what posted, the busiest accounts, the lines. */
export function TransactionsBody({
  view,
  names,
  currency,
  reportWindow,
  filter,
  matches,
  setFilter,
  setQuery,
}: {
  readonly view: TransactionsView;
  readonly names: ReadonlyMap<string, AccountName>;
  readonly currency: string | undefined;
  readonly reportWindow: ReportWindow;
  readonly filter: LedgerFilter;
  readonly matches: readonly LedgerLine[];
  readonly setFilter: (patch: ParamPatch) => void;
  readonly setQuery: (query: string) => void;
}) {
  const money = (value: number) => formatMoney(value, currency);

  if (view.lines.length === 0) {
    return (
      <EmptyPanel
        icon={<BookOpenTextIcon />}
        title="Nothing posted in this range"
        hint="Ledger lines appear when journals are posted: sales, bills, payroll and manual journals. Pick a longer range."
        action={
          <Link
            to={erpModulePath('finance', 'journals')}
            className={cn(chromeText.sm, focusRing, 'font-medium text-[var(--eh-ink)] underline')}
          >
            Go to journals
          </Link>
        }
      />
    );
  }

  const balanced = !view.incomplete && view.difference === 0 && view.differences.size === 0;
  const accounts = view.byAccount.slice(0, BUSIEST);
  const movement = accounts.map((a) => a.debit + a.credit);
  const typeDebits = view.byType.map((t) => t.debit);
  const types = view.byType.slice(0, BUSIEST);
  const days = view.daily.length;
  const reset = [view.from, view.to];

  return (
    <>
      <KpiRow label="Ledger totals">
        <StatTile
          label="Ledger lines"
          icon={ListOrderedIcon}
          value={formatCount(view.lines.length)}
          hint={countOf(view.journals, 'journal')}
          spark={days > 1 ? view.daily.map((p) => p.count) : undefined}
        />
        <StatTile
          label="Debits"
          icon={ArrowUpRightIcon}
          value={money(view.debit)}
          hint="Posted in the range"
          spark={days > 1 ? view.daily.map((p) => p.value) : undefined}
        />
        <StatTile
          label="Credits"
          icon={ArrowDownLeftIcon}
          value={money(view.credit)}
          hint="Posted in the range"
        />
        <StatTile
          label="Balance check"
          icon={ScaleIcon}
          value={
            view.incomplete ? 'Partial' : balanced ? 'Balanced' : money(Math.abs(view.difference))
          }
          hint={
            balanced
              ? 'Debits equal credits'
              : view.incomplete
                ? 'Not every line was read'
                : view.differences.size > 0
                  ? countOf(
                      view.differences.size,
                      'journal with a difference',
                      'journals with differences',
                    )
                  : `${view.difference > 0 ? 'Debits' : 'Credits'} ahead`
          }
          tone={balanced ? 'good' : 'warn'}
        />
      </KpiRow>

      {view.incomplete && (
        <Notice tone="warn">
          The ledger has more lines in this range than one report reads, so the totals cover the
          first {formatCount(view.lines.length)}. Pick a shorter range to see them all.
        </Notice>
      )}

      <ErpColumns template={LEDGER_COLUMNS}>
        <ErpSection title="Debits per day" className="min-w-0" landmark padded resetKeys={reset}>
          {days > 1 ? (
            <TrendChart
              points={view.daily}
              title={`Debits posted per day, ${dayRangeLabel(view.from, view.to)}`}
              description={`Debits posted each day, totalling ${money(view.debit)} over ${days} days.`}
              valueLabel="Debits"
              formatValue={money}
              formatAxis={(value) => formatMoney(value, currency, true)}
            />
          ) : (
            <p className={cn(chromeText.sm, 'py-6 text-ink3')}>
              {countOf(view.lines.length, 'line')} on {dayLongLabel(view.from)}. Pick a longer range
              to see a trend.
            </p>
          )}
        </ErpSection>
        <ErpSection
          title="Posted by"
          description={
            view.byType.length > types.length
              ? `The ${formatCount(types.length)} largest of ${formatCount(view.byType.length)}`
              : undefined
          }
          count={types.length}
          className="min-w-0"
          padded
          resetKeys={reset}
        >
          <BreakdownList
            label="Debits by what posted them"
            rows={types.map((t) => ({
              key: t.type || '-',
              name: t.label,
              value: money(t.debit),
              detail: countOf(t.lines, 'line'),
              share: shareOfMax(t.debit, typeDebits),
            }))}
          />
        </ErpSection>
      </ErpColumns>

      <ErpSection
        title="Busiest accounts"
        description="By debits and credits moved; each opens its ledger"
        count={accounts.length}
        padded
        resetKeys={reset}
      >
        <ErpGrid as="ul" min="18rem" className="-mx-1.5 gap-x-4 gap-y-1">
          {accounts.map((a, i) => (
            <li key={a.accountId}>
              <Link
                to={accountLedgerLink(a.accountId, reportWindow)}
                className={cn(
                  focusRing,
                  'flex min-w-0 flex-col gap-1 rounded-[calc(var(--radius)-2px)] px-1.5 py-1 hover:bg-[var(--eh-soft)]',
                )}
              >
                <span className="flex min-w-0 items-baseline gap-2">
                  <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                    {accountText(names, a.accountId)}
                  </span>
                  <span className={cn(chromeText.xs, 'erp-num shrink-0 text-ink3')}>
                    Dr {money(a.debit)} · Cr {money(a.credit)}
                  </span>
                </span>
                <ShareBar share={shareOfMax(movement[i] ?? 0, movement)} />
              </Link>
            </li>
          ))}
        </ErpGrid>
      </ErpSection>

      <LedgerLines
        view={view}
        names={names}
        currency={currency}
        reportWindow={reportWindow}
        filter={filter}
        matches={matches}
        setFilter={setFilter}
        setQuery={setQuery}
      />
    </>
  );
}
