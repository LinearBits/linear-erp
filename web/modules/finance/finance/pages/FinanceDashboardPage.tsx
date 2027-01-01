import {
  AlertTriangleIcon,
  ArrowLeftRightIcon,
  BanknoteIcon,
  BookOpenTextIcon,
  ClockIcon,
  FileBarChartIcon,
  LandmarkIcon,
  ScaleIcon,
} from 'lucide-react';
import { chromeText, cn, EmptyState, SegmentedBarSvg } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { CustomWidgetsSection } from '@erp/components/customWidgets/CustomWidgetsSection';
import { MlInsightsPanel } from '@erp/components/charts/MlInsightsPanel';
import { HubLink, LoadFailed } from '@erp/components/HubParts';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { financeAdvisors } from '../lib/advisors';
import { bucketLabels } from '../lib/aging';
import { financePath, recordPaymentPath } from '../lib/links';
import { TREND_SPANS, type TrendSpan } from '../lib/periods';
import { AgingMiniBar } from '../components/AgingMiniBars';
import {
  AllClear,
  BillsDueList,
  FinanceShortcuts,
  InvoiceLedgerSummary,
  LatestPostings,
  TrendFigures,
} from '../components/DashboardParts';
import { HeadlineKpis, WorkingCapitalKpis } from '../components/DashboardKpis';
import { PanelSkeleton } from '../components/ReportParts';
import { RevenueExpenseChart } from '../components/RevenueExpenseChart';
import { AGING_LIMITS, useFinanceOverview } from '../components/useFinanceOverview';
import { useUrlParams } from '../components/useUrlParams';

const AGING_LABELS = bucketLabels(AGING_LIMITS);

function isSpan(value: unknown): value is TrendSpan {
  return TREND_SPANS.some((s) => s.value === value);
}

/**
 * The finance overview: cash, what customers owe and what is owed to
 * suppliers, revenue against costs per month or quarter, what needs
 * attention, and the latest postings.
 */
