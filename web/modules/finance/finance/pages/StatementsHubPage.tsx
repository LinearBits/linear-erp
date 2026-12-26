import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  BookOpenTextIcon,
  Building2Icon,
  FileBarChartIcon,
  FileSpreadsheetIcon,
  HourglassIcon,
  PiggyBankIcon,
  ScaleIcon,
  TrendingUpIcon,
  WavesIcon,
  type LucideIcon,
} from 'lucide-react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpEmpty, ErpGrid, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import type { AgingReportResponse } from '../lib/aging';
import { financePath } from '../lib/links';
import { PERIOD_PRESETS, rangeTitle, type PeriodPreset } from '../lib/periods';
import {
  num,
  type BalanceSheet,
  type CashFlow,
  type ProfitLoss,
  type TrialBalance,
} from '../lib/statements';
import { BalanceChip } from '../components/ReportParts';
import { usePeriodRange } from '../components/usePeriodRange';
import { useStatement } from '../components/useStatement';

interface BudgetTotals {
  readonly total_budgeted?: number;
  readonly total_actual?: number;
  readonly rows?:
    | readonly {
        readonly account_type?: string;
        readonly budgeted?: number;
        readonly actual?: number;
      }[]
    | null;
}

/** Budgeted and spent on cost lines: revenue lines are targets, not spending. */
function spendingTotals(data: BudgetTotals): { budgeted: number; actual: number } {
  const costs = (data.rows ?? []).filter((r) => (r.account_type ?? '').toLowerCase() !== 'revenue');
  return {
    budgeted: costs.reduce((sum, r) => sum + num(r.budgeted), 0),
    actual: costs.reduce((sum, r) => sum + num(r.actual), 0),
  };
}

function ReportCard({
  to,
  icon: Icon,
  title,
  description,
  value,
  detail,
  loading,
  failed,
  badge,
}: {
  readonly to: string;
  readonly icon: LucideIcon;
  readonly title: string;
  readonly description: string;
  readonly value?: string | undefined;
  readonly detail?: string | undefined;
  readonly loading?: boolean | undefined;
  readonly failed?: boolean | undefined;
  readonly badge?: ReactNode;
}) {
  return (
    <li className="min-w-0">
      <Link
        to={to}
        className={cn(
          focusRing,
          'group flex h-full min-w-0 flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)] transition-colors motion-reduce:transition-none hover:border-[var(--eh-line,var(--border-strong))] hover:bg-panelup',
        )}
      >
        <span className="flex items-start gap-2.5">
          <span
            aria-hidden="true"
            className="grid size-8 shrink-0 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft,var(--panel2))] text-[var(--eh-ink,var(--accent))]"
          >
            <Icon className="size-4" />
          </span>
          <span className="min-w-0 flex-1">
            <span className={cn(chromeText.sm, 'block font-semibold text-ink')}>{title}</span>
            <span className={cn(chromeText.xs, 'block text-ink3')}>{description}</span>
          </span>
          <ArrowRightIcon
            aria-hidden="true"
            className="mt-0.5 size-3.5 shrink-0 text-ink3 transition-transform group-hover:translate-x-0.5 rtl:-scale-x-100 rtl:group-hover:-translate-x-0.5 group-hover:text-[var(--eh-ink,var(--accent))] motion-reduce:transition-none"
          />
        </span>
        {(value !== undefined || loading || failed) && (
          <span className="mt-auto flex flex-wrap items-end gap-x-2 gap-y-1">
            {loading ? (
              <Skeleton className="h-6 w-28" ariaLabel={`Loading ${title}`} />
            ) : failed ? (
              <span className={cn(chromeText.xs, 'text-ink3')}>Figures unavailable</span>
            ) : (
              <>
                <span className="text-[length:var(--fs-xl)] leading-tight font-semibold text-ink tabular-nums">
                  {value}
                </span>
                {badge}
                {detail && <span className={cn(chromeText.xs, 'w-full text-ink3')}>{detail}</span>}
              </>
            )}
          </span>
        )}
      </Link>
    </li>
  );
}

/**
 * Every finance report in one place, each card with its headline figure for
 * the chosen period: profit and loss, balance sheet, cash flow, trial
 * balance, aging, budget against actual, and tax.
 */
