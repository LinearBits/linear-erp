import {
  AlertTriangleIcon,
  CoinsIcon,
  FlameIcon,
  HandCoinsIcon,
  HourglassIcon,
  PercentIcon,
  ReceiptIcon,
  TimerIcon,
  TrendingUpIcon,
  WalletIcon,
} from 'lucide-react';
import { countOf, formatPercent } from '@erp/kit/format';
import { KpiRow } from '@erp/components/HubParts';
import { StatTile } from '@erp/components/charts/StatParts';
import { dsoTone, formatDays, formatRunway, runwayTone } from '../lib/kpis';
import { financePath } from '../lib/links';
import { yearStart } from '../lib/periods';
import { num } from '../lib/statements';
import { KPI_DAYS, type FinanceOverview } from './useFinanceOverview';

/** Cash, receivables, overdue, payables, this year's profit, and the collection rate. */
export function HeadlineKpis({
  overview: o,
  money,
}: {
  readonly overview: FinanceOverview;
  readonly money: (value: number) => string;
}) {
  const m = o.metrics.data;
  const bs = o.sheet.data;
  const ar = o.receivables.data ? o.ar : undefined;
  const overdueAmount = ar?.overdueAmount ?? m?.overdueAmount;
  const overdueCount = ar?.overdueCount ?? m?.overdueCount;
  return (
    <KpiRow
      label="Finance headline figures"
      busy={o.metrics.loading || o.sheet.loading || o.receivables.loading || o.payables.loading}
    >
      <StatTile
        icon={CoinsIcon}
        label="Cash position"
        value={bs?.assets?.current?.cash === undefined ? '—' : money(num(bs.assets.current.cash))}
        hint="Cash and bank today"
        to={o.canJournals ? financePath('balance-sheet') : undefined}
      />
      <StatTile
        icon={HandCoinsIcon}
        label="Receivables"
        value={
          ar
            ? money(ar.outstanding)
            : m?.unpaidAmount !== undefined
              ? money(num(m.unpaidAmount))
              : '—'
        }
        hint={
          ar
            ? `${countOf(ar.documents, 'open invoice')} · net of credits`
            : m?.unpaidCount !== undefined
              ? countOf(num(m.unpaidCount), 'open invoice')
              : undefined
        }
        to={o.canInvoices ? financePath('receivables') : undefined}
      />
      <StatTile
        icon={AlertTriangleIcon}
        label="Overdue"
        value={overdueAmount === undefined ? '—' : money(overdueAmount)}
        hint={
          overdueCount === undefined ? undefined : `${countOf(overdueCount, 'invoice')} past due`
        }
        tone={(overdueCount ?? 0) > 0 ? 'bad' : 'neutral'}
        to={o.canInvoices ? financePath('ar-aging') : undefined}
      />
      <StatTile
        icon={ReceiptIcon}
        label="Payables"
        value={o.payables.data ? money(o.ap.outstanding) : '—'}
        hint={o.payables.data ? countOf(o.ap.documents, 'open bill') : undefined}
        to={o.canInvoices ? financePath('payables') : undefined}
      />
      <StatTile
        icon={TrendingUpIcon}
        label="Profit this year"
        value={
          bs?.equity?.current_year_profit === undefined
            ? '—'
            : money(num(bs.equity.current_year_profit))
        }
        tone={bs && num(bs.equity?.current_year_profit) < 0 ? 'bad' : 'neutral'}
        hint="Since the fiscal year began"
        spark={o.points.length > 1 ? o.points.map((p) => p.net) : undefined}
        to={
          o.canJournals
            ? financePath('profit-loss', {
                from: bs?.fiscal_year_start?.slice(0, 10) || yearStart(o.today),
                to: o.today,
              })
            : undefined
        }
      />
      <StatTile
        icon={PercentIcon}
        label="Collection rate"
        value={
          m?.collectionRate === undefined
            ? '—'
            : formatPercent(Math.round(num(m.collectionRate)), 0)
        }
        hint="Of everything invoiced"
        tone={m && num(m.collectionRate) < 70 && num(m.totalInvoiced) > 0 ? 'warn' : 'neutral'}
      />
    </KpiRow>
  );
}

/** Days to collect and to pay, the monthly cash burn, and the runway it leaves. */
export function WorkingCapitalKpis({
  overview: o,
  money,
}: {
  readonly overview: FinanceOverview;
  readonly money: (value: number) => string;
}) {
  const kpi = o.kpiWindow.data;
  const { burn, cash, runway } = o;
  return (
    <KpiRow
      label="Working capital and cash runway"
      busy={o.kpiWindow.loading || o.cashFlow.loading}
    >
      <StatTile
        icon={HourglassIcon}
        label="Days to collect (DSO)"
        value={kpi ? formatDays(o.dso) : '—'}
        hint={`Receivables over the last ${KPI_DAYS} days of revenue`}
        tone={kpi ? dsoTone(o.dso) : 'neutral'}
        to={o.canInvoices ? financePath('ar-aging') : undefined}
      />
      <StatTile
        icon={TimerIcon}
        label="Days to pay (DPO)"
        value={kpi && o.payables.data ? formatDays(o.dpo) : '—'}
        hint={`Payables over the last ${KPI_DAYS} days of costs`}
        to={o.canInvoices ? financePath('ap-aging') : undefined}
      />
      <StatTile
        icon={FlameIcon}
        label="Monthly burn"
        value={burn === null ? '—' : burn > 0 ? money(burn) : 'None'}
        hint={
          burn === null
            ? 'Cash flow of the last 3 months'
            : burn > 0
              ? 'Average fall in cash, last 3 months'
              : 'Cash grew over the last 3 months'
        }
        tone={burn !== null && burn > 0 ? 'warn' : 'neutral'}
        to={financePath('cash-flow', { from: o.burnFrom, to: o.burnTo })}
      />
      <StatTile
        icon={WalletIcon}
        label="Cash runway"
        value={burn === null || cash === null ? '—' : formatRunway(runway)}
        hint={
          burn === null || cash === null
            ? 'Requires cash and burn figures'
            : runway === null
              ? 'Cash burn is zero'
              : 'At the current burn'
        }
        tone={burn === null || cash === null ? 'neutral' : runwayTone(runway)}
      />
    </KpiRow>
  );
}
