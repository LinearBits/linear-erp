import { useEffect, useMemo, useRef, useState } from 'react';
import { DownloadIcon, ReceiptIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, Pager, TextInput, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { csvFileName, toCsv } from '@erp/kit/csv';
import { formatDate, formatDateTime, formatMoney, formatTime, showingOf } from '@erp/kit/format';
import { saveBlob } from '@erp-platform/api/attachments';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefPicker } from '@erp/components/RefPicker';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { Timestamp } from '@erp/components/Timestamp';
import { useListCursor } from '@erp/components/pageKeys';
import { ReceiptSheet, saleStatusOption, tenderLabel } from '../components/ReceiptSheet';
import { SalesFigures } from '../components/SalesFigures';
import { businessDay } from '../lib/endOfDay';
import { loadPages } from '../lib/loadPages';
import {
  companyDateRange,
  isSalesPeriod,
  ledgerScope,
  periodWindow,
  SALES_PERIODS,
  summarizeSales,
  type SalesPeriod,
} from '../lib/salesLedger';
import { salesSurface } from '../lib/surfaces';

const PAGE_SIZE = 25;
type LedgerPeriod = SalesPeriod | 'custom';
const PERIODS = [...SALES_PERIODS, { value: 'custom', label: 'Custom dates' }] as const;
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
  const toast = useToast();
  const currency = useErpCurrency();
  const zone = useErpCompany()?.timezone;
  const [exporting, setExporting] = useState(false);
  const exportingRef = useRef(false);
  const [rawPeriod, setPeriod] = useQueryParam('period', '');
  const [from, setFrom] = useQueryParam('from', '');
  const [to, setTo] = useQueryParam('to', '');
  const [register, setRegister] = useQueryParam('register', '');
  const [cashier, setCashier] = useQueryParam('cashier', '');
  const [status, setStatus] = useQueryParam<string>('status', '', { allowed: STATUS_TABS });
  const [search, setSearch, applied] = useQueryText('q', { resets: ['page'] });
  const [pageParam, setPage] = useQueryParam('page', '');
  const [recordId, setRecord] = useQueryParam('record', '');
  const q = applied.trim();
  const page =
    /^\d+$/.test(pageParam) && Number.isSafeInteger(Number(pageParam)) ? Number(pageParam) : 0;
  // A link to one sale (`?record=`) opens on all time, so the sale is in the list.
  const period: LedgerPeriod =
    rawPeriod === 'custom' || (!rawPeriod && (from || to))
      ? 'custom'
      : isSalesPeriod(rawPeriod)
        ? rawPeriod
        : recordId || q
          ? 'all'
          : 'today';
  const today = businessDay(new Date(), zone);
  const span = useMemo(
    () =>
      period === 'custom' ? companyDateRange(from, to, zone) : periodWindow(period, today, zone),
    [period, today, zone, from, to],
  );
  const invalidDates = period === 'custom' && !span;
  const scope = ledgerScope(span, register, cashier);
  const scopeQuery = new URLSearchParams({ period });
  if (period === 'custom') {
    scopeQuery.set('from', from);
    scopeQuery.set('to', to);
  }
  if (register) scopeQuery.set('register', register);
  if (cashier) scopeQuery.set('cashier', cashier);
  const changePeriod = (next: LedgerPeriod) => {
    if (next === 'custom') {
      setPeriod(next, { resets: ['page'] });
      setFrom(span?.fromDay ?? today);
      setTo(span?.toDay ?? today);
    } else {
      setPeriod(next, { resets: ['page', 'from', 'to'] });
    }
  };
  const money = (value: unknown, row?: ErpRecord) =>
    formatMoney(
      Number(value) || 0,
      typeof row?.['currency'] === 'string' && row['currency'] ? row['currency'] : currency,
    );

  const figures = useErpResource(
    span ? `entity:Sale:ledger-figures:${JSON.stringify(scope)}` : null,
    async (signal) => {
      const [standing, voided] = await Promise.all([
        loadPages(
          'Sale',
          {
            filter: {
              ...scope,
              status: { $in: ['completed', 'partially_refunded'] },
            },
            sort: '-sale_date',
            fields: ['id', 'total', 'status', 'payment_method', 'raw_payload'],
          },
          signal,
        ),
        listEntities('Sale', {
          filter: { ...scope, status: 'voided' },
          size: 1,
          fields: ['id'],
          signal,
        }),
      ]);
      return {
        summary: summarizeSales(standing.rows, currency),
        capped: standing.capped,
        voided: voided.total,
      };
    },
  );

  const filter = { ...scope, ...(status ? { status } : {}) };
  const list = useErpResource(
    invalidDates ? null : `entity:Sale:ledger:${JSON.stringify(filter)}:${q}:${page}`,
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
    if (list.data && page > 0 && page >= pageCount) {
      setPage(pageCount > 1 ? String(pageCount - 1) : null);
    }
  }, [list.data, pageCount, page, setPage]);
  const oneDay = span !== null && span.fromDay === span.toDay;
  const filtered = Boolean(q || status || register || cashier);
  const keyOf = (r: ErpRecord, i = 0) => String(r.id ?? i);
  const openSale = (r: ErpRecord) => setRecord(String(r.id ?? ''));
  const cursor = useListCursor(rows, keyOf, { onOpen: openSale, enabled: !recordId });
  const clearFilters = () => {
    setSearch('');
    setStatus(null, { resets: ['page', 'register', 'cashier'] });
  };

  const exportSalesCsv = async () => {
    if (exportingRef.current || invalidDates || list.loading || Boolean(list.error)) return;
    exportingRef.current = true;
    setExporting(true);
    try {
      const result = await loadPages(
        'Sale',
        {
          filter,
          q: q || undefined,
          searchFields: salesSurface.searchFields,
          sort: '-sale_date',
          fields: LIST_FIELDS,
        },
        new AbortController().signal,
      );
      const header = [
        'Sale',
        'Date',
        'Customer',
        'Cashier',
        'Paid by',
        'Total',
        'Currency',
        'Status',
      ];
      const csv = toCsv(
        header,
        result.rows.map((r) => [
          String(r['sale_number'] ?? ''),
          String(r['sale_date'] ?? ''),
          String(r['customer_name'] ?? ''),
          String(r['cashier_name'] ?? ''),
          tenderLabel(r['payment_method']),
          Number(r['total']) || 0,
          String(r['currency'] ?? currency ?? ''),
          saleStatusOption(r['status']).label,
        ]),
      );
      saveBlob(
        new Blob(['\uFEFF', csv], { type: 'text/csv;charset=utf-8' }),
        csvFileName('Till sales'),
      );
      if (result.capped) {
        toast.push(
          `Exported the latest ${result.rows.length.toLocaleString()} of ${result.total.toLocaleString()} sales. Narrow the dates or filters to export the rest.`,
          'warn',
        );
      } else {
        toast.push(
          `Exported ${result.rows.length.toLocaleString()} ${result.rows.length === 1 ? 'sale' : 'sales'}.`,
          'success',
        );
      }
    } catch {
      toast.push('Could not export sales.', 'error');
    } finally {
      exportingRef.current = false;
      setExporting(false);
    }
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
          <Btn
            variant="quiet"
            icon={<DownloadIcon className="size-3.5" />}
            loading={exporting}
            disabled={
              exporting ||
              invalidDates ||
              (list.data?.total ?? rows.length) === 0 ||
              list.loading ||
              Boolean(list.error)
            }
            aria-label="Export Till sales as CSV"
            onClick={() => void exportSalesCsv()}
          >
            Export
          </Btn>
          <RecordAutomationBar entity="Sale" />
          <RefreshButton
            loading={list.loading || figures.loading}
            onClick={() => {
              if (!invalidDates) list.reload();
              if (span) figures.reload();
            }}
            updatedAt={span ? [list.updatedAt, figures.updatedAt] : list.updatedAt}
          />
        </>
      }
    >
      <ErpStack tight>
        <ErpToolbar
          label="Sales period"
          print="params"
          start={
            <>
              <Segments<LedgerPeriod>
                label="Period"
                value={period}
                onChange={changePeriod}
                options={PERIODS}
              />
              {period === 'custom' && (
                <>
                  <Field label="From" dense className="w-44">
                    <TextInput
                      type="date"
                      value={from}
                      onChange={(e) => setFrom(e.target.value, { resets: ['page'] })}
                    />
                  </Field>
                  <Field label="Through" dense className="w-44">
                    <TextInput
                      type="date"
                      value={to}
                      onChange={(e) => setTo(e.target.value, { resets: ['page'] })}
                    />
                  </Field>
                </>
              )}
            </>
          }
          end={
            period === 'today' && (
              <span className={cn(chromeText.xs, 'text-ink3')}>
                {`Today is ${formatDate(today)} in the company’s time zone${zone ? ` (${zone})` : ''}; ${formatTime(new Date())} here.`}
              </span>
            )
          }
        />

        {span && (
          <SalesFigures figures={figures} currency={currency} scope={scopeQuery.toString()} />
        )}

        <ErpStack tight>
          <ErpToolbar
            label="Sales filters"
            print="params"
            sticky
            start={
              <>
                <Field label="Register" dense className="w-48">
                  <RefPicker
                    name="register"
                    entity="Register"
                    label="Register"
                    value={register}
                    placeholder="All registers"
                    allowCreate={false}
                    onChange={(id) => setRegister(id, { resets: ['page'] })}
                  />
                </Field>
                <Field label="Cashier" dense className="w-48">
                  <RefPicker
                    name="cashier"
                    entity="Employee"
                    label="Cashier"
                    value={cashier}
                    placeholder="All cashiers"
                    allowCreate={false}
                    onChange={(id) => setCashier(id, { resets: ['page'] })}
                  />
                </Field>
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
                  onChange={(next) => setStatus(next, { resets: ['page'] })}
                  options={STATUS_TABS.map((value) => ({
                    value,
                    label: value ? saleStatusOption(value).label : 'All',
                  }))}
                />
              </>
            }
            end={
              <>
                {filtered &&
                  (invalidDates || !list.data || list.loading || rows.length > 0 || list.error) && (
                    <Btn variant="quiet" onClick={clearFilters}>
                      Clear filters
                    </Btn>
                  )}
                {list.data && (
                  <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')} aria-live="polite">
                    {showingOf(rows.length, list.data.total, 'sale')}
                  </span>
                )}
              </>
            }
          />

          {invalidDates && (
            <p role="alert" className={cn(chromeText.sm, 'text-bad')}>
              Choose two dates with the start on or before the end.
            </p>
          )}
          {list.error && (
            <LoadFailed title="Could not load sales." error={list.error} onRetry={list.reload} />
          )}
          {!invalidDates && (
            <ErpSection
              id="till-sales"
              title="Till sales"
              icon={ReceiptIcon}
              count={list.data?.total}
              landmark
              resetKeys={[scopeQuery.toString(), status, q, page]}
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
                        hint: 'Try another search or change the filters above.',
                        onClear: clearFilters,
                      })
                    : {
                        icon: <ReceiptIcon />,
                        title:
                          period === 'today' ? 'No sales yet today' : 'No sales in this period',
                        hint: 'Sales rung up on a till appear here as they complete.',
                      }
                }
              />
            </ErpSection>
          )}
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
