import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRightIcon, Link2Icon, ListIcon, UserRoundIcon } from 'lucide-react';
import { chromeText, cn, focusRing, Meter, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { CustomFieldsSection } from '@erp/components/CustomFields';
import { RecordPanels } from '@erp/components/RecordExtensions';
import { QuotationAnswerSection } from '@erp/components/ShareLinkButton';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { ErpSection } from '@erp/components/PageKit';
import { EInvoiceSection } from '@erp/components/EInvoiceSection';
import { InvoiceOnlinePayments } from '@erp/components/OnlinePaymentList';
import { SisterDocument } from '@erp/components/SisterDocument';
import { text, type DocumentSpec, type DocumentTotals, type PaymentState } from '../lib/documents';
import { SALESPERSON } from '../lib/composerFields';
import { linkedRecordNumber, linkedRecordPath, type LinkQuery } from '../lib/documentLinks';
import { mediumDay, percent } from '../lib/format';
import { InvoiceEmailState } from './EmailDocument';
import { RepeatInvoiceState } from './RepeatInvoice';

/** States a quotation is in once somebody answered it. */
const ANSWERED = new Set(['accepted', 'rejected', 'converted']);
const SOLD_BY = [SALESPERSON];

export interface LinkedGroup {
  readonly query: LinkQuery;
  readonly rows: readonly ErpRecord[];
  readonly failed: boolean;
  readonly denied?: boolean;
}

/** One titled group in a document's side panel. */
export function Block({
  title,
  actions,
  children,
}: {
  readonly title: string;
  readonly actions?: ReactNode;
  readonly children: ReactNode;
}) {
  return (
    <ErpSection
      title={title}
      actions={actions}
      level={3}
      flush
      padded
      bodyClassName="flex flex-col gap-1.5"
    >
      {children}
    </ErpSection>
  );
}

/** A label and its value in a `Block`. */
export function SideRow({
  label,
  children,
}: {
  readonly label: string;
  readonly children: ReactNode;
}) {
  return (
    <div className="flex min-w-0 items-baseline justify-between gap-3">
      <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
      <dd
        className={cn(
          chromeText.sm,
          'm-0 min-w-0 text-end text-ink tabular-nums [overflow-wrap:anywhere]',
        )}
      >
        {children}
      </dd>
    </div>
  );
}

/**
 * The side of a sales document: its status and totals, where its money
 * stands, its customer, and the documents before and after it.
 */
export function DocumentInspector({
  id,
  spec,
  record,
  status,
  source,
  totals,
  payment,
  money,
  currency,
  canRecordPayment,
  canOpenCustomer,
  queries,
  links,
  linksLoading,
  onRetryLinks,
  deposit,
  fulfilment,
  footer,
}: {
  readonly id: string;
  readonly spec: DocumentSpec;
  readonly record: ErpRecord;
  readonly status: ErpFieldOption;
  readonly source: { readonly label: string; readonly reference: string } | null;
  readonly totals: DocumentTotals;
  readonly payment: PaymentState | null;
  readonly money: (value: number) => string;
  readonly currency: string | undefined;
  readonly canRecordPayment: boolean;
  readonly canOpenCustomer: boolean;
  readonly queries: readonly LinkQuery[];
  readonly links: readonly LinkedGroup[] | null;
  readonly linksLoading: boolean;
  readonly onRetryLinks: () => void;
  /** What an order or a quotation asks for and holds ahead of its invoices. */
  readonly deposit?: ReactNode;
  /** How far an order's goods have got. */
  readonly fulfilment?: ReactNode;
  readonly footer?: ReactNode;
}) {
  const customerId = text(record['customer_id']);
  const due = mediumDay(record['due_at']);
  const salesperson = useRefLabels(SOLD_BY, [record]).get(text(record['sales_rep_id']));
  return (
    <div className="flex flex-col">
      <Block title="Summary">
        <dl className="m-0 flex flex-col gap-1.5">
          <SideRow label="Status">
            <StatusChip option={status} />
          </SideRow>
          {source && (
            <SideRow label="Source">
              <span title={source.reference || undefined}>{source.label}</span>
            </SideRow>
          )}
          {salesperson && <SideRow label="Salesperson">{salesperson}</SideRow>}
          <SideRow label="Total">{money(totals.total)}</SideRow>
          {totals.discount > 0 && <SideRow label="Discount">{money(totals.discount)}</SideRow>}
          <SideRow label="Tax">{money(totals.tax)}</SideRow>
        </dl>
      </Block>

      {deposit}
      {fulfilment}

      {payment && (
        <Block
          title="Payment"
          actions={
            payment.overdueDays !== null || due ? (
              <span className={cn(chromeText.xs, 'text-ink3')}>
                {payment.overdueDays !== null
                  ? `${countOf(payment.overdueDays, 'day')} late`
                  : `Due ${due}`}
              </span>
            ) : undefined
          }
        >
          <div>
            <StatusChip
              option={{ value: payment.label, label: payment.label, tone: payment.tone }}
            />
          </div>
          <Meter
            value={payment.share}
            max={1}
            tone={payment.tone === 'bad' ? 'warn' : 'good'}
            height={6}
            label={`${percent(payment.share)} paid`}
          />
          <dl className="m-0 flex flex-col gap-1">
            <SideRow label="Paid">{money(payment.paid)}</SideRow>
            <SideRow label="Still owed">{money(payment.balance)}</SideRow>
            {text(record['payment_method']) && (
              <SideRow label="Paid by">
                <span className="capitalize">
                  {text(record['payment_method']).replace(/_/g, ' ')}
                </span>
              </SideRow>
            )}
          </dl>
          {payment.payable && !canRecordPayment && (
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Someone with finance access records payments against it.
            </p>
          )}
          {status.value === 'draft' && (
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Issue it first: a draft invoice is not owed and takes no payment.
            </p>
          )}
        </Block>
      )}

      {spec.kind === 'invoice' && status.value !== 'draft' && <InvoiceOnlinePayments id={id} />}
      {spec.kind === 'quotation' && ANSWERED.has(status.value) && (
        <QuotationAnswerSection id={id} />
      )}
      {spec.entity === 'Invoice' && status.value !== 'draft' && <InvoiceEmailState id={id} />}
      {spec.kind === 'invoice' && <RepeatInvoiceState id={id} />}

      <Block title="Customer">
        {customerId && canOpenCustomer ? (
          <Link
            to={`${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(customerId)}`}
            className={cn(
              chromeText.sm,
              focusRing,
              'inline-flex items-center gap-1.5 self-start rounded font-medium text-[var(--eh-ink)] hover:underline',
            )}
          >
            <UserRoundIcon aria-hidden="true" className="size-3.5" />
            {text(record['customer_name']) || 'Open the customer'}
          </Link>
        ) : text(record['customer_name']) ? (
          <p className={cn(chromeText.sm, 'break-words text-ink')}>
            {text(record['customer_name'])}
          </p>
        ) : (
          <p className={cn(chromeText.sm, 'text-ink3')}>No customer on this document.</p>
        )}
      </Block>

      {spec.entity === 'Invoice' && <SisterDocument id={id} credit={spec.kind === 'credit-note'} />}
      {spec.entity === 'Invoice' && (
        <EInvoiceSection
          id={id}
          type={text(record['invoice_type'])}
          status={status.value}
          customerId={customerId}
        />
      )}

      <Block
        title="Linked documents"
        actions={
          <Link
            to={`${erpModulePath('sales', spec.surface)}?record=${encodeURIComponent(id)}`}
            className={cn(
              chromeText.xs,
              focusRing,
              'inline-flex items-center gap-1 rounded text-ink3 hover:text-ink',
            )}
          >
            <ListIcon aria-hidden="true" className="size-3" />
            In the list
          </Link>
        }
      >
        {queries.length === 0 ? (
          <p className={cn(chromeText.sm, 'text-ink3')}>No linked documents are available.</p>
        ) : linksLoading && !links ? (
          <Skeleton className="h-12 w-full" />
        ) : (
          (links ?? []).map(({ query, rows, failed, denied }) => (
            <div key={query.id} className="flex flex-col gap-1">
              <p className={cn(chromeText.xs, 'font-medium text-ink3')}>{query.label}</p>
              {denied ? (
                <p className={cn(chromeText.xs, 'text-ink3')}>You cannot see these.</p>
              ) : failed ? (
                <button
                  tabIndex={linksLoading ? -1 : 0}
                  type="button"
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'min-h-8 self-start rounded border border-edge px-2 hover:bg-panel2',
                  )}
                  onClick={onRetryLinks}
                  disabled={linksLoading}
                >
                  Retry {query.label.toLowerCase()}
                </button>
              ) : rows.length === 0 ? (
                <p className={cn(chromeText.xs, 'text-ink3')}>None yet.</p>
              ) : (
                <ul aria-label={query.label} className="flex flex-col gap-0.5">
                  {rows.map((row) => (
                    <li key={String(row.id)}>
                      <Link
                        to={linkedRecordPath(query.entity, row)}
                        className={cn(
                          chromeText.sm,
                          focusRing,
                          'group flex items-center gap-2 rounded px-1 py-0.5 hover:bg-panel2',
                        )}
                      >
                        <Link2Icon aria-hidden="true" className="size-3 shrink-0 text-ink3" />
                        <span className="min-w-0 flex-1 truncate text-ink">
                          {linkedRecordNumber(query.entity, row)}
                        </span>
                        <span className="erp-num shrink-0 text-ink3">
                          {formatMoney(
                            Number(row['total']) || 0,
                            text(row['currency']) || currency,
                          )}
                        </span>
                        <ArrowRightIcon
                          aria-hidden="true"
                          className="size-3 shrink-0 text-ink3 group-hover:text-[var(--eh-ink)] rtl:-scale-x-100"
                        />
                      </Link>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          ))
        )}
      </Block>
      <CustomFieldsSection
        entity={spec.entity}
        record={record}
        permission={`${spec.resource}:edit`}
        className="m-2"
      />
      <RecordPanels entity={spec.entity} record={record} tabs className="m-2" />
      {footer}
    </div>
  );
}
