import { useDeferredValue, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  BarChart3Icon,
  BanknoteIcon,
  FileTextIcon,
  HandCoinsIcon,
  ReceiptIcon,
  UsersIcon,
  XIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { dayMediumLabel, isIsoDay } from '@erp/kit/days';
import { countOf, currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { companyDay } from '../lib/periods';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import {
  bucketCounts,
  bucketLabels,
  filterOpenItems,
  isDueWithin,
  isOverdue,
  limitsFromBucketOrder,
  openItemDueDay,
  openItemsIncomplete,
  openItemsSummary,
  partyAging,
  readOpenItems,
  type AgingReportResponse,
  type OpenItem,
  type OpenItemSide,
  type OpenItemsResponse,
  type PartyAging,
} from '../lib/aging';
import { financePath, openItemPath, recordPaymentPath } from '../lib/links';
import { LEDGER_CACHES } from '../lib/ledgerCaches';
import { OpenItemsKpis } from './OpenItemsKpis';
import { OPEN_ITEMS_COPY } from './openItemsCopy';
import { useUrlParams } from './useUrlParams';
import {
  openItemColumns,
  openItemsCsv,
  partyAgingColumns,
  partySortValue,
} from './openItemsColumns';

/** What applying a payment changes: the open items, the agings, and the ledger. */
const APPLY_INVALIDATES = [
  'fn:getOpenItems:',
  'fn:getARAgingReport:',
  'fn:getAPAgingReport:',
  'entity:Invoice:',
  'entity:Payment:',
  ...LEDGER_CACHES,
] as const;

type View = 'party' | 'items';

const VIEWS: readonly { readonly value: View; readonly label: string }[] = [
  { value: 'party', label: 'By party' },
  { value: 'items', label: 'Open items' },
];
const VIEW_VALUES = VIEWS.map((v) => v.value);
const DUE_FILTERS = [
  { value: '', label: 'Any due date' },
  { value: 'overdue', label: 'Overdue' },
  { value: 'soon', label: 'Due in 7 days' },
  { value: 'undated', label: 'No due date' },
] as const;
type DueFilter = (typeof DUE_FILTERS)[number]['value'];
const DUE_FILTER_VALUES = DUE_FILTERS.map((filter) => filter.value);
const KIND_VALUES = ['', 'documents', 'credits', 'payments'] as const;
type KindFilter = (typeof KIND_VALUES)[number];

function itemSortValue(item: OpenItem, key: string): string | number | undefined {
  switch (key) {
    case 'party':
      return item.party_name;
    case 'date':
      return item.date.slice(0, 10);
    case 'due':
      return openItemDueDay(item) ?? '';
    case 'amount':
      return item.amount;
    default:
      return undefined;
  }
}

/**
 * A side's open items (`getOpenItems`): what each party owes split by how
 * late it is, and every open document, credit note, and unapplied payment
 * with the way to settle it.
 */
export function OpenItemsView({ side }: { readonly side: OpenItemSide }) {
  const copy = OPEN_ITEMS_COPY[side];
  const toast = useToast();
  const navigate = useNavigate();
  const can = useErpCan();
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const money = (value: number) => formatMoney(value, currency);
  const [params, setParams] = useUrlParams();
  const today = companyDay(useErpCompany()?.timezone);
  const requested = params.get('as_of') ?? '';
  const history = isIsoDay(requested) && requested < today ? requested : '';
  const [viewParam] = useQueryParam<View>('view', 'party', { allowed: VIEW_VALUES });
  const [partyId, setParty] = useQueryParam('party', '');
  const [query, setQuery] = useQueryText('q');
  const [bucketParam, setBucket] = useQueryParam('bucket', '');
  const [sort, setSort] = useQueryParam('sort', '');
  const [due, setDue] = useQueryParam<DueFilter>('due', '', { allowed: DUE_FILTER_VALUES });
  const [kind, setKind] = useQueryParam<KindFilter>('kind', '', { allowed: KIND_VALUES });
  const view: View = viewParam === 'items' || partyId ? 'items' : 'party';
  const openPartyItems = (row: PartyAging) => {
    setParams({ party: row.partyId, view: 'items' }, { push: true });
  };
  const deferredQuery = useDeferredValue(query);
  const [applying, setApplying] = useState<string | null>(null);

  const openItems = useReviewResource<OpenItemsResponse>(
    `fn:getOpenItems:${side}${history ? ':' + history : ''}`,
    (signal) =>
      callErpFunction<OpenItemsResponse>(
        'getOpenItems',
        { side, ...(history ? { as_of: history } : {}) },
        signal,
      ),
  );
  const aging = useReviewResource<AgingReportResponse>(`fn:${copy.agingFn}:${history}`, (signal) =>
    callErpFunction<AgingReportResponse>(copy.agingFn, history ? { date_to: history } : {}, signal),
  );

  const asOf = openItems.data?.as_of?.slice(0, 10) || history || today;
  const items = useMemo(() => readOpenItems(openItems.data), [openItems.data]);
  const limits = useMemo(
    () => limitsFromBucketOrder(aging.data?.bucket_order),
    [aging.data?.bucket_order],
  );
  const labels = bucketLabels(limits);
  const summary = useMemo(() => openItemsSummary(items, asOf, decimals), [items, asOf, decimals]);
  const bucket =
    /^\d+$/.test(bucketParam) && Number(bucketParam) < labels.length ? Number(bucketParam) : null;

  const filteredItems = useMemo(() => {
    const byAge = filterOpenItems(items, { partyId, bucket, query: deferredQuery, limits, asOf });
    return byAge.filter((item) => {
      if (kind === 'documents' && !(item.kind === 'invoice' && item.amount > 0)) return false;
      if (kind === 'credits' && !(item.kind === 'invoice' && item.amount < 0)) return false;
      if (kind === 'payments' && item.kind !== 'payment') return false;
      if (due === 'overdue') return isOverdue(item, asOf);
      if (due === 'soon') return isDueWithin(item, asOf, 7);
      if (due === 'undated')
        return item.kind === 'invoice' && item.amount > 0 && !openItemDueDay(item);
      return true;
    });
  }, [items, partyId, bucket, deferredQuery, limits, asOf, due, kind]);
  const parties = useMemo(
    () => partyAging(filteredItems, asOf, limits, decimals),
    [filteredItems, asOf, limits, decimals],
  );
  const shownParties = useMemo(() => sortRowsBy(parties, sort, partySortValue), [parties, sort]);
  const shownItems = useMemo(
    () => sortRowsBy(filteredItems, sort, itemSortValue),
    [filteredItems, sort],
  );
  const partyCursor = useListCursor(shownParties, (row) => row.partyId || 'none', {
    enabled: view === 'party',
    onOpen: openPartyItems,
  });
  const itemCursor = useListCursor(shownItems, (item) => `${item.kind}:${item.id}`, {
    enabled: view === 'items',
    onOpen: (item) => void navigate(openItemPath(item)),
  });
  const partyName = partyId ? (items.find((i) => i.party_id === partyId)?.party_name ?? '') : '';

  const countsByBucket = useMemo(() => bucketCounts(items, limits, asOf), [items, limits, asOf]);

  const apply = async (item: OpenItem) => {
    setApplying(item.id);
    try {
      const result = await callErpFunction<{
        allocations?: readonly unknown[] | null;
        unapplied?: number;
      }>('applyPaymentToOpenInvoices', { payment_id: item.id });
      const applied = result.allocations?.length ?? 0;
      const left = Number(result.unapplied) || 0;
      // What stays unapplied is in the payment's own currency.
      const rest = left ? `; ${formatMoney(left, item.currency || currency)} stays on account` : '';
      toast.push(
        applied === 0
          ? `Nothing open to apply it to${rest}`
          : `Applied to ${countOf(applied, 'document')}${rest}`,
        applied === 0 ? 'info' : 'success',
      );
      for (const prefix of APPLY_INVALIDATES) invalidateErpResources(prefix);
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'Could not apply the payment.',
        'error',
      );
    } finally {
      setApplying(null);
    }
  };

  const incomplete = openItemsIncomplete(openItems.data, items, decimals);
  const fresh =
    !incomplete &&
    !openItems.loading &&
    !openItems.error &&
    !openItems.lastError &&
    Boolean(openItems.data);
  const canPay = !history && fresh && can('payment:create');
  const canApply = !history && fresh && can('payment:edit');

  const partyColumns = partyAgingColumns({
    party: copy.party,
    labels,
    money,
    decimals,
    detail: true,
  });
  const itemColumns = openItemColumns({
    side,
    party: copy.party,
    asOf,
    money,
    canPay,
    canApply,
    applying,
    onApply: (item) => void apply(item),
  });

  const loading = openItems.loading && !openItems.data;
  const openItemsError = openItems.lastError || openItems.error;
  const csv = openItemsCsv({
    view,
    party: copy.party,
    labels,
    parties: shownParties,
    items: shownItems,
    asOf,
    decimals,
  });
  const filtered = Boolean(query.trim() || bucket !== null || due || kind || partyId);
  const clearFilters = () => setParams({ q: '', bucket: '', due: '', kind: '', party: '' });
  const visibleCount = view === 'party' ? shownParties.length : shownItems.length;
  const visibleBalance =
    view === 'party'
      ? shownParties.reduce((total, row) => total + row.total, 0)
      : shownItems.reduce((total, item) => total + item.amount, 0);

  const recordPayment = canPay && (
    <ButtonLink
      size="sm"
      variant="primary"
      to={recordPaymentPath(side)}
      icon={<BanknoteIcon className="size-3.5" />}
      data-print="hide"
    >
      Record payment
    </ButtonLink>
  );

  return (
    <ErpPage
      icon={side === 'receivable' ? HandCoinsIcon : ReceiptIcon}
      eyebrow="Finance"
      title={copy.title}
      description={copy.description}
      actions={
        <>
          <ButtonLink
            size="sm"
            variant="quiet"
            to={financePath(copy.agingPath, { as_of: history })}
            icon={<BarChart3Icon className="size-3.5" />}
          >
            Aging report
          </ButtonLink>
          <RefreshButton
            loading={openItems.loading || aging.loading}
            onClick={() => {
              openItems.reload();
              aging.reload();
            }}
            updatedAt={[openItems.updatedAt, aging.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        {history && (
          <div className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-ink2')}>
            Historical balances as of {dayMediumLabel(history)}
            <Btn variant="quiet" onClick={() => setParams({ as_of: '', bucket: '' })}>
              Show current balances
            </Btn>
          </div>
        )}
        {incomplete && (
          <LoadFailed
            quiet
            title="Open items do not match the reported balance. Refresh before recording payments or downloading."
            onRetry={openItems.reload}
          />
        )}
        {(!openItemsError || openItems.data) && (
          <OpenItemsKpis
            copy={copy}
            summary={summary}
            asOf={asOf}
            money={money}
            loading={loading}
            busy={openItems.loading}
          />
        )}

        {openItemsError && openItems.data && (
          <LoadFailed
            title="Could not refresh open items"
            error={openItemsError}
            onRetry={openItems.reload}
            quiet
          />
        )}
        {openItemsError && !openItems.data ? (
          <LoadFailed
            title={`Could not load ${copy.title.toLowerCase()}`}
            error={openItemsError}
            onRetry={openItems.reload}
            action={recordPayment}
          />
        ) : (
          <ErpStack tight>
            <ErpToolbar
              label={`${copy.title} filters`}
              sticky
              print="params"
              start={
                <>
                  <Segments<View>
                    label="Show"
                    options={VIEWS}
                    value={view}
                    onChange={(next) =>
                      setParams({ view: next === 'party' ? '' : next, party: '' }, { push: true })
                    }
                  />
                  <Segments<string>
                    label="Aging column"
                    options={[
                      { value: '', label: 'Any age', count: items.length },
                      ...labels.map((label, i) => ({
                        value: String(i),
                        label,
                        count: countsByBucket[i] ?? 0,
                        tone:
                          i === 0
                            ? ('good' as const)
                            : i >= 2
                              ? ('bad' as const)
                              : ('warn' as const),
                      })),
                    ]}
                    value={bucket === null ? '' : String(bucket)}
                    onChange={(next) => setBucket(next)}
                  />
                  <Segments<DueFilter>
                    label="Due date"
                    options={DUE_FILTERS}
                    value={due}
                    onChange={(next) => setDue(next, { push: true })}
                  />
                  <Segments<KindFilter>
                    label="Document type"
                    options={[
                      { value: '', label: 'All types' },
                      { value: 'documents', label: copy.documents },
                      { value: 'credits', label: 'Credit notes' },
                      { value: 'payments', label: 'Unapplied payments' },
                    ]}
                    value={kind}
                    onChange={(next) => setKind(next, { push: true })}
                  />
                  <SearchField
                    className="w-full sm:w-56"
                    label={`Search ${copy.party.toLowerCase()} or number`}
                    printLabel="Search"
                    value={query}
                    onChange={setQuery}
                    slashFocus
                  />
                </>
              }
              end={
                <>
                  <ReportCsvButton
                    title={`${copy.title} ${view === 'party' ? 'by party' : 'open items'}`}
                    header={csv.header}
                    rows={csv.rows}
                    disabled={
                      !fresh ||
                      visibleCount === 0 ||
                      Boolean(aging.data?.incomplete) ||
                      Boolean(aging.error || aging.lastError || aging.loading)
                    }
                  />
                  {recordPayment}
                </>
              }
            />
            {filtered && visibleCount > 0 && (
              <div className={cn(chromeText.xs, 'flex flex-wrap items-center gap-2 text-ink3')}>
                <span aria-live="polite">
                  {countOf(visibleCount, view === 'party' ? copy.party.toLowerCase() : 'item')} ·
                  Net balance {money(visibleBalance)}
                </span>
                <Btn size="xs" variant="quiet" onClick={clearFilters} data-print="hide">
                  Clear filters
                </Btn>
              </div>
            )}
            {partyId && (
              <p className={cn(chromeText.xs, 'm-0 flex items-center gap-2 text-ink3')}>
                Showing {partyName || 'one party'}
                <Btn
                  size="xs"
                  variant="quiet"
                  icon={<XIcon className="size-3" />}
                  onClick={() => setParty(null)}
                  aria-label="Clear, show every party"
                  data-print="hide"
                >
                  Clear
                </Btn>
              </p>
            )}
            {view === 'party' ? (
              <ErpSection
                id="by-party"
                title={`By ${copy.party.toLowerCase()}`}
                count={openItems.data ? shownParties.length : undefined}
                description="Open a row for that party's open items."
                landmark
              >
                <DataTable
                  label={`${copy.title} by ${copy.party.toLowerCase()}`}
                  columns={partyColumns}
                  rows={shownParties}
                  rowKey={(row) => row.partyId || 'none'}
                  loading={openItems.loading}
                  failed={openItems.error !== null}
                  sort={sort || undefined}
                  onSort={(next) => setSort(next ?? null)}
                  activeKey={partyCursor.activeKey}
                  onRowActivate={openPartyItems}
                  empty={
                    filtered
                      ? noMatchesEmpty({
                          title: query.trim()
                            ? `No party matches “${query.trim()}”`
                            : 'No party matches',
                          hint: 'Clear the search or pick another column.',
                          onClear: clearFilters,
                        })
                      : {
                          icon: <UsersIcon />,
                          title: copy.empty,
                          hint: 'Balances appear once invoices or bills are issued.',
                        }
                  }
                />
              </ErpSection>
            ) : (
              <ErpSection
                id="open-items"
                title="Open items"
                count={openItems.data ? shownItems.length : undefined}
                landmark
              >
                <DataTable
                  label={`${copy.title} open items`}
                  columns={itemColumns}
                  rows={shownItems}
                  rowKey={(item) => `${item.kind}:${item.id}`}
                  loading={openItems.loading}
                  failed={openItems.error !== null}
                  sort={sort || undefined}
                  onSort={(next) => setSort(next ?? null)}
                  activeKey={itemCursor.activeKey}
                  onRowActivate={(item) => void navigate(openItemPath(item))}
                  empty={
                    filtered
                      ? noMatchesEmpty({
                          title: query.trim()
                            ? `No open item matches “${query.trim()}”`
                            : 'No open item matches',
                          hint: 'Open invoices, bills, credit notes, and unapplied payments are listed here.',
                          onClear: clearFilters,
                        })
                      : {
                          icon: <FileTextIcon />,
                          title: copy.empty,
                          hint: 'Open invoices, bills, credit notes, and unapplied payments are listed here.',
                        }
                  }
                />
              </ErpSection>
            )}
          </ErpStack>
        )}
      </ErpStack>
    </ErpPage>
  );
}
