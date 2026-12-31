import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { GlobeIcon, MergeIcon, PencilIcon, UserRoundIcon } from 'lucide-react';
import { Btn, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ArchivedRibbon } from '@erp/components/ArchivedRibbon';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { usePageKeys } from '@erp/components/pageKeys';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { RefPicker } from '@erp/components/RefPicker';
import { useReviewResource } from '@erp/components/useReviewResource';
import { Segments } from '@erp/components/Segments';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { RecordActions, RecordTab, useRecordTabs } from '@erp/components/RecordExtensions';
import { RecordTemplateButton } from '@erp/components/RecordTemplateButton';
import { ErasedNotice, isErased, PrivacyRequestLink } from '@erp/components/PersonPrivacy';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { ActivityTimeline } from '../components/ActivityTimeline';
import { BalanceActions } from '../components/BalanceActions';
import { CustomerDocuments, type DocumentKind } from '../components/CustomerDocuments';
import { InteractionsPanel } from '../components/InteractionsPanel';
import { FindCustomer } from '../components/ListParts';
import { MergedNotice } from '../components/MergedNotice';
import { MergeSheet } from '../components/MergeSheet';
import { AccountStanding, CustomerBand } from '../components/ProfileHeader';
import { ProfileOverview, type Membership } from '../components/ProfileOverview';
import { countRecords, fetchLifetimeValue, fetchLoyaltyBalance } from '../lib/customerApi';
import { text } from '../lib/customer360';
import { profilePath } from '../lib/format';

type Tab = 'overview' | 'activity' | DocumentKind | 'interactions';

const DOCUMENT_KINDS: readonly string[] = [
  'orders',
  'invoices',
  'quotations',
  'sales',
  'tickets',
] satisfies DocumentKind[];

const isDocumentTab = (tab: string): tab is DocumentKind => DOCUMENT_KINDS.includes(tab);

/** A count of one kind of the customer's records (`size: 1`, the total is what matters). */
function useCount(entity: string, filter: Record<string, unknown>, enabled: boolean) {
  return useErpResource(
    enabled ? `entity:${entity}:customer360-count:${JSON.stringify(filter)}` : null,
    (signal) => countRecords(entity, filter, signal),
  );
}

/** No `?id=`: pick a customer to open. */
function PickCustomer() {
  return (
    <ErpPage
      size="default"
      icon={UserRoundIcon}
      eyebrow="Customers"
      title="Customer profile"
      description="Everything about one customer in one place: what they owe, their orders, invoices, loyalty, tickets, and every conversation."
    >
      <ErpSection
        title="Open a customer"
        collapsible={false}
        padded
        className="mx-auto w-full max-w-lg"
      >
        <FindCustomer
          label="Customer"
          name="customer"
          placeholder="Search by name, email, or phone"
          slashFocus
        />
      </ErpSection>
    </ErpPage>
  );
}

/**
 * `/erp/customers/profile?id=…`: the customer 360 (linear-erp
 * `CustomerProfile360`): account standing, loyalty, membership, and every
 * order, invoice, quotation, till sale, ticket, and interaction.
 */
export default function CustomerProfilePage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  if (!id) return <PickCustomer />;
  return <Profile key={id} id={id} />;
}

