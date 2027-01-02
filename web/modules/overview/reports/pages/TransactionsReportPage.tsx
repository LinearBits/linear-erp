import { useMemo, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { BookOpenTextIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayRangeLabel } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpColumns, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ScheduleReportLink } from '@erp/components/ScheduleReportLink';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { loadAccountRows } from '../lib/data';
import {
  accountNamesFrom,
  accountText,
  filterLines,
  lineSortOf,
  shapeTransactions,
  sortLines,
  typeLabel,
  type AccountName,
  type RawTransactionReport,
} from '../lib/transactions';
import { EmptyPanel, ReportLoading } from '../components/ReportParts';
import { ReportRangeBar } from '../components/ReportRangeBar';
import { useReportRange } from '../hooks/useReportParams';
import { CLEAR_LEDGER_FILTERS, type LedgerFilter } from './LedgerLines';
import { LEDGER_COLUMNS, TransactionsBody } from './TransactionsBody';

const PAGE_RESET = { page: null } as const;

function useAccountNames(): ReadonlyMap<string, AccountName> {
  const { data } = useErpResource('reports:transactions:accounts', loadAccountRows);
  return useMemo(() => accountNamesFrom(data ?? []), [data]);
}

/**
 * `/erp/reports/transactions`: every ledger line posted in a range (linear-erp
 * Reports hub "Transactions" tab), with totals, a balance check, what posted
 * them, the busiest accounts, and the lines themselves.
 */
export default function TransactionsReportPage() {
  const rangeState = useReportRange({ onRange: CLEAR_LEDGER_FILTERS, onApply: PAGE_RESET });
  const { params, update, reportWindow } = rangeState;
  const [query, setQuery] = useQueryText('q');
  const currency = useErpCurrency();
  const names = useAccountNames();
  const resource = useErpResource(
    reportWindow ? `reports:transactions:${reportWindow.from}:${reportWindow.to}` : null,
    (signal) =>
      callErpFunction<RawTransactionReport>(
        'getTransactionReport',
        { date_from: reportWindow?.from, date_to: reportWindow?.to },
        signal,
      ),
  );
  const view = useMemo(
    () =>
      resource.data && reportWindow
        ? shapeTransactions(resource.data, reportWindow, currency)
        : null,
    [resource.data, reportWindow, currency],
  );
  const side = params.get('side');
  const filter = useMemo<LedgerFilter>(
    () => ({
      account: params.get('account') ?? '',
      type: params.get('type') ?? '',
      side: side === 'debit' || side === 'credit' ? side : '',
      journal: params.get('journal') ?? '',
      differencesOnly: params.get('differences') === '1' && !view?.incomplete,
      q: query,
      page: Math.max(0, Math.floor(Number(params.get('page')) || 1) - 1),
      sort: lineSortOf(params.get('sort')),
    }),
    [params, query, side, view?.incomplete],
  );
  const matches = useMemo(
    () => (view ? sortLines(filterLines(view.lines, filter, view.differences), filter.sort) : []),
    [view, filter],
  );

  let body: ReactNode;
  if (!reportWindow) {
    body = (
      <EmptyPanel
        icon={<BookOpenTextIcon />}
        title="Pick a range to run the report"
        hint="Choose a preset above, or enter both days of a custom range and run it."
      />
    );
  } else if (view) {
    body = (
      <TransactionsBody
        view={view}
        names={names}
        currency={currency}
        reportWindow={reportWindow}
        filter={filter}
        matches={matches}
        setFilter={update}
        setQuery={setQuery}
      />
    );
  } else if (resource.error) {
    body = (
      <LoadFailed
        title="The report could not run"
        error={resource.error}
        onRetry={resource.reload}
      />
    );
  } else {
    body = (
      <ReportLoading label="Reading the ledger" tiles={4}>
        <ErpColumns template={LEDGER_COLUMNS}>
          <Skeleton className="h-60" />
          <Skeleton className="h-60" />
        </ErpColumns>
        <Skeleton className="h-72" />
      </ReportLoading>
    );
  }

  return (
    <ErpPage
      size="large"
      icon={BookOpenTextIcon}
      eyebrow="Reports"
      title="Transactions"
      description="Every debit and credit posted in a range: totals and a balance check, what posted them, the busiest accounts, and each line with its journal."
      actions={
        <>
          <ReportCsvButton
            title={
              reportWindow
                ? `Transactions ${reportWindow.from} to ${reportWindow.to}`
                : 'Transactions'
            }
            header={['Date', 'Reference', 'Account', 'Description', 'Posted by', 'Debit', 'Credit']}
            rows={() =>
              matches.map((line) => [
                line.date,
                line.reference,
                line.accountId ? accountText(names, line.accountId) : '',
                line.description,
                typeLabel(line.type),
                line.debit || '',
                line.credit || '',
              ])
            }
            disabled={matches.length === 0}
          />
          <ScheduleReportLink report="transaction_report" />
          <RefreshButton
            loading={resource.loading}
            disabled={!reportWindow}
            onClick={resource.reload}
            updatedAt={resource.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <ReportRangeBar
          state={rangeState}
          end={
            view && (
              <>
                <Chip tone="muted">{dayRangeLabel(view.from, view.to)}</Chip>
                <Link
                  to={erpModulePath('finance', 'ledger')}
                  className={cn(chromeText.xs, focusRing, 'text-[var(--eh-ink)] hover:underline')}
                >
                  General ledger
                </Link>
              </>
            )
          }
        />
        {view && resource.lastError && (
          <RefreshFailed
            quiet
            what="the ledger lines"
            error={resource.lastError}
            onRetry={resource.reload}
          />
        )}
        {body}
      </ErpStack>
    </ErpPage>
  );
}
