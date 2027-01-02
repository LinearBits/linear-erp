import { useState, type ReactNode } from 'react';
import { Link, useParams } from 'react-router-dom';
import {
  ArrowLeftIcon,
  CoinsIcon,
  LinkIcon,
  PackageCheckIcon,
  PackageXIcon,
  PencilIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { linePicksText } from '@erp/kit/trackingPicks';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useActionAvailable } from '@erp/hooks/useErpActionContext';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ArchivedRibbon } from '@erp/components/ArchivedRibbon';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatusChip, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { CustomFieldsSection } from '@erp/components/CustomFields';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { RMA_STEPS } from '../lib/actions';
import {
  adjustmentPath,
  conditionLabel,
  dispositionLabel,
  endedBefore,
  requestItem,
  resultLinks,
  returnQuantity,
  sourceLink,
  type RequestItem,
  type ReturnSource,
} from '../lib/returnRequest';
import { priorityOption, rmaEligibilitySummary } from '../lib/returnsHub';
import { RMA_OUTCOMES, RMA_REQUEST_STATUSES } from '../lib/statuses';
import { LinkDocumentSheet } from '../components/LinkDocumentSheet';
import { ReceiveSheet } from '../components/ReceiveSheet';
import { SettleSheet } from '../components/SettleSheet';
import { StepSheet } from '../components/StepSheet';
import { errorText } from '../components/shared';

const REQUESTS = erpModulePath('returns', 'rma-requests');
const LINK = 'rounded text-[var(--eh-ink,var(--accent))] hover:underline';
/** What settling a request changes, for the screens that show it. */
const TOUCHED = [
  'Invoice',
  'Return',
  'Payment',
  'SalesOrder',
  'Customer',
  'Sale',
  'Stock',
  'RmaItem',
];

const str = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

type Open = 'receive' | 'settle' | 'link' | ErpEntityAction | null;

/**
 * `/erp/returns/requests/:id`: one return request from its approval to its
 * end. What arrived is recorded by item and condition, and settling it makes
 * the refund, credit or replacement, which this page then links to.
 */
