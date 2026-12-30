import { useMemo, useState } from 'react';
import {
  PercentIcon,
  ReceiptIcon,
  TrendingDownIcon,
  TrendingUpIcon,
  WalletIcon,
} from 'lucide-react';
import {
  currencyMinorUnits,
  formatChange,
  formatDecimal,
  formatMoney,
  formatPercent,
} from '@erp/kit/format';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { StatTile } from '@erp/components/charts/StatParts';
import { rangeTitle } from '../lib/periods';
import { profitLossLines } from '../lib/statementLines';
import { num, percentChange, type ProfitLoss } from '../lib/statements';
import { AccountBalances } from '../components/AccountBalances';
import { PeriodControls } from '../components/PeriodControls';
import { StatementActions } from '../components/ReportParts';
import { StatementTable } from '../components/StatementTable';
import { usePeriodRange } from '../components/usePeriodRange';
import { useStatement } from '../components/useStatement';

/**
 * Profit and loss over a period (`getProfitLoss`): revenue less cost of sales
 * and operating expenses, beside the previous period or the same one a year
 * earlier, with the accounts behind each figure.
 */
export default function ProfitLossPage() {
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const [showAmountChange, setShowAmountChange] = useState(false);
  const money = (value: number) => formatMoney(value, currency);
  const period = usePeriodRange('this-month');
  const current = useStatement<ProfitLoss>('getProfitLoss', period.problem ? null : period.range);
  const previous = useStatement<ProfitLoss>('getProfitLoss', period.previous);
  const statement = current.data;
  const before = period.previous ? previous.data : undefined;

  const lines = useMemo(
    () => (statement ? profitLossLines(statement, before ?? null, decimals) : []),
    [statement, before, decimals],
  );
  const currentHeader = rangeTitle(period.range.from, period.range.to) || 'This period';
  const previousHeader = period.previous
    ? rangeTitle(period.previous.from, period.previous.to)
    : undefined;
  const change = (pick: (s: ProfitLoss) => number) =>
    statement && before ? percentChange(pick(statement), pick(before), decimals) : null;
  const changeNote = period.compare === 'year' ? 'vs last year' : 'vs previous';
  const currentError = current.lastError ?? current.error;
  const previousError = previous.lastError ?? previous.error;
  const hasRevenue = Boolean(statement && num(statement.total_revenue));
  const marginChange = (key: 'gross_margin' | 'net_margin') => {
    if (!statement || !hasRevenue || !before || !num(before.total_revenue)) return '';
    const points = num(statement[key]) - num(before[key]);
    return `${points > 0 ? '+' : ''}${formatDecimal(points, 1)} percentage points ${changeNote}`;
  };
  const expenseChange = change((s) => num(s.total_expenses));

  return (
    <ErpPage
      size="large"
      icon={TrendingUpIcon}
      eyebrow="Finance"
      title="Profit and loss"
      description="Revenue less cost of sales and operating expenses over a period, from posted journals."
      actions={
        <StatementActions
          report="profit_loss"
          title={`Profit and loss ${period.range.from} ${period.range.to}`}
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

        {!statement ? (
          current.error || period.problem ? null : (
            <KpiStripSkeleton count={5} />
          )
        ) : (
          <KpiRow label="Profit and loss summary" busy={current.loading}>
            <StatTile
              icon={TrendingUpIcon}
              label="Revenue"
              value={money(num(statement.total_revenue))}
              change={change((s) => num(s.total_revenue))}
              changeNote={changeNote}
            />
            <StatTile
              icon={ReceiptIcon}
              label="Gross profit"
              value={money(num(statement.gross_profit))}
              hint={hasRevenue ? `${formatPercent(num(statement.gross_margin))} margin` : undefined}
              footer={<span className="text-xs text-ink3">{marginChange('gross_margin')}</span>}
            />
            <StatTile
              icon={TrendingDownIcon}
              label="Operating expenses"
              value={money(num(statement.total_expenses))}
              hint={
                expenseChange === null ? undefined : `${formatChange(expenseChange)} ${changeNote}`
              }
            />
            <StatTile
              icon={WalletIcon}
              label="Net profit"
              value={money(num(statement.net_profit))}
              tone={num(statement.net_profit) < 0 ? 'bad' : 'good'}
              change={change((s) => num(s.net_profit))}
              changeNote={changeNote}
            />
            <StatTile
              icon={PercentIcon}
              label="Net margin"
              value={hasRevenue ? formatPercent(num(statement.net_margin)) : '—'}
              hint={
                hasRevenue
                  ? marginChange('net_margin') || 'Net profit over revenue'
                  : 'No revenue for a margin'
              }
            />
          </KpiRow>
        )}

        {current.error && !statement ? (
          <LoadFailed
            title="Could not load the profit and loss"
            error={current.error}
            onRetry={current.reload}
          />
        ) : (
          <>
            {statement && currentError && (
              <LoadFailed
                title="The profit and loss could not refresh"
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
            <StatementTable
              label="Profit and loss"
              lines={lines}
              currency={currency}
              currentHeader={currentHeader}
              previousHeader={before ? previousHeader : undefined}
              showAmountChange={showAmountChange}
              loading={current.loading}
              failed={current.error !== null}
            />
            {statement && (
              <AccountBalances
                searchable
                accounts={statement.accounts}
                currency={currency}
                from={period.range.from}
                to={period.range.to}
              />
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
