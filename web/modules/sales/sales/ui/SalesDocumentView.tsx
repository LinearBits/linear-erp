import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Banknote, FileMinus, FileText, Mail, Printer } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Field, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import { coerceFormValue, type ErpEntityAction } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import {
  callErpFunction,
  fetchEntitiesById,
  getEntity,
  listEntities,
} from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DownloadPdfButton } from '@erp/components/DownloadPdfButton';
import { FieldInput } from '@erp/components/EntityForm';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { useFocusRescue } from '@erp/components/focusRescue';
import { usePageKeys } from '@erp/components/pageKeys';
import { LoadFailed } from '@erp/components/HubParts';
import { printElement } from '@erp/components/printFrame';
import {
  DOCUMENT_SPECS,
  documentPath,
  documentSource,
  documentTitle,
  documentTotals,
  invoiceKind,
  paymentState,
  recordPaymentPath,
  statusOptionOf,
  text,
  type DocumentKind,
  type DocumentSpec,
} from '../lib/documents';
import { actionDoneText } from '@erp/components/entityActions';
import { creditNoteBlock } from '../lib/creditNote';
import { linkQueries, type LinkQuery } from '../lib/documentLinks';
import { errorText, withArticle } from '../lib/format';
import { DocumentInspector, type LinkedGroup } from './DocumentInspector';
import { CreditNoteSheet } from './CreditNoteSheet';
import { IssueInvoiceSheet } from './IssueInvoiceSheet';
import { PartInvoiceSheet } from './PartInvoiceSheet';
import { useShipsTracked } from './ShipUnits';
import { hasOpenLines, orderInvoiceLines } from '../lib/orderInvoicing';
import { DocumentPaper, paperCompany } from './DocumentPaper';
import { DocumentPreview } from './DocumentPreview';
import { OpenRecordPage } from './OpenRecordPage';
import { actionConfirmTitle } from '@erp/kit/actionRules';
import { RecordAutomationsButton } from '@erp/components/EntityAutomations';

const LINK_PERMISSION: Readonly<Record<LinkQuery['entity'], string>> = {
  Quotation: 'quotations:view',
  SalesOrder: 'sales_orders:view',
  Invoice: 'invoices:view',
  Return: 'returns:view',
};

const LINK_FIELDS: Readonly<Record<LinkQuery['entity'], readonly string[]>> = {
  Quotation: ['id', 'quotation_number', 'status', 'total', 'currency'],
  SalesOrder: ['id', 'order_number', 'status', 'total'],
  Invoice: ['id', 'invoice_number', 'invoice_type', 'status', 'total', 'currency'],
  Return: ['id', 'return_number', 'total', 'voided', 'created_at'],
};

async function loadLinks(
  queries: readonly LinkQuery[],
  signal: AbortSignal,
): Promise<readonly LinkedGroup[]> {
  return Promise.all(
    queries.map(async (query) => {
      try {
        const rows =
          'byId' in query
            ? await fetchEntitiesById(query.entity, [query.byId], signal)
            : (
                await listEntities(query.entity, {
                  filter: query.filter,
                  size: 10,
                  sort: '-created_at',
                  fields: LINK_FIELDS[query.entity],
                  signal,
                })
              ).items;
        return { query, rows, failed: false };
      } catch (error) {
        const status = (error as { status?: unknown } | null)?.status;
        return { query, rows: [], failed: true, denied: status === 401 || status === 403 };
      }
    }),
  );
}

/**
 * One sales document (linear-erp `QuotationsContent` / `SalesOrdersContent` /
 * `InvoicesContent` detail): the printable A4 sheet, its lifecycle steps
 * (send, convert to order, create invoice, issue), its payment state with a
 * link to record a payment, and the documents before and after it.
 */
