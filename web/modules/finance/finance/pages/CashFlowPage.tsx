import { useMemo } from 'react';
import {
  ArrowLeftRightIcon,
  Building2Icon,
  CoinsIcon,
  LandmarkIcon,
  WavesIcon,
} from 'lucide-react';
import { formatMoney } from '@erp/kit/format';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpStack, SplitView } from '@erp/components/PageKit';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { shareOfMax } from '@erp/kit/salesAnalytics';
import { rangeTitle } from '../lib/periods';
import { cashFlowLines } from '../lib/statementLines';
import { num, percentChange, type CashFlow } from '../lib/statements';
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
  const money = (value: number) => formatMoney(value, currency);
  const period = usePeriodRange('this-month');
  const current = useStatement<CashFlow>('getCashFlow', period.problem ? null : period.range);
  const previous = useStatement<CashFlow>('getCashFlow', period.previous);
  const flow = current.data;
  const before = period.previous ? previous.data : undefined;
  const lines = useMemo(() => (flow ? cashFlowLines(flow, before ?? null) : []), [flow, before]);
  const currentHeader = rangeTitle(period.range.from, period.range.to) || 'This period';
  const previousHeader = period.previous
    ? rangeTitle(period.previous.from, period.previous.to)
    : undefined;
  const changeNote = period.compare === 'year' ? 'vs last year' : 'vs previous';
  const change = (pick: (s: CashFlow) => number) =>
    flow && before ? percentChange(pick(flow), pick(before)) : null;

  const activities = flow
    ? [
        { key: 'operating', name: 'Operations', value: num(flow.operating?.total) },
        { key: 'investing', name: 'Investing', value: num(flow.investing?.total) },
        { key: 'financing', name: 'Financing', value: num(flow.financing?.total) },
      ]
    : [];
  const magnitudes = activities.map((a) => Math.abs(a.value));
  const showActivities = magnitudes.some((m) => m > 0.005);
  const table = (
    <StatementTable
      label="Cash flow"
      lines={lines}
      currency={currency}
      currentHeader={currentHeader}
      previousHeader={before ? previousHeader : undefined}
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
          previousHeader={previousHeader}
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
        <PeriodControls period={period} />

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
              hint={`${num(flow.net_cash_change) >= 0 ? 'Up' : 'Down'} ${money(Math.abs(num(flow.net_cash_change)))}`}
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
            {previous.error && period.previous && (
              <LoadFailed
                title="The comparison did not load"
                error={previous.error}
                onRetry={previous.reload}
              />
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
                        detail: a.value >= 0 ? 'Cash in' : 'Cash out',
                        share: shareOfMax(Math.abs(a.value), magnitudes),
                      }))}
                    />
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
