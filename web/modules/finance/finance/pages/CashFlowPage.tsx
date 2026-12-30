import { useMemo, useState } from 'react';
import {
  ArrowLeftRightIcon,
  Building2Icon,
  CoinsIcon,
  LandmarkIcon,
  WavesIcon,
} from 'lucide-react';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, SplitView } from '@erp/components/PageKit';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { shareOfMax } from '@erp/kit/salesAnalytics';
import { rangeTitle } from '../lib/periods';
import { cashFlowLines } from '../lib/statementLines';
import { cashMovementDifferences, num, percentChange, type CashFlow } from '../lib/statements';
import { Notice } from '../components/Notice';
import { PeriodControls } from '../components/PeriodControls';
import { StatementActions } from '../components/ReportParts';
import { StatementTable } from '../components/StatementTable';
import { usePeriodRange } from '../components/usePeriodRange';
import { useStatement } from '../components/useStatement';

/**
 * Cash flow over a period (`getCashFlow`, indirect method): net income
 * adjusted for the movement on every non-cash balance, by activity, from the
 * cash at the start to the cash at the end.
 */
export default function CashFlowPage() {
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const [showAmountChange, setShowAmountChange] = useState(false);
  const money = (value: number) => formatMoney(value, currency);
  const period = usePeriodRange('this-month');
  const current = useStatement<CashFlow>('getCashFlow', period.problem ? null : period.range);
  const previous = useStatement<CashFlow>('getCashFlow', period.previous);
  const flow = current.data;
  const before = period.previous ? previous.data : undefined;
  const lines = useMemo(
    () => (flow ? cashFlowLines(flow, before ?? null, decimals) : []),
    [flow, before, decimals],
  );
  const currentHeader = rangeTitle(period.range.from, period.range.to) || 'This period';
  const previousHeader = period.previous
    ? rangeTitle(period.previous.from, period.previous.to)
    : undefined;
  const changeNote = period.compare === 'year' ? 'vs last year' : 'vs previous';
  const change = (pick: (s: CashFlow) => number) =>
    flow && before ? percentChange(pick(flow), pick(before), decimals) : null;
  const currentError = current.lastError ?? current.error;
  const previousError = previous.lastError ?? previous.error;
  const differences = flow ? cashMovementDifferences(flow, decimals) : null;

  const activities = flow
    ? [
        {
          key: 'operating',
          name: 'Operations',
          value: num(flow.operating?.total),
          previous: num(before?.operating?.total),
        },
        {
          key: 'investing',
          name: 'Investing',
          value: num(flow.investing?.total),
          previous: num(before?.investing?.total),
        },
        {
          key: 'financing',
          name: 'Financing',
          value: num(flow.financing?.total),
          previous: num(before?.financing?.total),
        },
      ]
    : [];
  const magnitudes = activities.map((a) => Math.abs(a.value));
  const threshold = 0.5 / 10 ** decimals;
  const showActivities = activities.some(
    (a) => Math.abs(a.value) >= threshold || Math.abs(a.previous) >= threshold,
  );
  const table = (
    <StatementTable
      label="Cash flow"
      lines={lines}
      currency={currency}
      currentHeader={currentHeader}
      previousHeader={before ? previousHeader : undefined}
      showAmountChange={showAmountChange}
      loading={current.loading}
      failed={current.error !== null}
    />
  );

  return (
    <ErpPage
      size="large"
      icon={WavesIcon}
      eyebrow="Finance"
      title="Cash flow"
      description="Where cash came from and went over a period: operations, investing, and financing, from posted journals."
      actions={
        <StatementActions
          report="cash_flow"
          title={`Cash flow ${period.range.from} ${period.range.to}`}
          lines={lines}
          currentHeader={currentHeader}
          previousHeader={before ? previousHeader : undefined}
          showAmountChange={showAmountChange}
          loading={current.loading || previous.loading}
          updatedAt={[current.updatedAt, ...(period.previous ? [previous.updatedAt] : [])]}
          onReload={() => {
            current.reload();
            if (period.previous) previous.reload();
          }}
        />
      }
    >
      <ErpStack>
        <PeriodControls
          period={period}
          end={
            before && (
              <ErpSwitch
                label="Show amount changes"
                checked={showAmountChange}
                onChange={setShowAmountChange}
              />
            )
          }
        />

        {!flow ? (
          current.error || period.problem ? null : (
            <KpiStripSkeleton count={5} />
          )
        ) : (
          <KpiRow label="Cash flow summary" busy={current.loading}>
            <StatTile
              icon={CoinsIcon}
              label="Cash at the start"
              value={money(num(flow.opening_cash))}
            />
            <StatTile
              icon={ArrowLeftRightIcon}
              label="From operations"
              value={money(num(flow.operating?.total))}
              tone={num(flow.operating?.total) < 0 ? 'bad' : 'good'}
              change={change((s) => num(s.operating?.total))}
              changeNote={changeNote}
            />
            <StatTile
              icon={Building2Icon}
              label="Investing"
              value={money(num(flow.investing?.total))}
            />
            <StatTile
              icon={LandmarkIcon}
              label="Financing"
              value={money(num(flow.financing?.total))}
            />
            <StatTile
              icon={WavesIcon}
              label="Cash at the end"
              value={money(num(flow.closing_cash))}
              hint={
                Math.abs(num(flow.net_cash_change)) < threshold
                  ? 'No net change'
                  : `${num(flow.net_cash_change) > 0 ? 'Up' : 'Down'} ${money(Math.abs(num(flow.net_cash_change)))}`
              }
              tone={num(flow.net_cash_change) < 0 ? 'warn' : 'neutral'}
            />
          </KpiRow>
        )}

        {current.error && !flow ? (
          <LoadFailed
            title="Could not load the cash flow"
            error={current.error}
            onRetry={current.reload}
          />
        ) : (
          <>
            {flow && currentError && (
              <LoadFailed
                title="The cash flow could not refresh"
                error={currentError}
                onRetry={current.reload}
              />
            )}
            {previousError && period.previous && (
              <LoadFailed
                title="The comparison did not load"
                error={previousError}
                onRetry={previous.reload}
              />
            )}
            {differences && (differences.closing > 0 || differences.activities > 0) && (
              <Notice>
                {differences.closing > 0 &&
                  `Closing cash differs by ${money(differences.closing)} from opening cash plus net change. `}
                {differences.activities > 0 &&
                  `Activity totals differ from net change by ${money(differences.activities)}.`}
              </Notice>
            )}
            {flow && showActivities ? (
              <SplitView
                inspectorTitle="By activity"
                width="20rem"
                inspectorResetKeys={[period.range.from, period.range.to]}
                inspector={
                  <div className="p-[var(--erp-panel-pad,0.75rem)]">
                    <BreakdownList
                      label="Cash by activity"
                      rows={activities.map((a) => ({
                        key: a.key,
                        name: a.name,
                        value: money(a.value),
                        detail: before
                          ? `Previously ${money(a.previous)}`
                          : a.value === 0
                            ? 'No movement'
                            : a.value > 0
                              ? 'Cash in'
                              : 'Cash out',
                        share: shareOfMax(Math.abs(a.value), magnitudes),
                      }))}
                    />
                    {differences && !differences.closing && !differences.activities && (
                      <p className="mt-3 text-sm text-ink3">Cash movement reconciles</p>
                    )}
                  </div>
                }
              >
                {table}
              </SplitView>
            ) : (
              table
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
