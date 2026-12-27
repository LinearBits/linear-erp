import { useEffect, useMemo } from 'react';
import { ReceiptIcon } from 'lucide-react';
import { chromeText, cn, Pager } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatDate, formatDateTime, formatMoney, formatTime, showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { Timestamp } from '@erp/components/Timestamp';
import { useListCursor } from '@erp/components/pageKeys';
import { ReceiptSheet, saleStatusOption, tenderLabel } from '../components/ReceiptSheet';
import { SalesFigures } from '../components/SalesFigures';
import { businessDay } from '../lib/endOfDay';
import { loadPages } from '../lib/loadPages';
import {
  isSalesPeriod,
  periodWindow,
  saleDateFilter,
  SALES_PERIODS,
  summarizeSales,
  type SalesPeriod,
} from '../lib/salesLedger';
import { salesSurface } from '../lib/surfaces';

const PAGE_SIZE = 25;
const STATUS_TABS = ['', 'completed', 'partially_refunded', 'refunded', 'voided'] as const;
const LIST_FIELDS = [
  'id',
  'sale_number',
  'invoice_number',
  'sale_date',
  'customer_id',
  'customer_name',
  'cashier_name',
  'payment_method',
  'total',
  'currency',
  'status',
];

/**
 * `/erp/pos/sales`: every sale rung up on a till (linear-erp `POSSales`), by
 * company day, with the window's takings and payment split on top. A sale
 * opens as its receipt, with the printed copy and a void.
 */
