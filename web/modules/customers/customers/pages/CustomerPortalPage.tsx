import { useMemo, useRef, useState } from 'react';
import {
  FileTextIcon,
  GlobeIcon,
  LifeBuoyIcon,
  RefreshCwIcon,
  ShoppingBagIcon,
  UserRoundIcon,
} from 'lucide-react';
import { chromeText, cn, EmptyState, Field, Skeleton } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useAuth } from '@/platform/session/authContext';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { LoadFailed, noMatchesEmpty } from '@erp/components/HubParts';
import { CustomerPageSettings } from '../components/CustomerPageSettings';
import { CustomerPageVisits } from '../components/CustomerPageVisits';
import { PortalLoyalty } from '../components/PortalLoyalty';
import { PortalSummaryStrip } from '../components/PortalSummaryStrip';
import { PortalTable } from '../components/PortalTable';
import { usePortalReads } from '../components/usePortalReads';
import {
  invoiceColumns,
  orderColumns,
  purchaseColumns,
  subscriptionColumns,
  ticketColumns,
} from '../components/portalColumns';
import { num, text } from '../lib/customer360';
import { customerVisitsKey } from '../lib/customerPage';
import { profilePath } from '../lib/format';
import { formatMoneyMix, sumMoney } from '../lib/money';
import {
  customerWithEmail,
  invoiceBilled,
  invoiceOwed,
  knownFigures,
  portalSummary,
} from '../lib/portal';

type PortalTab = 'purchases' | 'orders' | 'invoices' | 'subscriptions' | 'tickets' | 'loyalty';
const PORTAL_TABS: readonly PortalTab[] = [
  'purchases',
  'orders',
  'invoices',
  'subscriptions',
  'tickets',
  'loyalty',
];

const TOTAL_LABEL = cn(
  chromeText.xs,
  'text-start text-[12px] font-semibold tracking-wide text-ink3 uppercase',
);

/**
 * `/erp/customers/portal`: the page a company's customers open without an
 * account (`/erp/my/<link>`): its address and settings, the links sent to one
 * customer, and what is on file for them. A signed-in customer sees their own
 * record here.
 */
