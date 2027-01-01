import { useMemo, useState } from 'react';
import {
  BanIcon,
  ClipboardListIcon,
  CoinsIcon,
  PackageXIcon,
  ReceiptIcon,
  RotateCcwIcon,
  ShoppingCartIcon,
  WalletIcon,
} from 'lucide-react';
import { chromeText, cn, EmptyState, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { addDays, dayRangeLabel, localDayStart, localIsoDay } from '@erp/kit/days';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { callErpFunction, fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useOwnBranches } from '@erp/hooks/useRoleView';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { ErpPage } from '@erp/components/ErpPage';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpColumns, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { NewButton } from '@erp/components/NewButton';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import {
  KpiStrip,
  KpiStripSkeleton,
  LoadFailed as RefreshFailed,
} from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import {
  methodLabel,
  refundGroups,
  returnCurrency,
  widerWindow,
  summarizeRefunds,
  type ReturnWindowTotals,
} from '../lib/returnsHub';
import { LatestReturnsSection } from '../components/LatestReturnsSection';
import { NewRmaDialog } from '../components/NewRmaDialog';
import { loadPendingRefunds, PendingRefundsSection } from '../components/PendingRefundsSection';
import { loadRmaBoard, RmaBoardSection } from '../components/RmaBoardSection';

type Span = '30' | '90' | '365';
const SPANS: readonly { value: Span; label: string }[] = [
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '12 months' },
];
const SPAN_VALUES = SPANS.map((s) => s.value);
const REFUND_SAMPLE = 200;
const RMA_REQUESTS = erpModulePath('returns', 'rma-requests');

async function loadRefunds(
  from: string,
  signal: AbortSignal,
  mayReadSales: boolean,
  currency: string | undefined,
) {
  const page = await listEntities('Return', {
    filter: { created_at: { $gte: localDayStart(from) } },
    sort: '-return_date',
    size: REFUND_SAMPLE,
    fields: [
      'id',
      'return_number',
      'customer_id',
      'customer_name',
      'sale_id',
      'invoice_number',
      'total',
      'restocking_fee',
      'payment_method_refunded',
      'voided',
      'return_date',
      'created_at',
      'raw_payload',
    ],
    signal,
  });
  const missing = page.items.filter((row) => !returnCurrency(row));
  if (!missing.length) return { ...page, saleCurrencyError: null as string | null };
  const ids = missing.flatMap((row) =>
    typeof row['sale_id'] === 'string' && row['sale_id'] ? [row['sale_id']] : [],
  );
  let sales: readonly ErpRecord[] = [];
  let saleCurrencyError: string | null = null;
  if (mayReadSales && ids.length) {
    try {
      sales = await fetchEntitiesById('Sale', ids, signal, ['id', 'currency']);
    } catch (err) {
      if (signal.aborted) throw err;
      saleCurrencyError =
        err instanceof Error && err.message ? err.message : 'Could not load sale currencies.';
    }
  }
  const saleCurrencies = new Map(sales.map((sale) => [sale.id, returnCurrency(sale) || currency]));
  return {
    ...page,
    saleCurrencyError,
    items: page.items.map((row) => {
      if (returnCurrency(row)) return row;
      const id = row['sale_id'];
      const code = typeof id === 'string' && id ? saleCurrencies.get(id) : currency;
      return code ? { ...row, currency: code } : row;
    }),
  };
}

/**
 * `/erp/returns`: the returns hub (linear-erp `RmaHub` and `ReturnsCrossLinks`):
 * RMA requests on a board whose moves are submit, approve, and reject (a card
 * opens the request, to receive and settle it); refunds
 * given at the till by how they were paid back; and each return linked to its
 * sale, that sale's invoice (whose page lists its credit notes), and the customer.
 */