export default function ReturnRequestPage() {
  const { id = '' } = useParams<{ id: string }>();
  const toast = useToast();
  const can = useErpCan();
  const available = useActionAvailable();
  const companyCurrency = useErpCurrency();
  const [open, setOpen] = useState<Open>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const request = useErpResource(id ? `entity:RmaRequest:page:${id}` : null, async (signal) => {
    const page = await listEntities('RmaRequest', { size: 1, filter: { id }, signal });
    return page.items[0] ?? null;
  });
  const goods = useErpResource(id ? `entity:RmaRequest:items:${id}` : null, async (signal) => {
    const page = await listEntities('RmaItem', {
      size: 500,
      filter: { rma_request_id: id },
      sort: 'created_at',
      fields: [
        'id',
        'product_name',
        'sku',
        'quantity',
        'unit_price',
        'condition',
        'disposition',
        'source_line',
        'received',
      ],
      signal,
    });
    return page.items.map(requestItem);
  });
  const row = request.data;
  const status = str(row?.['status']).toLowerCase();
  const bought = row ? sourceLink(row) : null;
  const mayEdit = can('rma_requests:edit');
  const settling = mayEdit && (status === 'approved' || status === 'received');
  const source = useErpResource(
    settling && bought ? `entity:RmaRequest:source:${id}:${bought.to}` : null,
    (signal) => callErpFunction<ReturnSource>('getRmaSource', { id }, signal),
  );
  const items = goods.data ?? [];
  const title = str(row?.['request_number']) || 'RMA request';
  const currency = str(row?.['currency']) || companyCurrency;
  const reload = () => {
    request.reload();
    goods.reload();
    source.reload();
  };
  const changed = () => {
    setOpen(null);
    setError(null);
    invalidateErpResources('entity:RmaRequest:');
    invalidateErpResources('entity:RmaItem:');
  };

  const run = async (action: ErpEntityAction, reason = '') => {
    if (!row) return;
    setBusy(action.id);
    setError(null);
    try {
      await action.run(row, reason ? { reason } : {});
      toast.push(action.done, 'success');
      changed();
    } catch (err) {
      setOpen(null);
      setError(errorText(err, 'That step did not go through.'));
    } finally {
      setBusy(null);
    }
  };

  if (row === null)
    return (
      <ErpPage size="default" icon={PackageXIcon} eyebrow="Returns" title="RMA request not found">
        <EmptyState
          title="This request was not found"
          hint="It may belong to another company."
          action={
            <Link to={REQUESTS} className={cn(chromeText.sm, focusRing, LINK)}>
              All RMA requests
            </Link>
          }
        />
      </ErpPage>
    );

  const steps = row
    ? RMA_STEPS.filter(
        (step) => mayEdit && (step.from ?? []).includes(status) && available(step, row),
      )
    : [];
  const statusOption = RMA_REQUEST_STATUSES.find((option) => option.value === status);

  return (
    <ErpPage
      size="default"
      icon={PackageXIcon}
      eyebrow="Returns · RMA request"
      title={title}
      description={str(row?.['reason']) || undefined}
      actions={
        <>
          {status === 'draft' && mayEdit && (
            <ButtonLink
              to={`${REQUESTS}?record=${encodeURIComponent(id)}`}
              icon={<PencilIcon className="size-3.5" />}
            >
              Edit
            </ButtonLink>
          )}
          {settling && status === 'approved' && (
            <Btn
              variant="primary"
              icon={<PackageCheckIcon className="size-3.5" />}
              disabled={!goods.data || busy !== null}
              onClick={() => setOpen('receive')}
            >
              Record what arrived
            </Btn>
          )}
          {settling && status === 'received' && (
            <>
              <Btn
                variant="ghost"
                icon={<PackageCheckIcon className="size-3.5" />}
                disabled={!goods.data || busy !== null}
                onClick={() => setOpen('receive')}
              >
                Change what arrived
              </Btn>
              <Btn
                variant="primary"
                icon={<CoinsIcon className="size-3.5" />}
                disabled={busy !== null || (bought !== null && !source.data)}
                onClick={() => setOpen(bought ? 'settle' : 'link')}
              >
                {bought ? 'Settle' : 'Link and settle'}
              </Btn>
            </>
          )}
          {steps.map((step) => (
            <Btn
              key={step.id}
              variant={
                step.id === 'submit' || step.id === 'approve'
                  ? 'primary'
                  : step.danger
                    ? 'danger'
                    : 'ghost'
              }
              loading={busy === step.id}
              disabled={busy !== null}
              onClick={() => (step.reason ? setOpen(step) : void run(step))}
            >
              {step.label}
            </Btn>
          ))}
          <RefreshButton
            loading={request.loading || goods.loading}
            onClick={reload}
            updatedAt={[request.updatedAt, goods.updatedAt]}
          />
        </>
      }
    >
      <ErpStack tight>
        <Link
          to={REQUESTS}
          className={cn(
            chromeText.xs,
            focusRing,
            'inline-flex w-fit items-center gap-1 rounded text-ink3 hover:text-ink',
          )}
        >
          <ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
          RMA requests
        </Link>
        {row && <ArchivedRibbon record={row} />}
        {row && (
          <RecordAutomationBar
            entity="RmaRequest"
            recordId={id}
            recordLabel={str(row['request_number'])}
            record={row}
          />
        )}
        {error && <ErpFormError>{error}</ErpFormError>}
        {request.error && (
          <LoadFailed
            quiet={Boolean(row)}
            title="Could not load the request."
            error={request.error}
            onRetry={request.reload}
          />
        )}
        {!row && !request.error && <Skeleton className="h-28" ariaLabel="Loading the request" />}
        {row && (
          <ErpSection
            title="Request"
            padded
            collapsible={false}
            actions={statusOption && <StatusChip option={statusOption} />}
          >
            <Facts row={row}>
              {bought ? (
                <Link to={bought.to} className={cn(focusRing, LINK)}>
                  {bought.label}
                </Link>
              ) : settling || status === 'draft' || status === 'submitted' ? (
                <span className="inline-flex flex-wrap items-center gap-2">
                  Not linked yet
                  {mayEdit && (
                    <Btn
                      size="xs"
                      variant="quiet"
                      icon={<LinkIcon className="size-3.5" />}
                      onClick={() => setOpen('link')}
                    >
                      Link a sale or invoice
                    </Btn>
                  )}
                </span>
              ) : (
                '—'
              )}
            </Facts>
          </ErpSection>
        )}
        {source.error && (
          <LoadFailed
            quiet
            title="Could not read the sale or invoice, so this request cannot be settled here."
            error={source.error}
            onRetry={source.reload}
          />
        )}
        {status === 'closed' && row && <Ending row={row} currency={currency} />}
        <ErpSection
          title="Goods"
          count={goods.data ? items.length : undefined}
          padded
          collapsible={false}
        >
          {goods.data && goods.lastError && (
            <RefreshFailed quiet what="the goods" error={goods.lastError} onRetry={goods.reload} />
          )}
          {goods.error && !goods.data ? (
            <LoadFailed
              title="Could not load the goods."
              error={goods.error}
              onRetry={goods.reload}
            />
          ) : !goods.data ? (
            <Skeleton className="h-24" ariaLabel="Loading the goods" />
          ) : items.length === 0 ? (
            <EmptyState
              className="py-4"
              title="No goods on this request yet"
              hint="Add them from RMA items before it is submitted."
            />
          ) : (
            <ul aria-label="Goods" className="m-0 flex list-none flex-col gap-2 p-0">
              {items.map((item) => (
                <Goods key={item.id} item={item} currency={currency} />
              ))}
            </ul>
          )}
        </ErpSection>
        {row && <Earlier row={row} />}
        {row && (
          <CustomFieldsSection entity="RmaRequest" record={row} permission="rma_requests:edit" />
        )}
      </ErpStack>

      {open === 'receive' && (
        <ReceiveSheet
          id={id}
          title={title}
          items={items}
          source={source.data?.lines}
          onClose={() => setOpen(null)}
          onSaved={changed}
        />
      )}
      {open === 'settle' && source.data && (
        <SettleSheet
          id={id}
          title={title}
          source={source.data}
          items={items}
          onClose={() => setOpen(null)}
          onSettled={() => {
            changed();
            TOUCHED.forEach((entity) => invalidateErpResources(`entity:${entity}`));
          }}
        />
      )}
      {open === 'link' && (
        <LinkDocumentSheet id={id} title={title} onClose={() => setOpen(null)} onLinked={changed} />
      )}
      {open !== null && typeof open === 'object' && (
        <StepSheet
          action={open}
          title={`${open.label} ${title}`}
          subtitle={str(row?.['customer_name']) || undefined}
          busy={busy !== null}
          onRun={(reason) => void run(open, reason)}
          onClose={() => setOpen(null)}
        />
      )}
    </ErpPage>
  );
}

