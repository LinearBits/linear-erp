import { useState } from 'react';
import {
  CalendarClockIcon,
  CreditCardIcon,
  ExternalLinkIcon,
  FileTextIcon,
  PackageIcon,
  ReceiptIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { countOf, formatCount, formatDate, formatMoney } from '@erp/kit/format';
import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useReviewResource } from '@erp/components/useReviewResource';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  billingTotals,
  fromMinor,
  invoiceTone,
  invoiceBalance,
  safeExternalUrl,
  subscriptionTone,
  type BillingInvoice,
  type BillingTone,
  type BillingPaymentMethod,
  type BillingPlan,
  type BillingSubscription,
} from '../lib/billing';
import { useUrlParams } from '../components/useUrlParams';

const PAGE_SIZE = 25;

interface InvoicePage {
  readonly items: readonly BillingInvoice[];
  readonly total: number;
}

function listOf<T>(payload: unknown): T[] {
  const data = unwrapData<unknown>(payload);
  return Array.isArray(data) ? (data as T[]) : [];
}

function day(value: string | null | undefined): string {
  return value ? formatDate(value) : '';
}

function tileTone(tone: BillingTone): 'neutral' | 'warn' | 'bad' {
  return tone === 'warn' || tone === 'bad' ? tone : 'neutral';
}

function perCurrency(map: ReadonlyMap<string, number>): string {
  if (map.size === 0) return formatMoney(0, undefined);
  return [...map.entries()]
    .map(([code, value]) => formatMoney(value, code || undefined))
    .join(' · ');
}

/**
 * The workspace's LinearBits plan: its subscription, the card on file, and
 * every plan invoice with links to the provider's copy
 * (`/api/v1/billing/subscription`, `/invoices`, `/plans`, `/payment-methods`).
 */