export default function StatementsHubPage() {
  const can = useErpCan();
  const bootstrap = useErpBootstrap().data;
  const enabled = bootstrap?.enabledModules;
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const period = usePeriodRange('ytd', 'off');
  const range = period.problem ? null : period.range;
  const canJournals = can('journalentry:view');
  const canInvoices = can('invoice:view');
  const canBudget = can('budget:view') && areBackendCodesEnabled(['budgeting'], enabled);
  const span = range ? { from: range.from, to: range.to } : null;
  const query = range ? { from: range.from, to: range.to } : {};

  const pl = useStatement<ProfitLoss>('getProfitLoss', canJournals ? span : null);
  const bs = useStatement<BalanceSheet>(
    'getBalanceSheet',
    canJournals && range ? { to: range.to } : null,
  );
  const cf = useStatement<CashFlow>('getCashFlow', canJournals ? span : null);
  const tb = useStatement<TrialBalance>('getTrialBalance', canJournals ? span : null);
  const ar = useErpResource<AgingReportResponse>(
    canInvoices && range ? `fn:getARAgingReport:${range.to}` : null,
    (signal) =>
      callErpFunction<AgingReportResponse>('getARAgingReport', { date_to: range?.to }, signal),
  );
  const ap = useErpResource<AgingReportResponse>(
    canInvoices && range ? `fn:getAPAgingReport:${range.to}` : null,
    (signal) =>
      callErpFunction<AgingReportResponse>('getAPAgingReport', { date_to: range?.to }, signal),
  );
  const year = Number((range?.to ?? period.today).slice(0, 4));
  const budget = useErpResource<BudgetTotals>(
    canBudget ? `fn:getBudgetVsActual:${year}` : null,
    (signal) => callErpFunction<BudgetTotals>('getBudgetVsActual', { fiscal_year: year }, signal),
  );

  const pastDue = (report: AgingReportResponse | undefined) => {
    if (!report) return 0;
    const order = report.bucket_order ?? [];
    return order.slice(1).reduce((sum, key) => sum + num(report.buckets?.[key]), 0);
  };
  const title = range ? rangeTitle(range.from, range.to) : '';
  const canTax = can('taxreport:view');
  const anyReport = canJournals || canInvoices || canBudget || canTax;
  const resources = [pl, bs, cf, tb, ar, ap, budget];
  const readTimes = [
    ...(canJournals && range ? [pl, bs, cf, tb] : []),
    ...(canInvoices && range ? [ar, ap] : []),
    ...(canBudget ? [budget] : []),
  ].map((r) => r.updatedAt);
  const reload = () => {
    for (const r of resources) r.reload();
  };

  return (
    <ErpPage
      size="large"
      icon={FileBarChartIcon}
      eyebrow="Finance"
      title="Financial statements"
      description="Every finance report with its headline figure for the period. Open one for the full statement."
      actions={
        <RefreshButton
          loading={resources.some((r) => r.loading)}
          onClick={reload}
          updatedAt={readTimes}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Period controls"
          print="params"
          start={
            <>
              <Segments<PeriodPreset | 'custom'>
                label="Statements period"
                options={PERIOD_PRESETS}
                value={period.preset ?? 'custom'}
                onChange={(value) => {
                  if (value !== 'custom') period.setPreset(value);
                }}
              />
              {title && <span className={cn(chromeText.xs, 'text-ink3')}>{title}</span>}
            </>
          }
        />

        {!anyReport ? (
          <ErpEmpty
            className="py-3"
            icon={<FileBarChartIcon />}
            title="No finance report is open to you"
            hint="Reports need access to journals, invoices, budgets, or tax returns. Ask a finance administrator."
          />
        ) : (
          <ErpGrid as="ul" min="15rem" label="Finance reports">
            {canJournals && (
              <>
                <ReportCard
                  to={financePath('profit-loss', query)}
                  icon={TrendingUpIcon}
                  title="Profit and loss"
                  description="Revenue less cost of sales and expenses"
                  value={pl.data ? money(num(pl.data.net_profit)) : undefined}
                  detail={
                    pl.data
                      ? `Net profit on ${money(num(pl.data.total_revenue))} revenue`
                      : undefined
                  }
                  loading={pl.loading && !pl.data}
                  failed={Boolean(pl.error) && !pl.data}
                />
                <ReportCard
                  to={financePath('balance-sheet', range ? { as_of: range.to } : {})}
                  icon={ScaleIcon}
                  title="Balance sheet"
                  description="What the company owns and owes"
                  value={bs.data ? money(num(bs.data.total_assets)) : undefined}
                  detail={
                    bs.data ? `Total assets; equity ${money(num(bs.data.total_equity))}` : undefined
                  }
                  badge={bs.data ? <BalanceChip balanced={bs.data.is_balanced} /> : null}
                  loading={bs.loading && !bs.data}
                  failed={Boolean(bs.error) && !bs.data}
                />
                <ReportCard
                  to={financePath('cash-flow', query)}
                  icon={WavesIcon}
                  title="Cash flow"
                  description="Cash from operations, investing, financing"
                  value={cf.data ? money(num(cf.data.closing_cash)) : undefined}
                  detail={
                    cf.data
                      ? `Cash at the end; ${num(cf.data.net_cash_change) >= 0 ? 'up' : 'down'} ${money(Math.abs(num(cf.data.net_cash_change)))}`
                      : undefined
                  }
                  loading={cf.loading && !cf.data}
                  failed={Boolean(cf.error) && !cf.data}
                />
                <ReportCard
                  to={financePath('trial-balance', query)}
                  icon={FileSpreadsheetIcon}
                  title="Trial balance"
                  description="Every account's debits against credits"
                  value={tb.data ? money(num(tb.data.total_debit)) : undefined}
                  detail={tb.data ? 'Total debits in the period' : undefined}
                  badge={tb.data ? <BalanceChip balanced={tb.data.is_balanced} /> : null}
                  loading={tb.loading && !tb.data}
                  failed={Boolean(tb.error) && !tb.data}
                />
              </>
            )}
            {canInvoices && (
              <>
                <ReportCard
                  to={financePath('ar-aging', range ? { as_of: range.to } : {})}
                  icon={HourglassIcon}
                  title="Receivables aging"
                  description="Customer balances by days past due"
                  value={ar.data ? money(num(ar.data.total_outstanding)) : undefined}
                  detail={ar.data ? `${money(pastDue(ar.data))} past due` : undefined}
                  loading={ar.loading && !ar.data}
                  failed={Boolean(ar.error) && !ar.data}
                />
                <ReportCard
                  to={financePath('ap-aging', range ? { as_of: range.to } : {})}
                  icon={HourglassIcon}
                  title="Payables aging"
                  description="Supplier balances by days past due"
                  value={ap.data ? money(num(ap.data.total_outstanding)) : undefined}
                  detail={ap.data ? `${money(pastDue(ap.data))} past due` : undefined}
                  loading={ap.loading && !ap.data}
                  failed={Boolean(ap.error) && !ap.data}
                />
              </>
            )}
            {canJournals && (
              <ReportCard
                to={financePath('account-ledger', query)}
                icon={BookOpenTextIcon}
                title="Account ledger"
                description="One account's postings with a running balance"
              />
            )}
            {canJournals && (bootstrap?.companies ?? []).length > 1 && (
              <ReportCard
                to={financePath('companies-together', query)}
                icon={Building2Icon}
                title="Companies together"
                description="Profit and loss and trial balance of your companies, added up"
              />
            )}
            {canJournals && (bootstrap?.companies ?? []).length > 1 && (
              <ReportCard
                to={financePath('between-companies')}
                icon={Building2Icon}
                title="Between companies"
                description="What your companies sell, owe and pay for each other"
              />
            )}
            {canBudget && (
              <ReportCard
                to={`${erpModulePath('budgeting', 'budget-vs-actual')}?year=${year}`}
                icon={PiggyBankIcon}
                title="Budget against actual"
                description={`Budget lines of ${year} against the ledger`}
                value={budget.data ? money(spendingTotals(budget.data).actual) : undefined}
                detail={
                  budget.data
                    ? `Spent of ${money(spendingTotals(budget.data).budgeted)} budgeted for costs`
                    : undefined
                }
                loading={budget.loading && !budget.data}
                failed={Boolean(budget.error) && !budget.data}
              />
            )}
            {canTax && (
              <ReportCard
                to={financePath('tax-compliance')}
                icon={FileSpreadsheetIcon}
                title="Tax compliance"
                description="Returns to generate, file, and have accepted"
              />
            )}
          </ErpGrid>
        )}
      </ErpStack>
    </ErpPage>
  );
}