function Profile({ id }: { readonly id: string }) {
  const can = useErpCan();
  const on = useBackendModuleOn();
  const currency = useErpCurrency();

  const customer = useReviewResource(`entity:Customer:record:${id}`, (signal) =>
    getEntity('Customer', id, signal),
  );
  const loyaltyOn = on('loyalty') && can('loyalty_accounts:view');
  const loyalty = useErpResource(loyaltyOn ? `customers:loyalty:${id}` : null, (signal) =>
    fetchLoyaltyBalance(id, signal),
  );
  const membershipsOn = on('memberships') && can('members:view');
  const membership = useErpResource(
    membershipsOn ? `entity:Member:customer360:${id}` : null,
    async (signal): Promise<Membership | null> => {
      const page = await listEntities('Member', {
        filter: { customer_id: id },
        sort: '-created_at',
        size: 1,
        fields: ['id', 'member_number', 'membership_tier_id', 'status', 'joined_at', 'expires_at'],
        signal,
      });
      const member = page.items[0];
      if (!member) return null;
      const tierId = text(member['membership_tier_id']);
      let tier: ErpRecord | null = null;
      let tierError: string | undefined;
      if (tierId) {
        try {
          tier = await getEntity('MembershipTier', tierId, signal);
        } catch (err) {
          if (signal.aborted) throw err;
          if (!(err instanceof ErpApiError && (err.status === 403 || err.status === 404))) {
            tierError =
              err instanceof Error && err.message ? err.message : 'Could not load membership tier.';
          }
        }
      }
      return { member, tier, ...(tierError ? { tierError } : {}) };
    },
  );

  const ticketsOn = on('tickets') && can('tickets:view');
  const addedTabs = useRecordTabs('Customer');
  const tabs = useMemo(() => {
    const list: { value: Tab | string; label: string }[] = [
      { value: 'overview', label: 'Overview' },
      { value: 'activity', label: 'Activity' },
    ];
    if (can('sales_orders:view')) list.push({ value: 'orders', label: 'Orders' });
    if (can('invoices:view')) list.push({ value: 'invoices', label: 'Invoices' });
    if (can('quotations:view')) list.push({ value: 'quotations', label: 'Quotations' });
    if (on('pos') && can('sales:view')) list.push({ value: 'sales', label: 'Till sales' });
    if (ticketsOn) list.push({ value: 'tickets', label: 'Tickets' });
    list.push({ value: 'interactions', label: 'Interactions' }, ...addedTabs);
    return list;
  }, [can, on, ticketsOn, addedTabs]);
  const tabValues = useMemo(() => tabs.map((t) => t.value), [tabs]);
  const [tab, writeTab] = useQueryParam<string>('tab', 'overview', { allowed: tabValues });
  const navigate = useNavigate();
  const [merging, setMerging] = useState(false);
  const [drafting, setDrafting] = useState(false);
  const { guard, prompt } = useUnsavedChanges(drafting, {
    title: 'Discard this interaction?',
    body: 'The interaction you were logging has not been saved.',
    cancelLabel: 'Keep editing',
  });

  const ordersOn = can('sales_orders:view');
  const invoicesOn = can('invoices:view');
  const orders = useCount('SalesOrder', { customer_id: id }, ordersOn);
  const unpaid = useCount(
    'Invoice',
    {
      customer_id: id,
      invoice_type: 'sales',
      status: { $in: ['sent', 'partially_paid', 'overdue'] },
    },
    invoicesOn,
  );
  const salesOn = on('pos') && can('sales:view');
  const returnsOn = on('returns') && can('returns:view');
  const lifetimeOn = invoicesOn || salesOn;
  const lifetime = useErpResource(
    lifetimeOn
      ? `customers:lifetime:${id}:${invoicesOn ? 'i' : ''}${salesOn ? 's' : ''}${returnsOn ? 'r' : ''}:${currency ?? ''}`
      : null,
    (signal) =>
      fetchLifetimeValue(
        id,
        {
          invoices: invoicesOn,
          sales: salesOn,
          returns: returnsOn,
          currency,
        },
        signal,
      ),
  );
  const openTickets = useCount(
    'Ticket',
    { customer_id: id, status: { $in: ['open', 'pending'] } },
    ticketsOn,
  );

  const record = customer.data;
  const open = Boolean(
    record &&
    !customer.loading &&
    !customer.error &&
    !customer.lastError &&
    !isErased(record) &&
    !text(record['merged_into_id']),
  );
  const name = record ? pickRecordLabel(record) : 'Customer';
  const subtitle = record
    ? [
        text(record['customer_number']) && `#${text(record['customer_number'])}`,
        text(record['email']),
      ]
        .filter(Boolean)
        .join(' · ')
    : undefined;

  const setTab = (next: string) => {
    if (next !== tab) guard(() => writeTab(next, { push: true, resets: ['show'] }));
  };
  const switchCustomer = (next: string) => {
    if (!next || next === id) return;
    const currentTab = tab === 'overview' ? '' : `&tab=${encodeURIComponent(tab)}`;
    guard(() => void navigate(profilePath(next) + currentTab));
  };
  const refresh = () => {
    customer.reload();
    loyalty.reload();
    membership.reload();
    orders.reload();
    unpaid.reload();
    openTickets.reload();
    lifetime.reload();
    for (const read of ['activity', 'interactions', 'statement']) {
      invalidateErpResources(`customers:${read}:${id}:`);
    }
  };
  usePageKeys(
    {
      r: { run: refresh, label: 'Refresh customer' },
      ...(can('customers:edit') && open
        ? {
            e: {
              run: () =>
                void navigate(
                  `${erpModulePath('customers', 'directory')}?record=${encodeURIComponent(id)}`,
                ),
              label: 'Edit customer details',
            },
          }
        : {}),
    },
    Boolean(record),
  );

  return (
    <ErpPage
      size="default"
      icon={UserRoundIcon}
      eyebrow="Customer profile"
      title={record ? name : 'Customer'}
      description={subtitle || undefined}
      actions={
        <>
          {record && <RecordActions entity="Customer" record={record} onChanged={refresh} />}
          {record && <RecordTemplateButton entity="Customer" record={record} />}
          <PrivacyRequestLink kind="customer" id={id} record={record} />
          {record && open && can('customers:archive') && (
            <Btn
              variant="quiet"
              icon={<MergeIcon className="size-3.5" />}
              onClick={() => setMerging(true)}
            >
              Merge
            </Btn>
          )}
          {can('customers:edit') && open && (
            <>
              <BalanceActions customerId={id} name={name} record={record} onPosted={refresh} />
              <ButtonLink
                variant="quiet"
                to={`${erpModulePath('customers', 'portal')}?id=${encodeURIComponent(id)}`}
                icon={<GlobeIcon className="size-3.5" />}
              >
                Their page
              </ButtonLink>
              <ButtonLink
                variant="quiet"
                to={`${erpModulePath('customers', 'directory')}?record=${encodeURIComponent(id)}`}
                icon={<PencilIcon className="size-3.5" />}
              >
                Edit details
              </ButtonLink>
            </>
          )}
          <RefreshButton
            loading={customer.loading}
            onClick={refresh}
            updatedAt={(
              [
                [true, customer],
                [loyaltyOn, loyalty],
                [membershipsOn, membership],
                [ordersOn, orders],
                [invoicesOn, unpaid],
                [ticketsOn, openTickets],
                [lifetimeOn, lifetime],
              ] as const
            ).flatMap(([enabled, read]) => (enabled ? [read.updatedAt] : []))}
          />
        </>
      }
    >
      {customer.error && !record ? (
        <RecordLoadFailed
          noun="customer"
          record={customer}
          back={{ to: erpModulePath('customers', 'directory'), label: 'All customers' }}
        />
      ) : !record ? (
        <ErpStack role="status" aria-label="Loading the customer">
          <Skeleton className="h-16 w-full" />
          <KpiStripSkeleton count={5} />
          <Skeleton className="h-48 w-full" />
        </ErpStack>
      ) : (
        <ErpStack>
          {customer.data && customer.lastError && (
            <RefreshFailed
              quiet
              what="this customer"
              error={customer.lastError}
              onRetry={customer.reload}
            />
          )}
          <ArchivedRibbon record={record} />
          <ErasedNotice record={record} />
          <MergedNotice record={record} />
          <RecordAutomationBar entity="Customer" recordId={id} recordLabel={name} record={record} />
          <CustomerBand
            name={name}
            record={record}
            lastBought={lifetimeOn ? lifetime.data?.last : undefined}
          />

          <AccountStanding
            record={record}
            lifetime={lifetimeOn ? lifetime : null}
            loyalty={loyaltyOn ? loyalty : null}
            orders={ordersOn ? orders : null}
            unpaid={invoicesOn ? unpaid : null}
            openTickets={ticketsOn ? openTickets : null}
            busy={customer.loading}
          />

          <ErpToolbar
            label="Profile navigation"
            sticky
            start={
              <Segments label="Profile sections" value={tab} onChange={setTab} options={tabs} />
            }
            end={
              can('customers:view') && (
                <div className="w-full sm:w-56">
                  <RefPicker
                    entity="Customer"
                    name="switchCustomer"
                    label="Switch customer"
                    value=""
                    onChange={switchCustomer}
                    placeholder="Switch customer"
                  />
                </div>
              )
            }
          />

          {tab === 'overview' && (
            <ProfileOverview
              customerId={id}
              record={record}
              membership={membershipsOn ? membership : null}
              onChanged={refresh}
              onSeeAllActivity={() => setTab('activity')}
              onSeeAllInteractions={() => setTab('interactions')}
            />
          )}

          {tab === 'activity' && <ActivityTimeline customerId={id} />}

          {isDocumentTab(tab) && <CustomerDocuments kind={tab} customerId={id} name={name} />}

          <RecordTab entity="Customer" record={record} tab={tab} onChanged={refresh} />

          {tab === 'interactions' && (
            <InteractionsPanel
              customerId={id}
              canLog={can('customers:edit') && open}
              guard={guard}
              onDraftChange={setDrafting}
            />
          )}
        </ErpStack>
      )}
      {prompt}
      {merging && open && can('customers:archive') && (
        <MergeSheet
          first={id}
          onClose={() => setMerging(false)}
          onMerged={(kept) => {
            setMerging(false);
            if (kept === id) refresh();
            else void navigate(profilePath(kept));
          }}
        />
      )}
    </ErpPage>
  );
}