export default function SalesLedgerPage() {
  const currency = useErpCurrency();
  const zone = useErpCompany()?.timezone;
  const [rawPeriod, setPeriod] = useQueryParam('period', '');
  const [status, setStatus] = useQueryParam('status', '');
  const [search, setSearch, applied] = useQueryText('q', { resets: ['page'] });
  const [pageParam, setPage] = useQueryParam('page', '');
  const [recordId, setRecord] = useQueryParam('record', '');
  const q = applied.trim();
  const page = Math.max(0, Number(pageParam) || 0);
  // A link to one sale (`?record=`) opens on all time, so the sale is in the list.
  const period: SalesPeriod = isSalesPeriod(rawPeriod)
    ? rawPeriod
    : recordId || q
      ? 'all'
      : 'today';
  const today = businessDay(new Date(), zone);
  const span = useMemo(() => periodWindow(period, today, zone), [period, today, zone]);
  const money = (value: unknown, row?: ErpRecord) =>
    formatMoney(
      Number(value) || 0,
      typeof row?.['currency'] === 'string' && row['currency'] ? row['currency'] : currency,
    );

  const figures = useErpResource(
    span ? `entity:Sale:ledger-figures:${span.from}` : null,
    async (signal) => {
      const [standing, voided] = await Promise.all([
        loadPages(
          'Sale',
          {
            filter: {
              ...saleDateFilter(span),
              status: { $in: ['completed', 'partially_refunded'] },
            },
            sort: '-sale_date',
            fields: ['id', 'total', 'status', 'payment_method', 'raw_payload'],
          },
          signal,
        ),
        listEntities('Sale', {
          filter: { ...saleDateFilter(span), status: 'voided' },
          size: 1,
          fields: ['id'],
          signal,
        }),
      ]);
      return {
        summary: summarizeSales(standing.rows),
        capped: standing.capped,
        voided: voided.total,
      };
    },
  );

  const filter = { ...saleDateFilter(span), ...(status ? { status } : {}) };
  const list = useErpResource(
    `entity:Sale:ledger:${JSON.stringify(filter)}:${q}:${page}`,
    (signal) =>
      listEntities('Sale', {
        filter,
        q: q || undefined,
        searchFields: salesSurface.searchFields,
        sort: '-sale_date',
        page: page + 1,
        size: PAGE_SIZE,
        fields: LIST_FIELDS,
        signal,
      }),
  );
  const rows = useMemo(() => list.data?.items ?? [], [list.data]);
  const pageCount = Math.ceil((list.data?.total ?? 0) / PAGE_SIZE);
  // A page past the end (a stale link, or sales voided since) lands on the last page that has rows.
  useEffect(() => {
    if (list.data && pageCount > 0 && page > pageCount - 1) {
      setPage(pageCount > 1 ? String(pageCount - 1) : null);
    }
  }, [list.data, pageCount, page, setPage]);
  const oneDay = period === 'today';
  const filtered = q !== '' || status !== '';
  const keyOf = (r: ErpRecord, i = 0) => String(r.id ?? i);
  const openSale = (r: ErpRecord) => setRecord(String(r.id ?? ''));
  const cursor = useListCursor(rows, keyOf, { onOpen: openSale, enabled: !recordId });
  const clearFilters = () => {
    setSearch('');
    setStatus(null);
    setPage(null);
  };

  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'sale_number',
      header: 'Sale',
      render: (r) => <span className="font-mono text-ink">{String(r['sale_number'] ?? '—')}</span>,
    },
    {
      key: 'sale_date',
      header: oneDay ? 'Time' : 'Date',
      render: (r) =>
        !formatDateTime(r['sale_date']) ? (
          '—'
        ) : oneDay ? (
          <Timestamp value={r['sale_date']} show="time" timeZone={zone} />
        ) : (
          <Timestamp value={r['sale_date']} timeZone={zone} />
        ),
    },
    {
      key: 'customer_name',
      header: 'Customer',
      render: (r) => String(r['customer_name'] ?? '') || 'Walk-in',
    },
    {
      key: 'cashier_name',
      header: 'Cashier',
      render: (r) => String(r['cashier_name'] ?? '') || '—',
    },
    { key: 'payment_method', header: 'Paid by', render: (r) => tenderLabel(r['payment_method']) },
    { key: 'total', header: 'Total', align: 'right', render: (r) => money(r['total'], r) },
    {
      key: 'status',
      header: 'Status',
      render: (r) => <StatusChip option={saleStatusOption(r['status'])} />,
    },
  ];

  return (
    <ErpPage
      size="large"
      icon={ReceiptIcon}
      eyebrow="Point of sale"
      title="Sales"
      description="Every sale rung up on a till, by company day. Open one for its receipt; a completed sale with no returns can be voided."
      actions={
        <>
          <ReportCsvButton
            title="Till sales"
            label="Export"
            disabled={rows.length === 0}
            header={[
              'Sale',
              'Date',
              'Customer',
              'Cashier',
              'Paid by',
              'Total',
              'Currency',
              'Status',
            ]}
            rows={() =>
              rows.map((r) => [
                String(r['sale_number'] ?? ''),
                String(r['sale_date'] ?? ''),
                String(r['customer_name'] ?? ''),
                String(r['cashier_name'] ?? ''),
                tenderLabel(r['payment_method']),
                Number(r['total']) || 0,
                String(r['currency'] ?? currency ?? ''),
                saleStatusOption(r['status']).label,
              ])
            }
          />
          <RecordAutomationBar entity="Sale" />
          <RefreshButton
            loading={list.loading || figures.loading}
            onClick={() => {
              list.reload();
              figures.reload();
            }}
            updatedAt={span ? [list.updatedAt, figures.updatedAt] : list.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Sales period"
          print="params"
          start={
            <Segments<SalesPeriod>
              label="Period"
              value={period}
              onChange={(next) => {
                setPeriod(next);
                setPage(null);
              }}
              options={SALES_PERIODS}
            />
          }
          end={
            oneDay && (
              <span className={cn(chromeText.xs, 'text-ink3')}>
                {`Today is ${formatDate(today)} in the company’s time zone${zone ? ` (${zone})` : ''}; ${formatTime(new Date())} here.`}
              </span>
            )
          }
        />

        {span && <SalesFigures figures={figures} currency={currency} period={period} />}

        <ErpStack tight>
          <ErpToolbar
            label="Sales filters"
            print="params"
            sticky
            start={
              <>
                <SearchField
                  label="Search sales"
                  printLabel="Search"
                  placeholder="Sale, invoice, customer, cashier"
                  value={search}
                  onChange={setSearch}
                  slashFocus
                  className="w-full max-w-xs"
                />
                <Segments<string>
                  label="Status"
                  value={status}
                  onChange={(next) => {
                    setStatus(next);
                    setPage(null);
                  }}
                  options={STATUS_TABS.map((value) => ({
                    value,
                    label: value ? saleStatusOption(value).label : 'All',
                  }))}
                />
              </>
            }
            end={
              list.data && (
                <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')} aria-live="polite">
                  {showingOf(rows.length, list.data.total, 'sale')}
                </span>
              )
            }
          />

          {list.error && (
            <LoadFailed title="Could not load sales." error={list.error} onRetry={list.reload} />
          )}
          <ErpSection
            id="till-sales"
            title="Till sales"
            icon={ReceiptIcon}
            count={list.data?.total}
            landmark
            resetKeys={[period, status, q, page]}
          >
            <DataTable
              label="Till sales"
              columns={columns}
              rows={rows}
              rowKey={keyOf}
              loading={list.loading}
              failed={list.error !== null}
              activeKey={cursor.activeKey}
              onRowActivate={openSale}
              empty={
                filtered
                  ? noMatchesEmpty({
                      query: q,
                      hint: 'Try another search or status.',
                      onClear: clearFilters,
                    })
                  : {
                      icon: <ReceiptIcon />,
                      title: period === 'today' ? 'No sales yet today' : 'No sales in this period',
                      hint: 'Sales rung up on a till appear here as they complete.',
                    }
              }
            />
          </ErpSection>
          {pageCount > 1 && (
            <Pager
              page={Math.min(page, pageCount - 1)}
              pageCount={pageCount}
              onPageChange={(next) => setPage(next ? String(next) : null)}
              label="Sales pages"
            />
          )}
        </ErpStack>
      </ErpStack>
      {recordId && (
        <ReceiptSheet
          key={recordId}
          saleId={recordId}
          currency={currency}
          onClose={() => setRecord(null)}
        />
      )}
    </ErpPage>
  );
}