function Fact({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'm-0 break-words text-ink')}>{children}</dd>
    </div>
  );
}

function Facts({ row, children }: { readonly row: ErpRecord; readonly children: ReactNode }) {
  const customer = str(row['customer_id']);
  const name = str(row['customer_name']) || 'Customer';
  const policy = rmaEligibilitySummary(row);
  const requested = row['requested_at'];
  return (
    <dl className="m-0 grid grid-cols-2 gap-3 md:grid-cols-4">
      <Fact label="Customer">
        {customer ? (
          <Link
            to={`${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(customer)}`}
            className={cn(focusRing, LINK)}
          >
            {name}
          </Link>
        ) : (
          str(row['customer_name']) || '—'
        )}
      </Fact>
      <Fact label="Bought on">{children}</Fact>
      <Fact label="Requested">
        {isoDayOf(requested) ? (
          <Timestamp value={requested} show="day" />
        ) : (
          <Timestamp value={row['created_at']} show="date" />
        )}
      </Fact>
      <Fact label="Priority">
        <StatusChip option={priorityOption(row['priority'] ?? 'normal')} />
      </Fact>
      {policy && (
        <Fact label="Return policy">
          <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <span>
              {policy.label}
              {policy.reason ? ` — ${policy.reason}` : ''}
            </span>
            <LogicFlowInlineLink
              target={{
                kind: 'rule',
                id: 'rma.eligibility_policy',
                title: 'Return eligibility policy',
                entityType: 'RmaRequest',
                entityId: typeof row['id'] === 'string' ? row['id'] : undefined,
              }}
            >
              View rule flow
            </LogicFlowInlineLink>
          </span>
        </Fact>
      )}
      {str(row['rejection_reason']) && (
        <Fact label="Why it was rejected">{str(row['rejection_reason'])}</Fact>
      )}
      {str(row['description']) && <Fact label="Details">{str(row['description'])}</Fact>}
    </dl>
  );
}