export default function FinanceDashboardPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const compact = (value: number) => formatMoney(value, currency, true);
  const [params, setParam] = useUrlParams();
  const rawSpan = params.get('span');
  const span: TrendSpan = isSpan(rawSpan) ? rawSpan : '6m';
  const o = useFinanceOverview(span);
  const {
    canInvoices,
    canJournals,
    canReports,
    metrics,
    sheet,
    payables,
    receivables,
    trend,
    journals,
  } = o;
  const canPayments = can('payment:view');
  const alertReads = [
    ...(canInvoices ? [payables, receivables] : []),
    ...(canReports && canPayments ? [metrics] : []),
    ...(canJournals ? [sheet] : []),
  ];
  const alertError = alertReads.find((read) => read.lastError || read.error);
  const headlineError = [metrics, sheet, o.kpiWindow, o.cashFlow].find(
    (read) => read.lastError || read.error,
  );
  const checkingAlerts = alertReads.some((read) => read.loading);
  const incompleteAlerts = alertReads.some((read) => !read.data);
  const invoiceError = [o.salesInvoiceMetrics, o.purchaseInvoiceMetrics].find(
    (read) => read.lastError || read.error,
  );
  const journalError = journals.lastError || journals.error;
  const trendError = trend.lastError || trend.error;

  const advisors = financeAdvisors({
    metrics: canPayments ? metrics.data : undefined,
    receivables: receivables.data ? o.ar : null,
    payables: payables.data ? o.ap : null,
    balanceSheet: sheet.data,
    money,
  });
  const alertStatus =
    alertReads.length === 0
      ? 'Your role has no access to the finance checks.'
      : checkingAlerts
        ? 'Checking the books…'
        : incompleteAlerts
          ? 'Some finance checks are unavailable.'
          : 'Nothing overdue or waiting in the books you can view.';

  return (
    <ErpPage
      size="large"
      icon={LandmarkIcon}
      eyebrow="Finance"
      title="Finance overview"
      description="Cash, receivables, payables, and how revenue compares with costs, from the posted books."
      actions={
        <div className="inline-flex flex-wrap items-center gap-1 rounded-lg border border-edge/70 bg-panel2/50 p-0.5">
          {canJournals && (
            <ButtonLink
              size="sm"
              variant="quiet"
              to={financePath('statements')}
              icon={<FileBarChartIcon className="size-3.5" />}
            >
              Statements
            </ButtonLink>
          )}
          {can('payment:create') && (
            <ButtonLink
              size="sm"
              variant="primary"
              to={recordPaymentPath('receivable')}
              icon={<BanknoteIcon className="size-3.5" />}
            >
              Record payment
            </ButtonLink>
          )}
          <RefreshButton loading={o.refreshing} onClick={o.reload} updatedAt={o.readTimes} />
        </div>
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="Finance quick actions"
          actions={
            [
              ...(can('payment:create')
                ? [
                    {
                      id: 'pay',
                      label: 'Record payment',
                      icon: BanknoteIcon,
                      to: recordPaymentPath('receivable'),
                      primary: true,
                    },
                  ]
                : []),
              ...(can('journalentry:create')
                ? [
                    {
                      id: 'transfer',
                      label: 'Transfer money',
                      icon: ArrowLeftRightIcon,
                      to: financePath('transfer-money'),
                    },
                  ]
                : []),
              ...(canJournals && can('journalentry:create')
                ? [
                    {
                      id: 'je',
                      label: 'Journal entry',
                      icon: BookOpenTextIcon,
                      to: financePath('journal-entry'),
                    },
                  ]
                : []),
              ...(can('invoice:create')
                ? [
                    {
                      id: 'bill',
                      label: 'Enter bill',
                      icon: AlertTriangleIcon,
                      to: financePath('read-bill'),
                    },
                  ]
                : []),
              ...(canJournals
                ? [
                    {
                      id: 'recon',
                      label: 'Bank reconciliation',
                      icon: ScaleIcon,
                      to: financePath('bank-reconciliation'),
                    },
                  ]
                : []),
              ...(canInvoices
                ? [{ id: 'ar', label: 'AR aging', icon: ClockIcon, to: financePath('ar-aging') }]
                : []),
              ...(canInvoices
                ? [{ id: 'ap', label: 'AP aging', icon: ClockIcon, to: financePath('ap-aging') }]
                : []),
              ...(canJournals
                ? [
                    {
                      id: 'tb',
                      label: 'Trial balance',
                      icon: FileBarChartIcon,
                      to: financePath('trial-balance'),
                    },
                  ]
                : []),
              ...(can('fiscalperiod:view')
                ? [
                    {
                      id: 'close',
                      label: 'Period close',
                      icon: LandmarkIcon,
                      to: financePath('period-close'),
                    },
                  ]
                : []),
            ] satisfies StudioQuickAction[]
          }
        />
        <PanelBoundary what="the finance figures">
          <ErpStack>
            <HeadlineKpis overview={o} money={money} />
            {canJournals && <WorkingCapitalKpis overview={o} money={money} />}
            {headlineError && (
              <LoadFailed
                title="Some finance figures could not be refreshed"
                error={headlineError.lastError || headlineError.error}
                onRetry={o.reload}
                quiet
              />
            )}
          </ErpStack>
        </PanelBoundary>

        <ErpColumns template="minmax(0, 2fr) minmax(0, 1fr)">
          <div className="min-w-0">
            {canJournals && (
              <ErpSection
                title="Revenue and costs"
                description="Posted revenue against cost of sales and operating expenses."
                padded
                landmark
                resetKeys={[span]}
                actions={
                  <Segments<TrendSpan>
                    label="Trend period"
                    options={TREND_SPANS}
                    value={span}
                    onChange={(next) =>
                      setParam({ span: next === '6m' ? '' : next }, { push: true })
                    }
                  />
                }
              >
                <ErpStack tight>
                  {trendError && (
                    <LoadFailed
                      bare
                      quiet={Boolean(trend.data)}
                      title={
                        trend.data ? 'Could not refresh the trend' : 'Could not load the trend'
                      }
                      error={trendError}
                      onRetry={trend.reload}
                    />
                  )}
                  {trend.loading && !trend.data ? (
                    <div
                      className="h-52 animate-pulse rounded-[var(--radius)] bg-panel2 motion-reduce:animate-none"
                      aria-label="Loading the trend"
                      role="status"
                    />
                  ) : !trend.data && trendError ? null : !o.points.some(
                      (point) => point.revenue || point.expenses || point.net,
                    ) ? (
                    <EmptyState
                      illustration="empty-table"
                      layout="inline"
                      title="Nothing posted in these months"
                      hint="Revenue and costs appear once sales, invoices, and expenses are posted."
                      action={
                        can('journalentry:create') ? (
                          <ButtonLink size="sm" variant="quiet" to={financePath('journal-entry')}>
                            New journal
                          </ButtonLink>
                        ) : undefined
                      }
                    />
                  ) : (
                    <>
                      <RevenueExpenseChart
                        points={o.points}
                        formatValue={money}
                        formatAxis={compact}
                      />
                      <TrendFigures revenue={o.revenue} costs={o.costs} net={o.net} money={money} />
                    </>
                  )}
                </ErpStack>
              </ErpSection>
            )}
          </div>
          <ErpStack className="min-w-0">
            <ErpSection
              title="Needs attention"
              count={checkingAlerts || incompleteAlerts || alertError ? undefined : advisors.length}
              landmark
            >
              {alertError && (
                <LoadFailed
                  title="Some finance checks could not be refreshed"
                  bare
                  quiet
                  error={alertError.lastError || alertError.error}
                  onRetry={() => alertReads.forEach((read) => read.reload())}
                />
              )}
              {advisors.length === 0 ? (
                !alertError && <AllClear>{alertStatus}</AllClear>
              ) : (
                <ul className="m-0 flex list-none flex-col gap-1.5 p-[var(--erp-panel-pad,0.75rem)]">
                  {advisors.map((a) => (
                    <li key={a.key}>
                      <HubLink
                        to={a.to}
                        icon={a.tone === 'bad' ? AlertTriangleIcon : ClockIcon}
                        title={a.title}
                        hint={a.detail}
                      />
                    </li>
                  ))}
                </ul>
              )}
            </ErpSection>
            {canInvoices && (
              <ErpSection
                title="Aging"
                actions={
                  receivables.data && payables.data ? (
                    <SegmentedBarSvg
                      width={64}
                      height={5}
                      title="Receivables vs payables ratio"
                      segments={[
                        {
                          label: 'Receivables',
                          value: o.arBuckets.reduce((sum, v) => sum + Math.max(0, v), 0),
                          tone: 'good',
                        },
                        {
                          label: 'Payables',
                          value: o.apBuckets.reduce((sum, v) => sum + Math.max(0, v), 0),
                          tone: 'warn',
                        },
                      ]}
                    />
                  ) : undefined
                }
              >
                <ErpStack tight className="p-1.5">
                  {receivables.error && !receivables.data ? (
                    <LoadFailed
                      bare
                      title="Receivables did not load"
                      error={receivables.error}
                      onRetry={receivables.reload}
                    />
                  ) : receivables.loading && !receivables.data ? (
                    <PanelSkeleton
                      label="Loading the receivables"
                      lines={2}
                      className="px-2 py-1.5"
                    />
                  ) : (
                    <AgingMiniBar
                      title="Customers owe"
                      labels={AGING_LABELS}
                      buckets={o.arBuckets}
                      to={financePath('ar-aging')}
                      formatValue={compact}
                    />
                  )}
                  {payables.error && !payables.data ? (
                    <LoadFailed
                      bare
                      title="Payables did not load"
                      error={payables.error}
                      onRetry={payables.reload}
                    />
                  ) : payables.loading && !payables.data ? (
                    <PanelSkeleton label="Loading the payables" lines={2} className="px-2 py-1.5" />
                  ) : (
                    <AgingMiniBar
                      title="Owed to suppliers"
                      labels={AGING_LABELS}
                      buckets={o.apBuckets}
                      to={financePath('ap-aging')}
                      formatValue={compact}
                    />
                  )}
                </ErpStack>
              </ErpSection>
            )}
          </ErpStack>
        </ErpColumns>

        <ErpColumns template="minmax(0, 1.45fr) minmax(0, 1fr)">
          {canJournals && (
            <ErpSection
              title="Latest postings"
              landmark
              actions={
                <ButtonLink
                  size="xs"
                  variant="quiet"
                  to={financePath('journals', { status: 'posted' })}
                >
                  All journals
                </ButtonLink>
              }
            >
              {journalError && (
                <LoadFailed
                  bare
                  quiet={Boolean(journals.data)}
                  title={
                    journals.data ? 'Could not refresh the journals' : 'Could not load the journals'
                  }
                  error={journalError}
                  onRetry={journals.reload}
                />
              )}
              {(!journalError || journals.data) && (
                <LatestPostings
                  journals={journals.data?.items ?? []}
                  loading={journals.loading && !journals.data}
                  money={money}
                />
              )}
            </ErpSection>
          )}
          <ErpStack className="min-w-0">
            {canInvoices &&
              (o.salesInvoiceMetrics.data || o.purchaseInvoiceMetrics.data || invoiceError) && (
                <ErpSection title="Invoice ledger summary">
                  {invoiceError && (
                    <LoadFailed
                      title="Could not refresh invoice totals"
                      bare
                      quiet
                      error={invoiceError.lastError || invoiceError.error}
                      onRetry={() => {
                        o.salesInvoiceMetrics.reload();
                        o.purchaseInvoiceMetrics.reload();
                      }}
                    />
                  )}
                  <InvoiceLedgerSummary
                    sales={o.salesInvoiceMetrics.data}
                    purchase={o.purchaseInvoiceMetrics.data}
                    money={money}
                  />
                </ErpSection>
              )}
            {canInvoices && payables.data && (
              <ErpSection
                title="Bills due this week"
                count={o.billsDue.length}
                actions={
                  o.billsDue.length > 0 ? (
                    <>
                      <span className={cn(chromeText.xs, 'erp-num font-semibold text-ink2')}>
                        {money(o.billsDueTotal)}
                      </span>
                      <ButtonLink
                        size="xs"
                        variant="quiet"
                        to={financePath('payables', { due: 'soon', view: 'items', sort: 'due' })}
                      >
                        View due bills
                      </ButtonLink>
                    </>
                  ) : undefined
                }
              >
                {o.billsDue.length === 0 ? (
                  <AllClear>No bill falls due in the next 7 days.</AllClear>
                ) : (
                  <BillsDueList
                    bills={o.billsDue}
                    money={money}
                    canPay={
                      can('payment:create') &&
                      !payables.loading &&
                      !payables.error &&
                      !payables.lastError
                    }
                  />
                )}
              </ErpSection>
            )}
          </ErpStack>
        </ErpColumns>

        <ErpSection title="Go to" defaultCollapsed>
          <FinanceShortcuts />
        </ErpSection>

        <MlInsightsPanel title="Finance ML signals" taskPrefixes={['anomaly.', 'forecast.cash']} />
        <CustomWidgetsSection dashboardKey="finance" currency={currency} />
      </ErpStack>
    </ErpPage>
  );
}