export function SalesDocumentView({ kind }: { readonly kind: DocumentKind }) {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  const spec = DOCUMENT_SPECS[kind];
  if (!id) {
    const noun = spec.title.toLowerCase();
    return (
      <OpenRecordPage
        icon={FileText}
        title={spec.title}
        description={`Open ${withArticle(noun)} to see it as the customer does, print it, or take its next step.`}
        entity={spec.entity}
        noun={spec.title}
        name="document"
        placeholder={`Search by ${noun} number`}
        pathFor={(picked) => documentPath(spec.kind, picked)}
        browse={{ to: erpModulePath('sales', spec.surface), label: `Browse all ${noun}s` }}
      />
    );
  }
  return <DocumentScreen key={id} id={id} requested={spec} />;
}

function DocumentScreen({
  id,
  requested,
}: {
  readonly id: string;
  readonly requested: DocumentSpec;
}) {
  const can = useErpCan();
  const toast = useToast();
  const navigate = useNavigate();
  const currency = useErpCurrency();
  const company = useErpCompany();
  const paperRef = useRef<HTMLDivElement>(null);
  const stepsRef = useRef<HTMLDivElement>(null);
  useFocusRescue(stepsRef, {
    fallback: () => stepsRef.current?.querySelector<HTMLElement>('[data-step]:not(:disabled)'),
  });
  const [pendingStep, setPending] = useState<ErpEntityAction | null>(null);
  const [actionValue, setActionValue] = useState<string | boolean>('');
  const [actionError, setActionError] = useState<string | null>(null);
  const [emailing, setEmailing] = useState(false);
  const [confirmEmail, setConfirmEmail] = useState(false);
  const [running, setRunning] = useState<string | null>(null);
  const [crediting, setCrediting] = useState(false);
  const [invoicingPart, setInvoicingPart] = useState<'part' | 'all' | null>(null);
  const [issuing, setIssuing] = useState(false);
  const busy = running !== null;

  const doc = useReviewResource(`entity:${requested.entity}:sales-doc:${id}`, (signal) =>
    getEntity(requested.entity, id, signal),
  );
  const record = doc.data;
  const spec =
    record && requested.entity === 'Invoice' ? DOCUMENT_SPECS[invoiceKind(record)] : requested;
  const customerId = record ? text(record['customer_id']) : '';
  const needsCustomer = spec.entity !== 'Invoice' || !text(record?.['customer_address']);
  const customer = useReviewResource(
    customerId && needsCustomer && can('customers:view')
      ? `entity:Customer:sales-doc-billto:${customerId}`
      : null,
    (signal) => getEntity('Customer', customerId, signal).catch(() => null),
  );
  const companyRecord = useReviewResource(
    company?.id ? `entity:Company:sales-doc-header:${company.id}` : null,
    (signal) => getEntity('Company', company?.id ?? '', signal).catch(() => null),
  );
  const queries = record
    ? linkQueries(spec.kind, record).filter((query) => can(LINK_PERMISSION[query.entity]))
    : [];
  const links = useReviewResource(
    record && queries.length
      ? `sales:doc-links:${spec.kind}:${id}:${JSON.stringify(queries)}`
      : null,
    (signal) => loadLinks(queries, signal),
  );
  const print = () => {
    if (paperRef.current) printElement(paperRef.current, record ? documentTitle(spec, record) : '');
  };
  usePageKeys({ p: { run: print, label: 'Print' } }, record !== undefined);

  const status = record ? statusOptionOf(spec, record) : null;
  const actions = status
    ? spec.actions.filter(
        (a) =>
          (!a.from || a.from.includes(status.value)) &&
          can(a.permission ?? `${spec.resource}:edit`),
      )
    : [];
  const pending = pendingStep && actions.includes(pendingStep) ? pendingStep : null;
  const canCredit =
    !!record &&
    spec.kind === 'invoice' &&
    creditNoteBlock(record) === null &&
    can('invoices:create');
  const canInvoicePart =
    !!record &&
    !!status &&
    spec.kind === 'order' &&
    ['confirmed', 'processing'].includes(status.value) &&
    can('invoices:create') &&
    hasOpenLines(orderInvoiceLines(record));
  const shipsTracked = useShipsTracked(
    canInvoicePart || (spec.kind === 'invoice' && actions.some((action) => action.id === 'issue'))
      ? record
      : undefined,
  );
  const mayEmail =
    !!status &&
    can(`${spec.resource}:edit`) &&
    !['cancelled', 'voided'].includes(status.value) &&
    !(spec.entity === 'Invoice' && status.value === 'draft');
  useEffect(() => {
    if (pendingStep && !pending) {
      setPending(null);
      setActionValue('');
      setActionError(null);
    }
    if (!canCredit && crediting) setCrediting(false);
    if (!canInvoicePart && invoicingPart) setInvoicingPart(null);
    if (!shipsTracked && issuing) setIssuing(false);
    if (!mayEmail && confirmEmail) setConfirmEmail(false);
  }, [
    pendingStep,
    pending,
    canCredit,
    crediting,
    canInvoicePart,
    invoicingPart,
    shipsTracked,
    issuing,
    mayEmail,
    confirmEmail,
  ]);

  if (!record || !status) {
    return (
      <ErpPage icon={FileText} eyebrow="Sales" title={requested.title}>
        {doc.error ? (
          <LoadFailed
            title={`Could not load this ${requested.title.toLowerCase()}.`}
            error={doc.error}
            onRetry={doc.reload}
          />
        ) : (
          <ErpColumns
            role="status"
            aria-label="Loading the document"
            template="minmax(0, 1fr) 18rem"
          >
            <Skeleton className="h-[36rem] w-full" />
            <Skeleton className="h-64 w-full" />
          </ErpColumns>
        )}
      </ErpPage>
    );
  }

  const title = documentTitle(spec, record);
  const source = documentSource(record);
  const totals = documentTotals(spec, record);
  const docCurrency = text(record['currency']) || currency;
  const money = (value: number) => formatMoney(value, docCurrency);
  const payment = spec.kind === 'invoice' ? paymentState(record, localIsoDay()) : null;
  const canPay = spec.kind !== 'credit-note' && !!payment?.payable && can('payment:create');

  const refresh = () => {
    doc.reload();
    if (queries.length) links.reload();
  };

  const run = async (action: ErpEntityAction) => {
    if (busy || !actions.includes(action)) return;
    setActionError(null);
    setRunning(action.id);
    try {
      const input = action.input ? { value: coerceFormValue(action.input, actionValue) } : {};
      const result = (await action.run(record, input)) as
        | Record<string, unknown>
        | null
        | undefined;
      toast.push(actionDoneText(action, result), 'success');
      invalidateErpResources(`entity:${spec.entity}:`);
      invalidateErpResources('entity:SalesOrder:');
      invalidateErpResources('entity:Invoice:');
      invalidateErpResources('sales:');
      setPending(null);
      const orderId = text(result?.['sales_order_id']);
      const invoiceId = text(result?.['invoice_id']);
      if (action.id === 'convert' && orderId && can('sales_orders:view'))
        void navigate(documentPath('order', orderId));
      if (action.id === 'invoice' && invoiceId && can('invoices:view'))
        void navigate(documentPath('invoice', invoiceId));
    } catch (err) {
      const message = errorText(err, 'That step did not go through.');
      if (action.input) setActionError(message);
      else toast.push(message, 'error');
    } finally {
      setRunning(null);
    }
  };

  const startAction = (action: ErpEntityAction) => {
    setActionValue('');
    setActionError(null);
    if (shipsTracked && action.id === 'invoice') setInvoicingPart('all');
    else if (shipsTracked && action.id === 'issue') setIssuing(true);
    else if (action.input || action.confirm) setPending(action);
    else void run(action);
  };

  const email = async () => {
    if (!mayEmail || emailing) return;
    setEmailing(true);
    try {
      const result = await callErpFunction<{ to?: string } | null>('emailSalesDocument', {
        document: spec.emailDocument,
        id,
      });
      toast.push(result?.to ? `Sent to ${result.to}` : 'Sent to the customer', 'success');
      setConfirmEmail(false);
      invalidateErpResources(`entity:${spec.entity}:`);
    } catch (err) {
      toast.push(errorText(err, 'The email was not sent.'), 'error');
    } finally {
      setEmailing(false);
    }
  };

  return (
    <ErpPage
      icon={FileText}
      eyebrow={spec.title}
      title={title}
      description={[text(record['customer_name']), status.label].filter(Boolean).join(' · ')}
      actions={
        <div ref={stepsRef} className="contents">
          <Btn
            variant="ghost"
            icon={<Printer className="size-3.5" />}
            aria-keyshortcuts="p"
            onClick={print}
          >
            Print
          </Btn>
          <DownloadPdfButton document={spec.emailDocument} id={id} />
          <RecordAutomationsButton
            entity={spec.entity}
            recordId={id}
            recordLabel={title}
            record={record}
          />
          {mayEmail && (
            <Btn
              variant="ghost"
              icon={<Mail className="size-3.5" />}
              disabled={emailing}
              onClick={() => setConfirmEmail(true)}
            >
              Email
            </Btn>
          )}
          {canPay && (
            <ButtonLink
              to={recordPaymentPath(record, payment.balance)}
              variant="primary"
              icon={<Banknote className="size-3.5" />}
            >
              Record payment
            </ButtonLink>
          )}
          {canInvoicePart && (
            <Btn
              variant="ghost"
              icon={<FileText className="size-3.5" />}
              disabled={busy}
              onClick={() => setInvoicingPart('part')}
            >
              Invoice part
            </Btn>
          )}
          {canCredit && (
            <Btn
              variant="ghost"
              icon={<FileMinus className="size-3.5" />}
              disabled={busy}
              onClick={() => setCrediting(true)}
            >
              Issue credit note
            </Btn>
          )}
          {actions.map((action) => {
            const inFlight = running === action.id && !action.confirm;
            return (
              <Btn
                key={action.id}
                data-step
                variant={
                  action.danger
                    ? 'danger'
                    : action.id === 'convert' || action.id === 'invoice' || action.id === 'issue'
                      ? 'primary'
                      : 'ghost'
                }
                disabled={busy && !inFlight}
                loading={inFlight}
                onClick={() => startAction(action)}
              >
                {action.label}
              </Btn>
            );
          })}
          <RefreshButton loading={doc.loading} onClick={refresh} updatedAt={doc.updatedAt} />
        </div>
      }
    >
      {doc.error && (
        <LoadFailed
          quiet
          title="This document could not be refreshed."
          error={doc.error}
          onRetry={doc.reload}
        />
      )}
      <SplitView
        inspectorTitle="Document details"
        width="18rem"
        inspector={
          <DocumentInspector
            id={id}
            spec={spec}
            record={record}
            status={status}
            source={source}
            totals={totals}
            payment={payment}
            money={money}
            currency={currency}
            canRecordPayment={can('payment:create')}
            canOpenCustomer={can('customers:view')}
            queries={queries}
            links={links.data ?? null}
            linksLoading={links.loading}
            onRetryLinks={links.reload}
            footer={
              actions.length === 0 && spec.actions.length > 0 && !canPay && !canCredit ? (
                <EmptyState
                  className="border-t border-edge py-3"
                  title="No next step"
                  hint={`${withArticle(`${status.label} ${spec.title}`.toLowerCase(), true)} has nothing more you can do here.`}
                />
              ) : undefined
            }
          />
        }
      >
        <PanelBoundary what={`the ${spec.title.toLowerCase()}`} resetKeys={[record]}>
          <DocumentPreview key={id} record={record} total={totals.total} money={money}>
            <DocumentPaper
              ref={paperRef}
              spec={spec}
              record={record}
              company={paperCompany(companyRecord.data, company?.name ?? '')}
              customer={customer.data ?? null}
              currency={currency}
            />
          </DocumentPreview>
        </PanelBoundary>
      </SplitView>

      {pending?.input && (
        <Sheet
          open
          title={pending.label}
          subtitle={documentTitle(spec, record)}
          onClose={() => !busy && setPending(null)}
          footer={
            <>
              <Btn variant="quiet" disabled={busy} onClick={() => setPending(null)}>
                Cancel
              </Btn>
              <Btn variant="primary" loading={busy} onClick={() => void run(pending)}>
                {pending.label}
              </Btn>
            </>
          }
        >
          <div className="flex flex-col gap-3">
            {actionError && <ErpFormError>{actionError}</ErpFormError>}
            {pending.confirm && <p className={cn(chromeText.sm, 'text-ink2')}>{pending.confirm}</p>}
            {(pending.input.refEntity !== 'Warehouse' || can('warehouse:view')) && (
              <Field label={pending.input.label} hint={pending.input.hint}>
                <FieldInput
                  field={pending.input}
                  value={actionValue}
                  onChange={(value) => {
                    setActionValue(value);
                    setActionError(null);
                  }}
                />
              </Field>
            )}
          </div>
        </Sheet>
      )}
      {canInvoicePart && invoicingPart && (
        <PartInvoiceSheet
          order={record}
          title={invoicingPart === 'all' ? 'Create invoice' : undefined}
          onClose={() => setInvoicingPart(null)}
          onCreated={(result) => {
            setInvoicingPart(null);
            toast.push(
              invoicingPart === 'all'
                ? 'Invoice created for the order'
                : 'Invoice created for part of the order',
              'success',
            );
            invalidateErpResources('entity:SalesOrder:');
            invalidateErpResources('entity:Invoice:');
            invalidateErpResources('sales:');
            const invoiceId = text(result?.['invoice_id']);
            if (invoiceId && can('invoices:view'))
              void navigate(documentPath('invoice', invoiceId));
          }}
        />
      )}
      {shipsTracked && issuing && (
        <IssueInvoiceSheet
          invoice={record}
          confirm={actions.find((action) => action.id === 'issue')?.confirm}
          onClose={() => setIssuing(false)}
          onIssued={() => {
            setIssuing(false);
            toast.push('Invoice issued', 'success');
            invalidateErpResources('entity:Invoice:');
            invalidateErpResources('entity:SalesOrder:');
            invalidateErpResources('sales:');
          }}
        />
      )}
      {canCredit && crediting && (
        <CreditNoteSheet
          invoice={record}
          currency={currency}
          onClose={() => setCrediting(false)}
          onIssued={(result) => {
            setCrediting(false);
            invalidateErpResources('entity:Invoice:');
            invalidateErpResources('entity:Customer:');
            invalidateErpResources('sales:');
            if (result.credit_note_id)
              void navigate(documentPath('credit-note', result.credit_note_id));
          }}
        />
      )}
      <ConfirmDialog
        open={pending !== null && pending.input === undefined}
        title={pending ? actionConfirmTitle(pending.label, spec.title) : ''}
        body={pending?.confirm ?? ''}
        confirmLabel={pending?.label ?? 'Confirm'}
        cancelLabel={pending?.id === 'cancel' ? `Keep ${spec.title.toLowerCase()}` : undefined}
        tone={pending?.danger ? 'danger' : 'primary'}
        busy={busy}
        onConfirm={() => pending && void run(pending)}
        onClose={() => setPending(null)}
      />
      <ConfirmDialog
        open={mayEmail && confirmEmail}
        title={`Email this ${spec.title.toLowerCase()}?`}
        body={
          spec.kind === 'quotation' && status.value === 'draft'
            ? 'Sends it to the customer’s email address on file, and marks the quotation as sent.'
            : 'Sends it to the customer’s email address on file.'
        }
        confirmLabel="Send"
        tone="primary"
        busy={emailing}
        onConfirm={() => void email()}
        onClose={() => setConfirmEmail(false)}
      />
    </ErpPage>
  );
}