export default function ReturnsHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const enabled = useErpBootstrap().data?.enabledModules;
  const rmaOn = areBackendCodesEnabled(['rma'], enabled) && can('rma_requests:view');
  const refundsOn = areBackendCodesEnabled(['returns'], enabled) && can('returns:view');
  // Listing and settling refunds a terminal or gateway still owes is a till
  // manager's job: the server asks for sales:void on both, and lists the whole
  // company's, so not to somebody held to some branches.
  const companyWide = useOwnBranches().length === 0;
  const settleOn = refundsOn && companyWide && can('sales:void');
  const [span, setSpan] = useScreenPref<Span>('window', '30', { allowed: SPAN_VALUES });
  const [showVoided, setShowVoided] = useScreenPref<boolean>('showVoided', true);
  const [selectedCurrency, setSelectedCurrency] = useState<string | null>(null);
  const [methodFilter, setMethodFilter] = useState('');
  const [newRmaOpen, setNewRmaOpen] = useState(false);
  const today = localIsoDay();
  const from = addDays(today, -(Number(span) - 1));
  const windowLabel = dayRangeLabel(from, today);
  const wider = widerWindow(span, SPAN_VALUES);

  const board = useErpResource(rmaOn ? 'entity:RmaRequest:returns-hub-board' : null, loadRmaBoard);
  const mayReadSales = can('sales:view');
  const refunds = useErpResource(
    refundsOn ? `entity:Return:returns-hub:${from}:${mayReadSales}:${currency ?? ''}` : null,
    (signal) => loadRefunds(from, signal, mayReadSales, currency),
  );
  const returnMetrics = useErpResource(
    refundsOn ? `fn:getReturnMetrics:returns-hub:${from}` : null,
    (signal) =>
      callErpFunction<{
        total_count?: number;
        total_amount?: number;
        amounts_by_currency?: Record<string, number>;
        window?: ReturnWindowTotals;
      }>('getReturnMetrics', { from: localDayStart(from) }, signal),
  );
  const pendingRefunds = useErpResource(
    settleOn ? 'fn:listPendingRefunds:returns-hub' : null,
    loadPendingRefunds,
  );

  // The figures total every return in the window on the server; the rows read
  // (the latest REFUND_SAMPLE) stand in until those totals arrive.
  const { groups, voided } = useMemo(
    () =>
      refundGroups(
        refunds.data?.items ?? [],
        returnMetrics.data?.window,
        currency,
        returnMetrics.data?.amounts_by_currency,
        Boolean(refunds.data?.saleCurrencyError),
      ),
    [refunds.data, returnMetrics.data, currency],
  );
  const selected =
    (selectedCurrency === null
      ? groups.find((group) => group.currency !== '')
      : groups.find((group) => group.currency === selectedCurrency)) ?? groups[0];
  const summary = selected?.summary ?? {
    ...summarizeRefunds([]),
    sampled: !returnMetrics.data?.window?.by_currency,
  };
  const activeCurrency = selected?.currency ?? currency;
  const money = (value: number) =>
    activeCurrency ? formatMoney(value, activeCurrency) : `${value} (currency unavailable)`;
  const allTime = Object.entries(returnMetrics.data?.amounts_by_currency ?? {});
  const allTimeHint = allTime.length
    ? allTime.map(([code, amount]) => formatMoney(amount, code)).join(' · ')
    : formatMoney(returnMetrics.data?.total_amount ?? 0, currency);
  const method = summary.byMethod.some((row) => row.method === methodFilter) ? methodFilter : '';
  const visibleRows =
    groups.length > 1
      ? (refunds.data?.items ?? []).filter((row) => returnCurrency(row) === activeCurrency)
      : (refunds.data?.items ?? []);
  const limited = (refunds.data?.total ?? 0) > (refunds.data?.items.length ?? 0);
  const sampleHint = summary.sampled && limited ? ' · Latest records only' : '';
  const totals = board.data?.totals ?? {};
  const rmaFigures = rmaOn && board.data !== undefined;
  const refundFigures =
    refundsOn && (refunds.data !== undefined || returnMetrics.data?.window !== undefined);
  const refundsFailed = Boolean(refunds.error) && !refunds.data;
  const figuresLoading =
    (rmaOn && !board.data && !board.error) || (refundsOn && !refundFigures && !refunds.error);

  return (
    <ErpPage
      size="large"
      icon={RotateCcwIcon}
      eyebrow="Returns"
      title="Returns"
      description="Return authorizations waiting for review, refunds given at the till, and where each return came from."
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'rma.eligibility_policy',
              title: 'RMA eligibility policy',
            }}
          >
            Return policy flow
          </LogicFlowButton>
          <RecordAutomationBar entity="RmaRequest" />
          <RefreshButton
            loading={
              board.loading || refunds.loading || returnMetrics.loading || pendingRefunds.loading
            }
            disabled={!rmaOn && !refundsOn}
            updatedAt={[
              ...(rmaOn ? [board.updatedAt] : []),
              ...(refundsOn ? [refunds.updatedAt, returnMetrics.updatedAt] : []),
            ]}
            onClick={() => {
              board.reload();
              refunds.reload();
              returnMetrics.reload();
              pendingRefunds.reload();
            }}
          />
          {rmaOn && can('rma_requests:create') && (
            <NewButton noun="RMA request" onClick={() => setNewRmaOpen(true)} />
          )}
        </>
      }
    >
      <ErpStack tight>
        {refundsOn && (
          <ErpToolbar
            label="Returns view"
            start={
              <>
                <Segments<Span> label="Window" value={span} onChange={setSpan} options={SPANS} />
                {groups.length > 1 && (
                  <select
                    aria-label="Refund currency"
                    className={cn(INPUT_CLS, 'w-auto max-w-full')}
                    value={activeCurrency}
                    onChange={(event) => {
                      setSelectedCurrency(event.target.value);
                      setMethodFilter('');
                    }}
                  >
                    {groups.map((group) => (
                      <option key={group.currency} value={group.currency}>
                        {group.currency || 'Currency unavailable'}
                      </option>
                    ))}
                  </select>
                )}
              </>
            }
          />
        )}
        <StudioQuickActions
          label="Returns quick actions"
          actions={
            [
              ...(can('sale:create')
                ? [
                    {
                      id: 'till',
                      label: 'Return at till',
                      icon: ShoppingCartIcon,
                      to: erpModulePath('pos', 'sell'),
                      primary: true,
                    },
                  ]
                : []),
              ...(refundsOn
                ? [
                    {
                      id: 'refunds',
                      label: 'Return orders',
                      icon: ReceiptIcon,
                      to: erpModulePath('returns', 'refunds'),
                    },
                  ]
                : []),
              ...(rmaOn
                ? [{ id: 'rma', label: 'RMA requests', icon: ClipboardListIcon, to: RMA_REQUESTS }]
                : []),
              ...(rmaOn && can('rma_requests:create')
                ? [
                    {
                      id: 'new-rma',
                      label: 'New RMA',
                      icon: PackageXIcon,
                      onClick: () => setNewRmaOpen(true),
                    },
                  ]
                : []),
            ] satisfies StudioQuickAction[]
          }
        />

        {figuresLoading ? (
          <KpiStripSkeleton count={5} />
        ) : (
          (rmaFigures || refundFigures) && (
            <KpiStrip label="Returns figures" busy={board.loading || refunds.loading}>
              {rmaFigures && (
                <StatTile
                  label="Waiting for review"
                  value={formatCount(totals['submitted'] ?? 0)}
                  hint={countOf(totals['draft'] ?? 0, 'draft')}
                  icon={ClipboardListIcon}
                  tone={(totals['submitted'] ?? 0) > 0 ? 'warn' : 'neutral'}
                  to={`${RMA_REQUESTS}?status=submitted`}
                />
              )}
              {rmaFigures && (
                <StatTile
                  label="Goods on the way"
                  value={formatCount(totals['approved'] ?? 0)}
                  hint={`${formatCount(totals['received'] ?? 0)} arrived, to settle`}
                  icon={PackageXIcon}
                  to={`${RMA_REQUESTS}?status=approved`}
                />
              )}
              {refundFigures && (
                <StatTile
                  label="Refunded"
                  value={money(summary.refunded)}
                  hint={`${countOf(summary.count, 'return')} · ${windowLabel}${sampleHint}`}
                  icon={CoinsIcon}
                  to={erpModulePath('returns', 'refunds')}
                />
              )}
              {refundFigures && (
                <StatTile
                  label="Restocking fees"
                  value={money(summary.restockingFees)}
                  hint={`${windowLabel}${sampleHint}`}
                  icon={ReceiptIcon}
                />
              )}
              {refundFigures && (
                <StatTile
                  label="Voided returns"
                  value={formatCount(voided)}
                  hint={
                    returnMetrics.data?.window?.voided === undefined && limited
                      ? 'Latest records only'
                      : undefined
                  }
                  icon={BanIcon}
                  tone={voided > 0 ? 'warn' : 'neutral'}
                />
              )}
              {refundsOn && (returnMetrics.data || returnMetrics.error) && (
                <StatTile
                  label="All-time returns"
                  value={
                    returnMetrics.data ? formatCount(returnMetrics.data.total_count ?? 0) : '—'
                  }
                  hint={returnMetrics.data ? allTimeHint : 'Could not load'}
                  icon={RotateCcwIcon}
                />
              )}
            </KpiStrip>
          )
        )}

        {settleOn && (
          <PendingRefundsSection
            data={pendingRefunds.data}
            error={pendingRefunds.error}
            onRetry={pendingRefunds.reload}
            currency={currency}
            onSettled={() => {
              pendingRefunds.reload();
              refunds.reload();
              returnMetrics.reload();
            }}
          />
        )}

        {rmaOn &&
          board.error &&
          (board.data ? (
            <RefreshFailed quiet what="RMA requests" error={board.error} onRetry={board.reload} />
          ) : (
            <LoadFailed
              title="Could not load RMA requests."
              error={board.error}
              onRetry={board.reload}
            />
          ))}
        {rmaOn && (board.data || !board.error) && (
          <RmaBoardSection data={board.data} loading={board.loading && !board.data} />
        )}

        {refundsOn &&
          refunds.error &&
          (refundsFailed ? (
            <LoadFailed
              title="Could not load returns."
              error={refunds.error}
              onRetry={refunds.reload}
            />
          ) : (
            <RefreshFailed quiet what="returns" error={refunds.error} onRetry={refunds.reload} />
          ))}
        {refundsOn && !refundsFailed && refunds.data?.saleCurrencyError && (
          <RefreshFailed
            quiet
            what="sale currencies (returns with unknown currency are listed separately)"
            error={refunds.data.saleCurrencyError}
            onRetry={refunds.reload}
          />
        )}
        {refundsOn && !refundsFailed && (
          <ErpColumns template="minmax(0, 3fr) minmax(0, 2fr)">
            <LatestReturnsSection
              key={`${from}:${activeCurrency}`}
              rows={visibleRows}
              unknownCurrency={groups.length > 1 || Boolean(refunds.data?.saleCurrencyError)}
              count={groups.length > 1 ? visibleRows.length : refunds.data?.total}
              limited={limited}
              method={method}
              onClearMethod={() => setMethodFilter('')}
              loading={refunds.loading && !refunds.data}
              money={money}
              showVoided={showVoided}
              onShowVoided={setShowVoided}
              onWiden={wider ? () => setSpan(wider) : undefined}
              resetKeys={[from]}
            />
            <ErpSection
              title="Paid back as"
              actions={
                summary.byMethod.length > 0 && (
                  <select
                    className={cn(INPUT_CLS, 'w-auto max-w-full')}
                    aria-label="Filter latest returns by payback method"
                    value={method}
                    onChange={(event) => setMethodFilter(event.target.value)}
                  >
                    <option value="">All methods</option>
                    {summary.byMethod.map((row) => (
                      <option key={row.method} value={row.method}>
                        {methodLabel(row.method)}
                      </option>
                    ))}
                  </select>
                )
              }
              icon={WalletIcon}
              count={refunds.data ? summary.byMethod.length : undefined}
              resetKeys={[from]}
              padded
            >
              {refunds.loading && !refunds.data ? (
                <Skeleton className="h-24" ariaLabel="Loading refunds by payback method" />
              ) : summary.byMethod.length === 0 ? (
                <EmptyState
                  className="py-3"
                  icon={<WalletIcon />}
                  title={
                    summary.sampled && limited
                      ? 'No refunds in the loaded records'
                      : 'No refunds in this window'
                  }
                />
              ) : (
                <BreakdownList
                  label="Refunds by payback method"
                  rows={summary.byMethod.map((row) => ({
                    key: row.method,
                    name: methodLabel(row.method),
                    detail: countOf(row.count, 'return'),
                    value: money(row.amount),
                    share: summary.refunded > 0 ? row.amount / summary.refunded : 0,
                  }))}
                />
              )}
              {summary.sampled && limited && (
                <p className={cn(chromeText.xs, 'mt-2 text-ink3')}>
                  {`From the latest ${formatCount(refunds.data?.items.length ?? 0)} returns in the window.`}
                </p>
              )}
            </ErpSection>
          </ErpColumns>
        )}

        {!rmaOn && !refundsOn && (
          <EmptyState
            className="py-10"
            icon={<RotateCcwIcon />}
            title="Nothing to show"
            hint="Returns need the returns or RMA module and access to them."
          />
        )}
      </ErpStack>
      {newRmaOpen && <NewRmaDialog open onClose={() => setNewRmaOpen(false)} />}
    </ErpPage>
  );
}
