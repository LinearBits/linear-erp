import { useState } from 'react';
import { Link } from 'react-router-dom';
import {
  BellRingIcon,
  CalendarXIcon,
  CircleCheckIcon,
  HourglassIcon,
  MailIcon,
  PhoneCallIcon,
  UsersIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayLongLabel, dayMediumLabel, localDayOf } from '@erp/kit/days';
import { formatCount, formatMoney } from '@erp/kit/format';
import { canReadModuleSettings } from '@erp/kit/settingsPermissions';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField } from '@erp/components/HubParts';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Sheet } from '@erp/components/Sheet';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import {
  activeStages,
  accountName,
  customerPath,
  daysLabel,
  lastTouch,
  payInvoicePath,
  policyNote,
  stageCopy,
  type CollectionAccount,
  type CollectionsWorklist,
  type OverdueDoc,
} from '../lib/collections';
import { financePath } from '../lib/links';
import { CollectionHistory } from '../components/CollectionHistory';
import { LogContactSheet } from '../components/LogContactSheet';
import { SendNoticeSheet } from '../components/SendNoticeSheet';

const accountKey = (account: CollectionAccount) => account.party_id;
const docKey = (doc: OverdueDoc) => doc.id;
const nameOf = accountName;
const SETTINGS_PATH = erpModulePath('settings', 'configure/collections');

/**
 * Who to chase for payment, in order (`getCollectionsWorklist`): the
 * customers with invoices past due, the money that has waited longest first,
 * each at the stage its oldest invoice has reached. Credit notes and
 * unapplied payments are taken off a customer's oldest invoices first. A
 * reminder is read and emailed from here, and what the customer answers is
 * kept in their log.
 */