export default function CustomerPortalPage() {
  const [idParam, setIdParam] = useQueryParam('id', '');
  const auth = useAuth();
  const currency = useErpCurrency();
  const isStaff = useErpCan()('customers:edit');
  /** In `code` (a document's own currency), else the company currency. */
  const money = (value: number, code?: string) => formatMoney(value, code || currency);

  const selectedIdParam = idParam.trim();
  const userEmail = auth.profile?.email ?? '';

  const resolvedCustomer = useErpResource(
    selectedIdParam
      ? `portal:customer:id:${selectedIdParam}`
      : userEmail
        ? `portal:customer:email:${userEmail}`
        : null,
    async (signal) => {
      if (selectedIdParam) {
        const res = await listEntities('Customer', {
          filter: { id: selectedIdParam },
          size: 1,
          signal,
        });
        return res.items[0] ?? null;
      }
      if (!userEmail) return null;
      const byEmail = await listEntities('Customer', {
        q: userEmail,
        searchFields: ['email'],
        size: 25,
        signal,
      });
      return customerWithEmail(byEmail.items, userEmail);
    },
  );

  const customer = resolvedCustomer.data ?? null;
  const customerId = customer ? String(customer.id ?? '') : '';

  const {
    salesOn,
    ordersOn,
    invoicesOn,
    subscriptionsOn,
    ticketsOn,
    loyaltyOn,
    sales,
    orders,
    invoices,
    subscriptions,
    tickets,
    loyalty,
    loyaltyRewards,
  } = usePortalReads(customerId);

  const tabs = useMemo(() => {
    const out: { value: PortalTab; label: string }[] = [];
    if (salesOn) out.push({ value: 'purchases', label: 'Recent purchases' });
    if (ordersOn) out.push({ value: 'orders', label: 'Orders' });
    if (invoicesOn) out.push({ value: 'invoices', label: 'Invoices' });
    if (subscriptionsOn) out.push({ value: 'subscriptions', label: 'Subscriptions' });
    if (ticketsOn) out.push({ value: 'tickets', label: 'Tickets' });
    if (loyaltyOn) out.push({ value: 'loyalty', label: 'Loyalty rewards' });
    if (out.length === 0) out.push({ value: 'purchases', label: 'Recent purchases' });
    return out;
  }, [salesOn, ordersOn, invoicesOn, subscriptionsOn, ticketsOn, loyaltyOn]);

  const [rememberedTab, rememberTab] = useScreenPref<PortalTab>('portal-tab', 'purchases', {
    allowed: PORTAL_TABS,
  });
  const [linkedTab, writeTab] = useQueryParam<PortalTab | ''>('tab', '', { allowed: PORTAL_TABS });
  const tab = linkedTab || rememberedTab;
  const activeTab = tabs.some((t) => t.value === tab) ? tab : (tabs[0]?.value ?? 'purchases');
  const setTab = (next: PortalTab) => {
    if (next === activeTab) return;
    writeTab(next, { push: true });
    rememberTab(next);
  };
  const [unpaidOnly, setUnpaidOnly] = useScreenPref<boolean>('invoices:unpaid-only', false);
  const [invoiceView, setInvoiceView] = useState(0);
  const unpaidSwitch = useRef<HTMLButtonElement>(null);

  const summary = useMemo(
    () => portalSummary(sales.data, orders.data, invoices.data, currency),
    [sales.data, orders.data, invoices.data, currency],
  );
  const summaryLoading = [sales, orders, invoices].some(
    (read) => read.loading && read.data === undefined,
  );
  const known = knownFigures(sales.data, {
    sales: sales.error !== null && sales.data === undefined,
    orders: orders.error !== null && orders.data === undefined,
    invoices: invoices.error !== null && invoices.data === undefined,
  });
  const invoiceRows = useMemo(() => invoices.data?.items ?? [], [invoices.data]);
  const shownInvoices = useMemo(
    () => (unpaidOnly ? invoiceRows.filter((inv) => invoiceOwed(inv) > 0) : invoiceRows),
    [invoiceRows, unpaidOnly],
  );
  const invoicesCapped = invoices.data !== undefined && invoices.data.total > invoiceRows.length;
  const invoiceFooter = (shown: readonly ErpRecord[], filtered: boolean) =>
    shown.length > 1 ? (
      <tr>
        <th scope="row" colSpan={3} className={TOTAL_LABEL}>
          {invoicesCapped || filtered || unpaidOnly
            ? `Total of ${countOf(shown.length, 'invoice')} shown`
            : 'Total'}
        </th>
        <td className="erp-num text-end">
          {formatMoneyMix(sumMoney(shown, invoiceOwed, currency), currency)}
        </td>
        <td className="erp-num text-end">
          {formatMoneyMix(
            sumMoney(shown, (inv) => (invoiceBilled(inv) ? num(inv['total']) : 0), currency),
            currency,
          )}
        </td>
      </tr>
    ) : undefined;
  const customerReads = customerId
    ? (
        [
          [salesOn, sales],
          [ordersOn, orders],
          [invoicesOn, invoices],
          [subscriptionsOn, subscriptions],
          [ticketsOn, tickets],
          [loyaltyOn, loyalty],
        ] as const
      ).flatMap(([enabled, read]) => (enabled ? [read.updatedAt] : []))
    : [];
  const profileTab = (section: string) => `${profilePath(customerId)}&tab=${section}`;
  const tabCounts: Readonly<Partial<Record<PortalTab, number>>> = {
    ...(sales.data ? { purchases: sales.data.total } : {}),
    ...(orders.data ? { orders: orders.data.total } : {}),
    ...(invoices.data ? { invoices: invoices.data.total } : {}),
    ...(subscriptions.data ? { subscriptions: subscriptions.data.total } : {}),
    ...(tickets.data ? { tickets: tickets.data.total } : {}),
  };

  return (
    <ErpPage
      size="default"
      icon={GlobeIcon}
      eyebrow="Customers"
      title="Customer page"
      description={
        customer
          ? `What is on file for ${pickRecordLabel(customer)}${
              text(customer['email']) ? ` (${text(customer['email'])})` : ''
            }.`
          : 'Let customers see their own invoices, orders, points and support requests without an account.'
      }
      actions={
        <RefreshButton
          loading={resolvedCustomer.loading}
          updatedAt={[resolvedCustomer.updatedAt, ...customerReads]}
          onClick={() => {
            resolvedCustomer.reload();
            sales.reload();
            orders.reload();
            invoices.reload();
            subscriptions.reload();
            tickets.reload();
            loyalty.reload();
            loyaltyRewards.reload();
          }}
        />
      }
    >
      <ErpStack>
        {isStaff && (
          <CustomerPageSettings
            onChanged={() => {
              if (customerId) invalidateErpResources(customerVisitsKey(customerId));
            }}
          />
        )}
        <ErpToolbar
          label="Customer"
          align="end"
          start={
            <div className="w-full max-w-xs">
              <Field label="Customer" dense>
                <RefPicker
                  entity="Customer"
                  name="portal_customer"
                  label="Customer"
                  value={customerId}
                  allowCreate={false}
                  onChange={(nextId) => setIdParam(nextId || null, { push: true })}
                  placeholder="Choose a customer…"
                  slashFocus
                />
              </Field>
            </div>
          }
          end={
            customerId ? (
              <ButtonLink
                to={profilePath(customerId)}
                icon={<UserRoundIcon className="size-3.5" />}
              >
                Customer 360
              </ButtonLink>
            ) : undefined
          }
        />

        {resolvedCustomer.error && (
          <LoadFailed
            title="Could not load the customer."
            error={resolvedCustomer.error}
            onRetry={resolvedCustomer.reload}
          />
        )}

        {resolvedCustomer.loading && !customer ? (
          <ErpStack role="status" aria-label="Loading the customer">
            <Skeleton className="h-24 w-full" />
            <Skeleton className="h-64 w-full" />
          </ErpStack>
        ) : !customer ? (
          !resolvedCustomer.error && (
            <ErpSection title="Customer profile" collapsible={false}>
              <EmptyState
                className="py-10"
                icon={<GlobeIcon />}
                title="Choose a customer"
                hint="Email them the link to their page, see when they opened it, and read what is on file for them."
              />
            </ErpSection>
          )
        ) : (
          <>
            {isStaff && (
              <CustomerPageVisits
                key={customerId}
                customerId={customerId}
                name={pickRecordLabel(customer)}
                email={text(customer['email'])}
              />
            )}
            <PortalSummaryStrip
              loading={summaryLoading}
              busy={sales.loading || orders.loading || invoices.loading || loyalty.loading}
              summary={summary}
              known={known}
              invoiceCount={invoiceRows.length}
              loyaltyOn={loyaltyOn}
              loyalty={loyalty}
              currency={currency}
              onShowUnpaid={
                invoicesOn
                  ? () => {
                      setUnpaidOnly(true);
                      setInvoiceView((view) => view + 1);
                      setTab('invoices');
                    }
                  : undefined
              }
            />

            <ErpToolbar
              label="What is on file"
              sticky
              start={
                <Segments<PortalTab>
                  value={activeTab}
                  onChange={setTab}
                  options={tabs.map((option) => ({ ...option, count: tabCounts[option.value] }))}
                  label="What is on file"
                />
              }
            />

            {activeTab === 'purchases' && (
              <PortalTable
                key={`purchases:${customerId}`}
                searchFields={['invoice_number', 'sale_number']}
                currency={currency}
                title="Recent purchases"
                label="Recent purchases"
                resource={sales}
                columns={purchaseColumns(money)}
                empty={{ icon: <ShoppingBagIcon />, title: 'No purchases recorded yet' }}
                moreTo={profileTab('sales')}
                resetKeys={[customerId]}
              />
            )}

            {activeTab === 'orders' && (
              <PortalTable
                key={`orders:${customerId}`}
                searchFields={['order_number']}
                currency={currency}
                title="Sales orders"
                label="Sales orders"
                resource={orders}
                columns={orderColumns(money)}
                empty={{ icon: <FileTextIcon />, title: 'No sales orders yet' }}
                moreTo={profileTab('orders')}
                resetKeys={[customerId]}
              />
            )}

            {activeTab === 'invoices' && (
              <PortalTable
                key={`invoices:${customerId}:${invoiceView}`}
                searchFields={['invoice_number']}
                currency={currency}
                title="Invoices & balance due"
                label="Invoices"
                resource={invoices}
                rows={shownInvoices}
                count={invoices.data && unpaidOnly ? shownInvoices.length : invoices.data?.total}
                filters={
                  <ErpSwitch
                    ref={unpaidSwitch}
                    label="Unpaid only"
                    checked={unpaidOnly}
                    onChange={setUnpaidOnly}
                  />
                }
                columns={invoiceColumns(money)}
                empty={
                  unpaidOnly && invoiceRows.length > 0
                    ? noMatchesEmpty({
                        icon: <FileTextIcon />,
                        title: invoicesCapped
                          ? 'No unpaid invoices in this list'
                          : 'Nothing left to pay',
                        hint: invoicesCapped
                          ? 'Check Customer 360 for earlier invoices.'
                          : 'No balance is due on the invoices here.',
                        clearLabel: 'Show all invoices',
                        onClear: () => setUnpaidOnly(false),
                        focusAfterClear: unpaidSwitch,
                      })
                    : { icon: <FileTextIcon />, title: 'No invoices issued yet' }
                }
                footer={invoiceFooter}
                moreTo={profileTab('invoices')}
                resetKeys={[customerId, unpaidOnly]}
              />
            )}

            {activeTab === 'subscriptions' && (
              <PortalTable
                key={`subscriptions:${customerId}`}
                searchFields={['plan_name', 'subscription_number']}
                title="Subscriptions"
                label="Subscriptions"
                resource={subscriptions}
                columns={subscriptionColumns}
                empty={{ icon: <RefreshCwIcon />, title: 'No subscriptions on file' }}
                resetKeys={[customerId]}
              />
            )}

            {activeTab === 'tickets' && (
              <PortalTable
                key={`tickets:${customerId}`}
                searchFields={['ticket_number', 'subject']}
                title="Support tickets"
                label="Tickets"
                resource={tickets}
                columns={ticketColumns}
                empty={{ icon: <LifeBuoyIcon />, title: 'No support tickets raised' }}
                moreTo={profileTab('tickets')}
                resetKeys={[customerId]}
              />
            )}

            {activeTab === 'loyalty' && (
              <PortalLoyalty customerId={customerId} loyalty={loyalty} rewards={loyaltyRewards} />
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