function Ending({
  row,
  currency,
}: {
  readonly row: ErpRecord;
  readonly currency: string | undefined;
}) {
  const outcome = str(row['resolution']);
  const links = resultLinks(row);
  const fee = Number(row['restocking_fee']) || 0;
  return (
    <ErpSection title="How it ended" padded collapsible={false}>
      <dl className="m-0 grid grid-cols-2 gap-3 md:grid-cols-4">
        <Fact label="Ended in">
          {RMA_OUTCOMES.find((option) => option.value === outcome)?.label ?? '—'}
        </Fact>
        <Fact label="Closed">
          <Timestamp value={row['closed_at']} show="date" />
        </Fact>
        {outcome !== 'none' && (
          <Fact label="Given back">
            {formatMoney(Number(row['credited_total']) || 0, currency)}
          </Fact>
        )}
        {fee > 0 && <Fact label="Restocking fee kept">{formatMoney(fee, currency)}</Fact>}
        {str(row['close_reason']) && <Fact label="Reason">{str(row['close_reason'])}</Fact>}
        {links.map((link) => (
          <Fact key={link.key} label={link.key === 'refund_payment' ? 'Paid back' : 'Made'}>
            <Link to={link.to} className={cn(focusRing, LINK)}>
              {link.label}
            </Link>
          </Fact>
        ))}
      </dl>
    </ErpSection>
  );
}

function Goods({
  item,
  currency,
}: {
  readonly item: RequestItem;
  readonly currency: string | undefined;
}) {
  return (
    <li className="rounded-[var(--radius)] border border-edge p-2.5">
      <div className="flex items-baseline justify-between gap-2">
        <p className={cn(chromeText.sm, 'min-w-0 break-words font-medium text-ink')}>{item.name}</p>
        <p className={cn(chromeText.xs, 'shrink-0 text-ink2 tabular-nums')}>
          {[
            `${returnQuantity(item.quantity)} to return`,
            item.unitPrice > 0 ? `sold at ${formatMoney(item.unitPrice, currency)}` : '',
          ]
            .filter(Boolean)
            .join(' · ')}
        </p>
      </div>
      {item.received.length === 0 ? (
        <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>
          {`${conditionLabel(item.condition)} when asked for. Nothing recorded as arrived.`}
        </p>
      ) : (
        <ul
          aria-label={`What arrived of ${item.name}`}
          className="m-0 mt-1 flex list-none flex-col gap-1 p-0"
        >
          {item.received.map((part, index) => (
            <li key={index} className={cn(chromeText.xs, 'text-ink2')}>
              {[
                `${returnQuantity(part.quantity)} ${conditionLabel(part.condition).toLowerCase()}`,
                dispositionLabel(part.disposition),
                linePicksText({ ...part }),
              ]
                .filter(Boolean)
                .join(' · ')}
              {(part.adjustments ?? []).map((adjustment) => (
                <Link
                  key={adjustment.id}
                  to={adjustmentPath(adjustment.id)}
                  className={cn(focusRing, LINK, 'ms-2')}
                >
                  {`Stock adjustment ${adjustment.number}`}
                </Link>
              ))}
            </li>
          ))}
        </ul>
      )}
    </li>
  );
}

function Earlier({ row }: { readonly row: ErpRecord }) {
  const ended = endedBefore(row);
  if (ended.length === 0) return null;
  return (
    <ErpSection title="Ended before" count={ended.length} padded>
      <ul aria-label="Ended before" className="m-0 flex list-none flex-col gap-1 p-0">
        {ended.map((e, index) => (
          <li key={index} className={cn(chromeText.sm, 'text-ink2')}>
            {[
              RMA_OUTCOMES.find((option) => option.value === e.outcome)?.label,
              e.documents,
              `reopened: ${e.reason}`,
            ]
              .filter(Boolean)
              .join(' · ')}{' '}
            <Timestamp value={e.reopenedAt} show="date" />
          </li>
        ))}
      </ul>
    </ErpSection>
  );
}