export default function CollectionsPage() {
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const can = useErpCan();
  const mayWrite = can('invoice:edit');
  const [open, setOpen] = useState<string | null>(null);
  const [writing, setWriting] = useState<'notice' | 'contact' | null>(null);
  const [query, setQuery] = useState('');
  const [stage, setStage] = useState('');
  const [followUp, setFollowUp] = useState('');
  const resource = useErpResource('entity:Invoice:collections', (signal) =>
    callErpFunction<CollectionsWorklist>('getCollectionsWorklist', {}, signal),
  );
  const worklist = resource.data;
  const summary = worklist?.summary;
  const openAccount = worklist?.accounts.find((account) => account.party_id === open);
  const term = query.trim().toLowerCase();
  const visible = (worklist?.accounts ?? []).filter((account) => {
    if (stage && account.stage !== stage) return false;
    if (followUp === 'limit' && !account.over_credit_limit) return false;
    if (followUp === 'untouched' && (account.last_notice || account.last_contact)) return false;
    if (followUp === 'missed') {
      const promise = account.last_contact;
      if (
        promise?.outcome !== 'promised' ||
        !promise.promised_date ||
        promise.promised_date >= (worklist?.as_of ?? '')
      )
        return false;
    }
    return (
      !term ||
      [
        nameOf(account),
        account.email,
        account.phone,
        ...account.invoices.map((doc) => doc.number),
      ].some((value) => value.toLowerCase().includes(term))
    );
  });
  const clearFilters = () => {
    setQuery('');
    setStage('');
    setFollowUp('');
  };

  const columns: readonly DataTableColumn<CollectionAccount>[] = [
    {
      key: 'customer',
      header: 'Customer',
      render: (account) => (
        <span className="flex min-w-0 flex-col">
          <span className="truncate text-ink">{nameOf(account)}</span>
          {(account.email || account.phone) && (
            <span className={cn(chromeText.xs, 'truncate text-ink3')}>
              {[account.email, account.phone].filter(Boolean).join(' · ')}
            </span>
          )}
        </span>
      ),
    },
    {
      key: 'stage',
      header: 'Stage',
      render: (account) => {
        const copy = stageCopy(account.stage);
        return (
          <span className="inline-flex flex-wrap items-center gap-1.5">
            <Chip tone={copy.tone} icon={null}>
              {copy.label}
            </Chip>
            {account.over_credit_limit && (
              <Chip tone="bad" icon={null}>
                Over credit limit
              </Chip>
            )}
          </span>
        );
      },
    },
    {
      key: 'oldest',
      header: 'Oldest invoice',
      render: (account) => (
        <span className="flex flex-col">
          <span>{daysLabel(account.days_overdue)} overdue</span>
          <span className={cn(chromeText.xs, 'text-ink3')}>
            Due {dayLongLabel(account.oldest_due)}
          </span>
        </span>
      ),
    },
    {
      key: 'last',
      header: 'Last contact',
      render: (account) => {
        const last = lastTouch(account, dayMediumLabel);
        return last ? (
          <span className="flex flex-col">
            <span>{last.text}</span>
            <span className={cn(chromeText.xs, 'text-ink3')}>
              {dayLongLabel(localDayOf(last.at) ?? '')}
            </span>
          </span>
        ) : (
          <span className="text-ink3">None yet</span>
        );
      },
    },
    {
      key: 'docs',
      header: 'Invoices',
      align: 'right',
      render: (account) => <span className="erp-num">{formatCount(account.overdue_docs)}</span>,
    },
    {
      key: 'overdue',
      header: 'Overdue',
      align: 'right',
      render: (account) => (
        <span className="erp-num font-semibold text-ink">{money(account.overdue)}</span>
      ),
    },
    {
      key: 'outstanding',
      header: 'Owes in all',
      align: 'right',
      render: (account) => <span className="erp-num">{money(account.outstanding)}</span>,
    },
  ];

  const docColumns: readonly DataTableColumn<OverdueDoc>[] = [
    {
      key: 'number',
      header: 'Invoice',
      render: (doc) => <span className="text-ink">{doc.number || doc.id}</span>,
    },
    {
      key: 'due',
      header: 'Due',
      render: (doc) => (
        <span className="flex flex-col">
          <span>{dayLongLabel(doc.due)}</span>
          <span className={cn(chromeText.xs, 'text-ink3')}>
            {daysLabel(doc.days_overdue)} overdue
          </span>
        </span>
      ),
    },
    {
      key: 'amount',
      header: 'To collect',
      align: 'right',
      render: (doc) => <span className="erp-num">{money(doc.amount)}</span>,
    },
    {
      key: 'pay',
      header: 'Record payment',
      headerHidden: true,
      align: 'right',
      render: (doc) =>
        openAccount ? (
          <Link
            to={payInvoicePath(openAccount, doc)}
            className={cn(
              chromeText.sm,
              'text-accent underline-offset-2 hover:underline',
              focusRing,
            )}
          >
            Record payment
          </Link>
        ) : null,
    },
  ];

  const stages = summary ? activeStages(summary) : [];

  return (
    <ErpPage
      icon={BellRingIcon}
      eyebrow="Finance"
      title="Collections"
      description="Who to chase for payment first."
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'finance.payment_terms',
              title: 'Payment terms rule',
            }}
          >
            Payment terms flow
          </LogicFlowButton>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'finance.payment_allocation',
              title: 'Payment allocation rule',
            }}
          >
            Allocation flow
          </LogicFlowButton>
          <ButtonLink size="sm" variant="quiet" to={financePath('ar-aging')}>
            Receivables aging
          </ButtonLink>
          <ButtonLink size="sm" variant="quiet" to={financePath('cash-forecast')}>
            Cash forecast
          </ButtonLink>
          <RefreshButton
            loading={resource.loading}
            onClick={resource.reload}
            updatedAt={resource.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {resource.data && resource.lastError && (
          <RefreshFailed
            quiet
            what="the collections worklist"
            error={resource.lastError}
            onRetry={resource.reload}
          />
        )}
        {resource.error !== null && !worklist && (
          <LoadFailed
            title="Could not load the collections worklist"
            error={resource.error}
            onRetry={resource.reload}
          />
        )}
        {(worklist || resource.loading) && (
          <KpiRow label="Collections summary">
            {summary ? (
              <>
                <StatTile
                  label="Overdue"
                  value={money(summary.overdue)}
                  hint={
                    summary.overdue
                      ? `${summary.overdue_share.toFixed(0)}% of the ${money(summary.outstanding)} owed to you`
                      : `${money(summary.outstanding)} owed, none of it late`
                  }
                  tone={summary.overdue ? 'warn' : 'good'}
                  icon={WalletIcon}
                />
                <StatTile
                  label="Customers to chase"
                  value={formatCount(summary.overdue_accounts)}
                  hint={`Of ${formatCount(summary.accounts)} who owe something`}
                  icon={UsersIcon}
                />
                <StatTile
                  label="Typical delay"
                  value={
                    summary.overdue ? daysLabel(Math.round(summary.average_days_overdue)) : '—'
                  }
                  hint="Days overdue, weighted by the money"
                  icon={HourglassIcon}
                />
                <StatTile
                  label="Furthest along"
                  value={
                    stages.length ? stageCopy(stages[stages.length - 1]?.stage ?? '').label : 'None'
                  }
                  hint={
                    stages.length
                      ? stages
                          .map(
                            (s) =>
                              `${formatCount(s.accounts)} ${stageCopy(s.stage).label.toLowerCase()}`,
                          )
                          .join(' · ')
                      : 'No account is past due'
                  }
                  tone={stages.some((s) => s.stage === 'escalate') ? 'bad' : 'neutral'}
                  icon={CalendarXIcon}
                />
              </>
            ) : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
          </KpiRow>
        )}
        {worklist && (
          <ErpPanel title="Worklist" collapsible={false}>
            {worklist.accounts.length > 0 && (
              <ErpToolbar
                label="Find overdue accounts"
                start={
                  <>
                    <SearchField
                      label="Search collections"
                      placeholder="Customer, invoice or contact"
                      value={query}
                      onChange={setQuery}
                      onClear={() => setQuery('')}
                      className="w-56 max-w-full"
                      slashFocus
                    />
                    <select
                      aria-label="Collection stage"
                      className={cn(INPUT_CLS, 'w-auto max-w-full')}
                      value={stage}
                      onChange={(event) => setStage(event.target.value)}
                    >
                      <option value="">All stages</option>
                      {stages.map(({ stage: key }) => (
                        <option key={key} value={key}>
                          {stageCopy(key).label}
                        </option>
                      ))}
                    </select>
                    <select
                      aria-label="Follow-up needed"
                      className={cn(INPUT_CLS, 'w-auto max-w-full')}
                      value={followUp}
                      onChange={(event) => setFollowUp(event.target.value)}
                    >
                      <option value="">All accounts</option>
                      <option value="untouched">No contact yet</option>
                      <option value="limit">Over credit limit</option>
                      <option value="missed">Past promised date</option>
                    </select>
                    {(term || stage || followUp) && (
                      <span role="status" className={cn(chromeText.sm, 'text-ink3')}>
                        {formatCount(visible.length)} of {formatCount(worklist.accounts.length)}{' '}
                        shown
                      </span>
                    )}
                  </>
                }
                end={
                  can('reports:export') && (
                    <ReportCsvButton
                      title="Collections"
                      label="Download worklist"
                      csvOnly
                      disabled={!visible.length || resource.loading || Boolean(resource.lastError)}
                      header={[
                        'As of',
                        'Customer',
                        'Stage',
                        'Oldest due',
                        'Days overdue',
                        'Overdue invoices',
                        'Overdue',
                        'Outstanding',
                        'Currency',
                      ]}
                      rows={() =>
                        visible.map((account) => [
                          worklist.as_of,
                          nameOf(account),
                          stageCopy(account.stage).label,
                          account.oldest_due,
                          account.days_overdue,
                          account.overdue_docs,
                          account.overdue,
                          account.outstanding,
                          currency,
                        ])
                      }
                    />
                  )
                }
              />
            )}
            <DataTable
              label="Customers with invoices past due"
              columns={columns}
              rows={visible}
              rowKey={accountKey}
              onRowActivate={(account) => setOpen(account.party_id)}
              activeKey={open ?? undefined}
              empty={
                worklist.accounts.length
                  ? {
                      icon: <UsersIcon />,
                      title: 'No matching accounts',
                      hint: 'Try a different customer, invoice or follow-up.',
                      action: (
                        <Btn variant="quiet" onClick={clearFilters}>
                          Clear filters
                        </Btn>
                      ),
                    }
                  : {
                      icon: <CircleCheckIcon />,
                      title: 'Nobody to chase',
                      hint: 'No customer has an invoice past its due day.',
                    }
              }
            />
            <p className={cn(chromeText.sm, 'mt-2 mb-0 text-ink3')}>
              {worklist.truncated ? 'Showing the heaviest accounts only. ' : ''}
              {policyNote(worklist.policy)}{' '}
              {worklist.automatic
                ? 'Reminders are emailed automatically.'
                : 'Reminders are sent only when you send them.'}
              {canReadModuleSettings('collections', can) && (
                <>
                  {' '}
                  <Link
                    to={SETTINGS_PATH}
                    className={cn('text-accent underline-offset-2 hover:underline', focusRing)}
                  >
                    Change this
                  </Link>
                </>
              )}
            </p>
          </ErpPanel>
        )}
      </ErpStack>
      <Sheet
        size="lg"
        open={openAccount !== undefined && writing === null}
        onClose={() => setOpen(null)}
        title={openAccount ? nameOf(openAccount) : ''}
        subtitle={
          openAccount
            ? [openAccount.email, openAccount.phone].filter(Boolean).join(' · ') || undefined
            : undefined
        }
        footer={
          openAccount?.party_id && mayWrite ? (
            <>
              <Btn
                variant="quiet"
                icon={<PhoneCallIcon className="size-3.5" />}
                onClick={() => setWriting('contact')}
              >
                Log a call or promise
              </Btn>
              <Btn
                variant="primary"
                icon={<MailIcon className="size-3.5" />}
                onClick={() => setWriting('notice')}
              >
                Send reminder
              </Btn>
            </>
          ) : undefined
        }
      >
        {openAccount && (
          <div className="flex flex-col gap-3 p-4">
            <p className={cn(chromeText.sm, 'm-0 text-ink')}>
              <Chip tone={stageCopy(openAccount.stage).tone} icon={null}>
                {stageCopy(openAccount.stage).label}
              </Chip>{' '}
              {stageCopy(openAccount.stage).action}
            </p>
            {openAccount.over_credit_limit && (
              <p className={cn(chromeText.sm, 'm-0 text-bad')}>
                This customer owes more than their credit limit.
              </p>
            )}
            <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
              {money(openAccount.overdue)} overdue of {money(openAccount.outstanding)} owed
              {openAccount.not_yet_due ? `; ${money(openAccount.not_yet_due)} is not due yet` : ''}
              {openAccount.credits
                ? `. ${money(openAccount.credits)} of credit was taken off the oldest invoices`
                : ''}
              .
            </p>
            <DataTable
              label="Overdue invoices"
              columns={docColumns}
              rows={openAccount.invoices}
              rowKey={docKey}
              empty={{ icon: <CircleCheckIcon />, title: 'No overdue invoices' }}
            />
            {openAccount.overdue_docs > openAccount.invoices.length && (
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                Showing the {openAccount.invoices.length} oldest of {openAccount.overdue_docs}.
              </p>
            )}
            {openAccount.party_id && <CollectionHistory customerId={openAccount.party_id} />}
            {openAccount.party_id && (
              <ButtonLink variant="quiet" to={customerPath(openAccount.party_id)}>
                Open the customer
              </ButtonLink>
            )}
          </div>
        )}
      </Sheet>
      {openAccount && writing === 'notice' && (
        <SendNoticeSheet account={openAccount} onClose={() => setWriting(null)} />
      )}
      {openAccount && writing === 'contact' && (
        <LogContactSheet account={openAccount} onClose={() => setWriting(null)} />
      )}
    </ErpPage>
  );
}
