import { useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { CreditCardIcon, ExternalLinkIcon, ReceiptIcon, SparklesIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  RADIUS_SHELL,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { useReviewResource } from '@erp/components/useReviewResource';
import { matchTerms } from '@erp/kit/termSearch';
import {
  useErpCan,
  useErpIsPlatformOwner,
  useErpIsSystemWorkspace,
  useErpRole,
} from '@erp/hooks/useErpSession';
import { isWorkspaceOwner } from '../lib/workspaceAdmin';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile, StatTileSkeleton, type TileTone } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed, SearchField } from '@erp/components/HubParts';
import {
  getBillingCustomer,
  getSubscription,
  listInvoices,
  listPaymentMethods,
  listPlans,
  openBillingPortal,
} from '../lib/workspace';
import {
  billingRenewal,
  billingStatus,
  daysUntil,
  formatCents,
  type BillingTone,
} from '../lib/workspaceAdmin';
import { errorText, formatDay as day } from '../lib/format';
import { BillingContactDetails, INVOICE_COLUMNS, PlanCards } from './BillingSections';

const TILE_TONE: Record<BillingTone, TileTone> = {
  good: 'good',
  warn: 'warn',
  bad: 'bad',
  muted: 'neutral',
  accent: 'neutral',
};

/**
 * `/erp/access/billing` (linear-erp `CompanyHubBilling`): the workspace's
 * plan and subscription, invoices, and payment method. Changes happen in the
 * billing portal.
 */