export default function BillingHistoryPage() {
  const [params, setParam] = useUrlParams();
  const rawPage = Number(params.get('page'));
  const page = Number.isSafeInteger(rawPage) && rawPage > 0 ? rawPage : 1;
  const [query, setQuery] = useState('');
  const [status, setStatus] = useState('');

  const subscription = useReviewResource<BillingSubscription | null>(
    'billing:subscription',
    async (signal) =>
      unwrapData<BillingSubscription | null>(
        await erpRequest('/api/v1/billing/subscription', { signal }),
      ),
  );
  const plans = useReviewResource<BillingPlan[]>('billing:plans', async (signal) =>
    listOf<BillingPlan>(await erpRequest('/api/v1/billing/plans', { signal })),
  );
  const methods = useReviewResource<BillingPaymentMethod[]>(
    'billing:payment-methods',
    async (signal) =>
      listOf<BillingPaymentMethod>(await erpRequest('/api/v1/billing/payment-methods', { signal })),
  );
  const invoices = useReviewResource<InvoicePage>(`billing:invoices:${page}`, async (signal) => {
    const payload = await erpRequest<{ data?: unknown; meta?: { total?: number } }>(
      '/api/v1/billing/invoices',
      { signal, query: { page, size: PAGE_SIZE } },
    );
    const items = listOf<BillingInvoice>(payload);
    const total = Number(payload?.meta?.total);
    return { items, total: Number.isSafeInteger(total) && total >= 0 ? total : items.length };
  });

  const subError = subscription.lastError || subscription.error;
  const cardError = methods.lastError || methods.error;
  const invoiceError = invoices.lastError || invoices.error;
  const sub = subError ? undefined : subscription.data;
  const plan = plans.data?.find((p) => p.code === sub?.plan_code);
  const card = cardError
    ? undefined
    : (methods.data?.find((m) => m.is_default) ?? methods.data?.[0]);
  const all = invoices.data?.items ?? [];
  const term = query.trim().toLowerCase();
  const filtered = Boolean(term || status);
  const rows = all.filter(
    (inv) =>
      (!status || (inv.status || 'unknown') === status) &&
      (!term ||
        [
          inv.id,
          inv.stripe_invoice_id,
          inv.currency,
          inv.created_at,
          inv.paid_at,
          inv.due_date,
          inv.period_start,
          inv.period_end,
        ].some((value) => value?.toLowerCase().includes(term))),
  );
  const statuses = [...new Set(all.map((inv) => inv.status || 'unknown'))];
  const ready = Boolean(invoices.data && !invoices.loading && !invoiceError);
  const totals = billingTotals(rows);
  const pages = Math.max(1, Math.ceil((invoices.data?.total ?? 0) / PAGE_SIZE));
  const clear = () => {
    setQuery('');
    setStatus('');
  };
  const setPage = (next: number) => {
    clear();
    setParam({ page: next > 1 ? String(next) : '' }, { push: true });
  };

  const columns: DataTableColumn<BillingInvoice>[] = [
    {
      key: 'date',
      header: 'Date',
      render: (inv) => (
        <>
          <span className="block">{day(inv.paid_at ?? inv.created_at) || '—'}</span>
          {inv.stripe_invoice_id && (
            <span className={cn(chromeText.xs, 'break-all text-ink3')}>
              {inv.stripe_invoice_id}
            </span>
          )}
        </>
      ),
    },
    {
      key: 'period',
      header: 'Covers',
      render: (inv) =>
        inv.period_start && inv.period_end ? (
          <span className="text-ink2">
            {day(inv.period_start)} – {day(inv.period_end)}
          </span>
        ) : (
          <span className="text-ink3">—</span>
        ),
    },
    {
      key: 'total',
      header: 'Total',
      align: 'right',
      render: (inv) => (
        <span className="font-medium text-ink">
          {formatMoney(
            fromMinor(inv.total ?? inv.amount_due, inv.currency),
            inv.currency?.toUpperCase(),
          )}
        </span>
      ),
    },
    {
      key: 'paid',
      header: 'Paid',
      align: 'right',
      render: (inv) =>
        formatMoney(fromMinor(inv.amount_paid, inv.currency), inv.currency?.toUpperCase()),
    },
    {
      key: 'balance',
      header: 'Due',
      align: 'right',
      render: (inv) => {
        const remaining = invoiceBalance(inv);
        if (inv.status !== 'open' || remaining === undefined) return '—';
        return (
          <>
            <span className="block">
              {formatMoney(fromMinor(remaining, inv.currency), inv.currency?.toUpperCase())}
            </span>
            {inv.due_date && (
              <span className={cn(chromeText.xs, 'text-ink3')}>{day(inv.due_date)}</span>
            )}
          </>
        );
      },
    },
    {
      key: 'status',
      header: 'Status',
      render: (inv) => (
        <Chip tone={invoiceTone(inv.status)} icon={null}>
          {humanize(inv.status || 'unknown')}
        </Chip>
      ),
    },
    {
      key: 'links',
      header: 'Invoice',
      headerHidden: true,
      align: 'right',
      render: (inv) => {
        if (!ready) return null;
        const view = safeExternalUrl(inv.hosted_invoice_url);
        const pdf = safeExternalUrl(inv.invoice_pdf);
        const linkClass = cn(
          chromeText.xs,
          focusRing,
          'inline-flex items-center gap-1 rounded px-1 text-[var(--eh-ink,var(--accent))] hover:underline',
        );
        return (
          <span className="inline-flex items-center justify-end gap-1">
            {view && (
              <a href={view} target="_blank" rel="noopener noreferrer" className={linkClass}>
                <ExternalLinkIcon aria-hidden="true" className="size-3" />
                View
                <span className="sr-only"> (opens in a new tab)</span>
              </a>
            )}
            {pdf && (
              <a href={pdf} target="_blank" rel="noopener noreferrer" className={linkClass}>
                <FileTextIcon aria-hidden="true" className="size-3" />
                PDF
                <span className="sr-only"> (opens in a new tab)</span>
              </a>
            )}
          </span>
        );
      },
    },
  ];

  const headLoading = subscription.loading && sub === undefined;
  const subFailed = Boolean(subError);

  return (
    <ErpPage
      size="large"
      icon={ReceiptIcon}
      eyebrow="Finance"
      title="Billing history"
      description="This workspace's LinearBits plan: the subscription, the card on file, and every plan invoice."
      actions={
        <RefreshButton
          updatedAt={[subscription.updatedAt, invoices.updatedAt]}
          loading={subscription.loading || invoices.loading}
          onClick={() => {
            subscription.reload();
            invoices.reload();
            plans.reload();
            methods.reload();
          }}
        />
      }
    >
      <ErpStack>
        {headLoading ? (
          <KpiStripSkeleton count={5} />
        ) : (
          <KpiRow label="Billing summary" busy={subscription.loading || invoices.loading}>
            <StatTile
              icon={PackageIcon}
              label="Plan"
              value={
                sub
                  ? (plan?.name ?? humanize(sub.plan_code || 'Subscription'))
                  : subFailed
                    ? '—'
                    : 'No plan'
              }
              hint={
                sub
                  ? humanize(sub.status || 'unknown')
                  : subFailed
                    ? 'Unavailable'
                    : 'No active subscription'
              }
              tone={sub ? tileTone(subscriptionTone(sub.status)) : 'neutral'}
            />
            <StatTile
              icon={CalendarClockIcon}
              label={sub?.cancel_at_period_end ? 'Ends on' : 'Renews on'}
              value={day(sub?.current_period_end) || '—'}
              hint={sub?.trial_end ? `Trial until ${day(sub.trial_end)}` : undefined}
              tone={sub?.cancel_at_period_end ? 'warn' : 'neutral'}
            />
            <StatTile
              icon={WalletIcon}
              label="Paid"
              value={ready ? perCurrency(totals.paid) : '—'}
              hint={`${countOf(totals.paidCount, 'invoice')} on this page`}
            />
            <StatTile
              icon={ReceiptIcon}
              label="Due"
              value={ready && !totals.incomplete ? perCurrency(totals.due) : '—'}
              hint={`${formatCount(totals.openCount)} open on this page`}
              tone={totals.openCount > 0 ? 'warn' : 'neutral'}
            />
            <StatTile
              icon={CreditCardIcon}
              label="Card on file"
              value={
                cardError || methods.loading
                  ? '—'
                  : card?.card_last4
                    ? `${humanize(card.card_brand || 'Card')} ••${card.card_last4}`
                    : 'None'
              }
              hint={
                card?.card_exp_month && card.card_exp_year
                  ? `Expires ${String(card.card_exp_month).padStart(2, '0')}/${card.card_exp_year}`
                  : cardError
                    ? 'Unavailable'
                    : undefined
              }
            />
          </KpiRow>
        )}

        {subFailed && (
          <LoadFailed
            title="Could not read the subscription"
            error={subError}
            onRetry={() => {
              subscription.reload();
              plans.reload();
            }}
          />
        )}

        {invoices.data && invoiceError && (
          <RefreshFailed
            quiet
            what="the plan invoices"
            error={invoiceError}
            onRetry={invoices.reload}
          />
        )}
        {invoices.error && !invoices.data ? (
          <LoadFailed
            title="Could not load the plan invoices"
            error={invoices.error}
            onRetry={invoices.reload}
          />
        ) : (
          <ErpSection
            title="Plan invoices"
            count={invoices.data ? invoices.data.total : undefined}
            description="Search and filters apply to this page. Each invoice can link to the provider's copy and its PDF."
            landmark
          >
            {page > pages && ready ? (
              <Btn variant="quiet" onClick={() => setPage(pages)}>
                Go to the last available page
              </Btn>
            ) : (
              all.length > 0 && (
                <ErpToolbar
                  label="Invoice filters"
                  start={
                    <>
                      <SearchField
                        label="Find invoices on this page"
                        value={query}
                        onChange={setQuery}
                        placeholder="Invoice ID, currency or date"
                      />
                      <select
                        aria-label="Invoice status"
                        className={cn(INPUT_CLS, 'w-auto')}
                        value={status}
                        onChange={(e) => setStatus(e.target.value)}
                      >
                        <option value="">All statuses</option>
                        {statuses.map((value) => (
                          <option key={value} value={value}>
                            {humanize(value)}
                          </option>
                        ))}
                      </select>
                      {filtered && (
                        <Btn variant="quiet" onClick={clear}>
                          Clear filters
                        </Btn>
                      )}
                    </>
                  }
                  end={
                    <ReportCsvButton
                      title={`Billing invoices page ${page}`}
                      header={[
                        'Invoice',
                        'Created',
                        'Period start',
                        'Period end',
                        'Due date',
                        'Paid date',
                        'Status',
                        'Currency',
                        'Total',
                        'Paid',
                        'Due',
                      ]}
                      rows={() =>
                        rows.map((inv) => [
                          inv.stripe_invoice_id || inv.id,
                          inv.created_at ?? '',
                          inv.period_start ?? '',
                          inv.period_end ?? '',
                          inv.due_date ?? '',
                          inv.paid_at ?? '',
                          inv.status ?? '',
                          inv.currency?.toUpperCase() ?? '',
                          fromMinor(inv.total ?? inv.amount_due, inv.currency),
                          fromMinor(inv.amount_paid, inv.currency),
                          fromMinor(invoiceBalance(inv), inv.currency),
                        ])
                      }
                      disabled={!ready || !rows.length || totals.incomplete}
                    />
                  }
                />
              )
            )}
            <DataTable
              label="Plan invoices"
              columns={columns}
              rows={rows}
              rowKey={(inv) => inv.id}
              loading={invoices.loading}
              failed={Boolean(invoiceError)}
              empty={{
                icon: <ReceiptIcon />,
                title: filtered
                  ? 'No matching invoices on this page'
                  : page > pages
                    ? 'Page unavailable'
                    : 'No plan invoices yet',
                hint: filtered
                  ? 'Clear filters or choose another page.'
                  : page > pages
                    ? 'Choose an available page.'
                    : 'Invoices for this workspace’s LinearBits plan appear here once it is billed.',
              }}
            />
            {pages > 1 && (
              <nav
                aria-label="Invoice pages"
                data-print="hide"
                className="flex flex-wrap items-center justify-end gap-2 border-t border-edge px-3 py-1.5"
              >
                <Btn
                  size="xs"
                  variant="quiet"
                  disabled={page <= 1 || invoices.loading}
                  onClick={() => setPage(page - 1)}
                >
                  Previous
                </Btn>
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  Page {formatCount(page)} of {formatCount(pages)}
                </span>
                <Btn
                  size="xs"
                  variant="quiet"
                  disabled={page >= pages || invoices.loading}
                  onClick={() => setPage(page + 1)}
                >
                  Next
                </Btn>
              </nav>
            )}
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