export default function BillingPage() {
  const can = useErpCan();
  const role = useErpRole();
  const isPlatformOwner = useErpIsPlatformOwner();
  const isSystemWorkspace = useErpIsSystemWorkspace();
  const isPlatformFullAccess = isPlatformOwner || isSystemWorkspace;
  const platformAccessTitle = isPlatformOwner
    ? 'Platform Owner · Full access'
    : 'LinearBits Platform · Full access';
  const ownsWorkspace = isWorkspaceOwner(role);
  const toast = useToast();
  // The subscription pays for every company: only the workspace owner opens the portal.
  const canManage = can('billing:update') && ownsWorkspace && !isPlatformFullAccess;
  const [opening, setOpening] = useState(false);
  const openingPortal = useRef(false);
  const [query, setQuery] = useState('');
  const [invoiceStatus, setInvoiceStatus] = useState('');
  const [dueFirst, setDueFirst] = useState(false);

  const subscription = useReviewResource(
    isPlatformFullAccess ? null : 'access:billing:subscription',
    getSubscription,
  );
  const customer = useReviewResource(
    isPlatformFullAccess ? null : 'access:billing:customer',
    getBillingCustomer,
  );
  const methods = useReviewResource(
    isPlatformFullAccess ? null : 'access:billing:methods',
    listPaymentMethods,
  );
  const invoices = useReviewResource(
    isPlatformFullAccess ? null : 'access:billing:invoices',
    listInvoices,
  );
  const plans = useReviewResource(isPlatformFullAccess ? null : 'access:billing:plans', listPlans);

  const sub = subscription.data ?? null;
  const subFailed = Boolean(subscription.error) && subscription.data === undefined;
  const status = billingStatus(sub?.status);
  const renewal = billingRenewal(sub);
  const ending = Boolean(sub?.cancelAtPeriodEnd) && !renewal.ended;
  const endedOn = sub ? sub.endedAt || sub.canceledAt || sub.currentPeriodEnd : '';
  const plan = plans.data?.find((p) => p.code === sub?.planCode);
  const card = methods.data?.find((m) => m.isDefault) ?? methods.data?.[0];
  const renewIn = daysUntil(sub?.currentPeriodEnd);
  const trialIn = daysUntil(sub?.trialEnd);
  const all = invoices.data?.items ?? [];
  const openInvoices = all.filter((i) => i.status === 'open');
  const invoiceError = invoices.lastError ?? invoices.error;
  const incomplete =
    invoices.data?.truncated || openInvoices.some((i) => !i.currency || i.amountRemaining === null);
  const owed = new Map<string, number>();
  for (const invoice of openInvoices) {
    if (invoice.amountRemaining)
      owed.set(invoice.currency, (owed.get(invoice.currency) ?? 0) + invoice.amountRemaining);
  }
  const balance = [...owed].map(([code, amount]) => formatCents(amount, code)).join(' · ');
  const matches = matchTerms(query);
  const displayed = all.filter(
    (i) =>
      (!invoiceStatus || i.status === invoiceStatus) &&
      matches(i.id, i.currency, i.dueDate, i.paidAt, i.periodStart, i.periodEnd),
  );
  if (dueFirst) displayed.sort((a, b) => (a.dueDate || '9999').localeCompare(b.dueDate || '9999'));
  const portalReady =
    canManage && customer.data && !customer.loading && !customer.error && !customer.lastError;

  const reload = () => {
    subscription.reload();
    customer.reload();
    methods.reload();
    invoices.reload();
    plans.reload();
  };

  const openPortal = async () => {
    if (!portalReady || openingPortal.current) return;
    openingPortal.current = true;
    setOpening(true);
    try {
      window.location.assign(await openBillingPortal(window.location.href));
    } catch (err) {
      openingPortal.current = false;
      toast.push(errorText(err, 'The billing portal is not available right now.'), 'error');
      setOpening(false);
    }
  };

  const allFailed =
    subscription.error && customer.error && invoices.error && !sub && !invoices.data;

  if (isPlatformFullAccess) {
    return (
      <ErpPage
        size="large"
        icon={ReceiptIcon}
        eyebrow="Workspace"
        title="Billing"
        description={`${platformAccessTitle} — no subscription or trial limits apply.`}
      >
        <ErpStack>
          <ErpSection title={platformAccessTitle} icon={SparklesIcon} padded landmark>
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              All ERP modules, companies, seats, and registers are unlocked for this platform
              account. No subscription or trial upgrade is required.
            </p>
          </ErpSection>
        </ErpStack>
      </ErpPage>
    );
  }

  return (
    <ErpPage
      size="large"
      icon={ReceiptIcon}
      eyebrow="Workspace"
      title="Billing"
      description="Your plan and subscription, invoices, and the card on file. Manage them in the secure billing portal."
      actions={
        <>
          <RefreshButton
            loading={
              subscription.loading ||
              invoices.loading ||
              customer.loading ||
              methods.loading ||
              plans.loading
            }
            onClick={reload}
            updatedAt={[
              subscription.updatedAt,
              customer.updatedAt,
              methods.updatedAt,
              invoices.updatedAt,
              plans.updatedAt,
            ]}
          />
          {portalReady && (
            <Btn
              variant="primary"
              icon={<ExternalLinkIcon className="size-3.5" />}
              loading={opening}
              onClick={() => void openPortal()}
            >
              Manage billing
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        {allFailed ? (
          <LoadFailed title="Billing could not load" error={subscription.error} onRetry={reload} />
        ) : (
          <>
            {sub &&
              (status.tone === 'bad' ||
                ending ||
                renewal.ended ||
                (sub.status === 'trialing' && trialIn !== null)) && (
                <p
                  role="status"
                  className={cn(
                    chromeText.sm,
                    RADIUS_SHELL,
                    'border px-3 py-2',
                    status.tone === 'bad'
                      ? 'border-bad/40 bg-badbg text-bad'
                      : ending || renewal.ended
                        ? 'border-warn/40 bg-warnbg text-warn'
                        : 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]',
                  )}
                >
                  {status.tone === 'bad'
                    ? `The last payment did not go through${balance && !invoiceError && !incomplete ? `: ${balance} is due` : ''}. Update the card in the billing portal to keep the workspace running.`
                    : renewal.ended
                      ? `The subscription ended on ${day(endedOn)} and will not renew.`
                      : ending
                        ? `The subscription ends on ${day(sub.currentPeriodEnd)} and will not renew.`
                        : `The trial ends ${trialIn !== null && trialIn > 0 ? `in ${countOf(trialIn, 'day')}` : 'today'} (${day(sub.trialEnd)}).`}
                </p>
              )}

            <KpiRow
              label="Billing at a glance"
              className="xl:grid-cols-5"
              busy={subscription.loading || methods.loading || invoices.loading}
            >
              {subscription.data !== undefined || subscription.error ? (
                <>
                  <StatTile
                    label="Plan"
                    value={subFailed ? '—' : (plan?.name ?? (sub?.planCode || 'None'))}
                    hint={
                      subFailed
                        ? 'Could not load'
                        : sub
                          ? `${countOf(plan?.modules.length ?? 0, 'app')} included`
                          : 'No paid plan'
                    }
                  />
                  <StatTile
                    label="Status"
                    value={subFailed ? '—' : status.label}
                    tone={TILE_TONE[status.tone]}
                    hint={renewal.hint}
                  />
                  <StatTile
                    label={renewal.label}
                    value={sub ? day(renewal.ended ? endedOn : sub.currentPeriodEnd) : '—'}
                    hint={
                      !renewal.ended && renewIn !== null && renewIn >= 0
                        ? `In ${countOf(renewIn, 'day')}`
                        : undefined
                    }
                  />
                </>
              ) : (
                [0, 1, 2].map((n) => <StatTileSkeleton key={n} />)
              )}
              {methods.data || methods.error ? (
                <StatTile
                  label="Card on file"
                  value={card?.last4 ? `•••• ${card.last4}` : methods.data ? 'None' : '—'}
                  hint={
                    card?.brand
                      ? `${card.brand.toUpperCase()} · expires ${String(card.expMonth).padStart(2, '0')}/${String(card.expYear).slice(-2)}`
                      : methods.data
                        ? 'Add one in the portal'
                        : 'Could not load'
                  }
                />
              ) : (
                <StatTileSkeleton />
              )}
              {invoices.data || invoiceError ? (
                <StatTile
                  label="Outstanding"
                  value={invoiceError || incomplete ? '—' : balance || 'Nothing'}
                  hint={
                    invoiceError
                      ? 'Could not load'
                      : incomplete
                        ? 'Incomplete invoice data'
                        : `${formatCount(openInvoices.length)} open ${plural(openInvoices.length, 'invoice')}`
                  }
                  tone={invoiceError || incomplete ? 'neutral' : balance ? 'warn' : 'good'}
                />
              ) : (
                <StatTileSkeleton />
              )}
            </KpiRow>

            <ErpSection
              title="Invoices"
              icon={ReceiptIcon}
              count={invoices.data ? displayed.length : undefined}
              description={
                invoices.data?.truncated
                  ? `Showing ${formatCount(all.length)} of ${formatCount(invoices.data.total)} invoices. Refresh before using balances.`
                  : undefined
              }
              landmark
            >
              {invoiceError && (
                <LoadFailed
                  bare
                  title="Invoices could not load"
                  error={invoiceError}
                  onRetry={invoices.reload}
                />
              )}
              {all.length > 0 && (
                <ErpToolbar
                  label="Invoice filters"
                  start={
                    <>
                      <SearchField
                        label="Find invoices"
                        placeholder="Invoice, currency or date"
                        value={query}
                        onChange={setQuery}
                      />
                      <select
                        aria-label="Invoice status"
                        className={cn(INPUT_CLS, 'w-auto')}
                        value={invoiceStatus}
                        onChange={(event) => setInvoiceStatus(event.target.value)}
                      >
                        <option value="">All statuses</option>
                        {[...new Set(all.map((i) => i.status).filter(Boolean))].map((status) => (
                          <option key={status} value={status}>
                            {status}
                          </option>
                        ))}
                      </select>
                      <select
                        aria-label="Invoice order"
                        className={cn(INPUT_CLS, 'w-auto')}
                        value={dueFirst ? 'due' : ''}
                        onChange={(event) => setDueFirst(event.target.value === 'due')}
                      >
                        <option value="">Newest first</option>
                        <option value="due">Due date first</option>
                      </select>
                      {(query || invoiceStatus || dueFirst) && (
                        <Btn
                          variant="quiet"
                          onClick={() => {
                            setQuery('');
                            setInvoiceStatus('');
                            setDueFirst(false);
                          }}
                        >
                          Reset invoices
                        </Btn>
                      )}
                    </>
                  }
                />
              )}
              {(!invoiceError || invoices.data) && (
                <DataTable
                  label="Invoices"
                  columns={INVOICE_COLUMNS}
                  rows={displayed}
                  rowKey={(inv, i) => inv.id || String(i)}
                  loading={invoices.loading && !invoices.data}
                  empty={{
                    icon: <ReceiptIcon />,
                    title: all.length ? 'No matching invoices' : 'No invoices yet',
                    hint: all.length
                      ? 'Try another status or search.'
                      : 'Invoices appear here after the first billing period.',
                  }}
                />
              )}
            </ErpSection>

            {!ownsWorkspace && (
              <p
                role="status"
                className={cn(
                  chromeText.sm,
                  RADIUS_SHELL,
                  'border border-edge bg-panel2 px-3 py-2 text-ink2',
                )}
              >
                Workspace billing and plan changes are managed by the workspace owner.
              </p>
            )}
            <ErpColumns template="minmax(0, 1.4fr) minmax(0, 1fr)">
              <ErpSection
                title="Plans"
                icon={SparklesIcon}
                count={plans.data?.length}
                padded
                landmark
              >
                {plans.error && !plans.data ? (
                  <LoadFailed
                    bare
                    title="Plans could not load"
                    error={plans.error}
                    onRetry={plans.reload}
                  />
                ) : !plans.data ? (
                  <Skeleton className="h-28 w-full" ariaLabel="Loading plans" />
                ) : plans.data.length === 0 ? (
                  <EmptyState
                    icon={<SparklesIcon />}
                    title="No plans listed"
                    hint="Plans on offer appear here once billing is set up."
                  />
                ) : (
                  <PlanCards plans={plans.data} currentCode={sub?.planCode} />
                )}
              </ErpSection>
              <ErpSection title="Billing contact" icon={CreditCardIcon} padded landmark>
                {customer.error && !customer.data ? (
                  <LoadFailed
                    bare
                    title="The billing contact could not load"
                    error={customer.error}
                    onRetry={customer.reload}
                  />
                ) : customer.data === undefined ? (
                  <Skeleton className="h-24 w-full" ariaLabel="Loading the billing contact" />
                ) : customer.data === null ? (
                  <EmptyState
                    icon={<CreditCardIcon />}
                    title="No billing account yet"
                    hint="One is created with the first subscription."
                  />
                ) : (
                  <BillingContactDetails customer={customer.data} methods={methods.data ?? []} />
                )}
                <p className={cn(chromeText.xs, 'mt-3 text-ink3')}>
                  {'How much the workspace holds is on '}
                  <Link
                    to={erpModulePath('access', 'usage')}
                    className={cn(focusRing, 'font-medium text-[var(--eh-ink)] hover:underline')}
                  >
                    Usage
                  </Link>
                  .
                </p>
              </ErpSection>
            </ErpColumns>
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
