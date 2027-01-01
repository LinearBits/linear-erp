import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { FileTextIcon } from 'lucide-react';
import { EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import { coerceFormValue, type ErpEntityAction } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction, getEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpPage } from '@erp/components/ErpPage';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpColumns, SplitView } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { useFocusRescue } from '@erp/components/focusRescue';
import { usePageKeys } from '@erp/components/pageKeys';
import { useOrderDeposits } from '@erp/components/DepositFields';
import { LoadFailed } from '@erp/components/HubParts';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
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
import {
  deliveryPath,
  fulfilmentKey,
  hasFulfilment,
  isDeliverable,
  loadFulfilment,
  refreshAfterDelivery,
} from '../lib/deliveries';
import { linkQueries } from '../lib/documentLinks';
import { errorText, withArticle } from '../lib/format';
import { LINK_PERMISSION, loadLinks } from '../lib/linkedDocuments';
import { DeliverSheet } from './DeliverSheet';
import { DepositBlock } from './DepositBlock';
import { DocumentActionSheet } from './DocumentActionSheet';
import { DocumentButtons } from './DocumentButtons';
import { DocumentInspector } from './DocumentInspector';
import { FulfilmentBlock } from './FulfilmentBlock';
import { CreditNoteSheet } from './CreditNoteSheet';
import { IssueInvoiceSheet } from './IssueInvoiceSheet';
import { PartInvoiceSheet } from './PartInvoiceSheet';
import { useShipsTracked } from './ShipUnits';
import { hasOpenLines, orderInvoiceLines } from '../lib/orderInvoicing';
import { readUnlessRefused } from '@erp-platform/api/optionalRead';
import { DocumentPaper, paperCompany } from './DocumentPaper';
import { DocumentPreview } from './DocumentPreview';
import { OpenRecordPage } from './OpenRecordPage';
import { actionConfirmTitle } from '@erp/kit/actionRules';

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
        icon={FileTextIcon}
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
  const [running, setRunning] = useState<string | null>(null);
  const [crediting, setCrediting] = useState(false);
  const [invoicingPart, setInvoicingPart] = useState<'part' | 'all' | null>(null);
  const [issuing, setIssuing] = useState(false);
  const [delivering, setDelivering] = useState(false);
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
    (signal) => readUnlessRefused(getEntity('Customer', customerId, signal)),
  );
  const companyRecord = useReviewResource(
    company?.id ? `entity:Company:sales-doc-header:${company.id}` : null,
    (signal) => readUnlessRefused(getEntity('Company', company?.id ?? '', signal)),
  );
  const qr = useReviewResource(
    record && spec.entity === 'Invoice' ? `sales:invoice-qr:${id}:${text(record['status'])}` : null,
    (signal) =>
      callErpFunction<{ readonly text: string }>('getInvoiceQr', { invoice_id: id }, signal),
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
  const fulfilment = useReviewResource(
    record && spec.kind === 'order' && hasFulfilment(record) && can('salesdelivery:view')
      ? fulfilmentKey(id)
      : null,
    (signal) => loadFulfilment(id, '', signal),
  );
  const depositFor =
    spec.kind === 'order' || spec.kind === 'quotation' ? spec.kind : ('order' as const);
  const deposits = useOrderDeposits(
    depositFor,
    id,
    !!record && depositFor === spec.kind && can('payment:view'),
  );
  const canDeliver =
    !!record &&
    isDeliverable(record) &&
    can('salesdelivery:create') &&
    !!fulfilment.data?.lines.some((line) => line.to_deliver > 0);
  const print = () => {
    if (paperRef.current) printElement(paperRef.current, record ? documentTitle(spec, record) : '');
  };
  usePageKeys(
    {
      p: { run: print, label: 'Print' },
      r: { run: () => refresh(), label: 'Refresh document' },
    },
    record !== undefined,
  );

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
  const mayRepeat =
    !!status &&
    spec.kind === 'invoice' &&
    can('invoices:create') &&
    !['cancelled', 'voided'].includes(status.value) &&
    record?.['is_opening'] !== true;
  useEffect(() => {
    if (pendingStep && !pending) {
      setPending(null);
      setActionValue('');
      setActionError(null);
    }
    if (!canCredit && crediting) setCrediting(false);
    if (!canInvoicePart && invoicingPart) setInvoicingPart(null);
    if (!shipsTracked && issuing) setIssuing(false);
    if (fulfilment.data && !canDeliver && delivering) setDelivering(false);
  }, [
    pendingStep,
    pending,
    canCredit,
    crediting,
    canInvoicePart,
    invoicingPart,
    shipsTracked,
    issuing,
    fulfilment.data,
    canDeliver,
    delivering,
  ]);

  if (!record || !status) {
    return (
      <ErpPage size="default" icon={FileTextIcon} eyebrow="Sales" title={requested.title}>
        {doc.error ? (
          <RecordLoadFailed
            noun={requested.title.toLowerCase()}
            record={doc}
            back={{
              to: erpModulePath('sales', requested.surface),
              label: `All ${requested.title.toLowerCase()}s`,
            }}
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
    if (spec.kind === 'order') fulfilment.reload();
    if (depositFor === spec.kind) deposits.reload();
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

  return (
    <ErpPage
      size="default"
      icon={FileTextIcon}
      eyebrow={spec.title}
      title={title}
      description={[text(record['customer_name']), status.label].filter(Boolean).join(' · ')}
      actions={
        <DocumentButtons
          stepsRef={stepsRef}
          spec={spec}
          record={record}
          title={title}
          actions={actions}
          running={running}
          paymentPath={canPay ? recordPaymentPath(record, payment.balance) : null}
          canInvoicePart={canInvoicePart}
          canCredit={canCredit}
          onDeliver={canDeliver ? () => setDelivering(true) : null}
          onPrint={print}
          mayEmail={mayEmail}
          mayRepeat={mayRepeat}
          draft={status.value === 'draft'}
          onInvoicePart={() => setInvoicingPart('part')}
          onCredit={() => setCrediting(true)}
          onAction={startAction}
        >
          <RefreshButton loading={doc.loading} onClick={refresh} updatedAt={doc.updatedAt} />
        </DocumentButtons>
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
      <div className="mb-[var(--erp-section-gap,0.75rem)] flex flex-wrap items-center gap-2">
        <RecordAutomationBar
          entity={spec.entity}
          recordId={id}
          recordLabel={title}
          record={record}
        />
        {(spec.kind === 'order' || spec.kind === 'invoice') && (
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'sales.credit_check',
              title: 'Sales credit check rule',
              entityType: spec.entity,
              entityId: id,
            }}
          >
            Credit check flow
          </LogicFlowButton>
        )}
        {spec.kind === 'credit-note' && (
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'finance.credit_note_policy',
              title: 'Credit note policy',
              entityType: spec.entity,
              entityId: id,
            }}
          >
            Credit note policy flow
          </LogicFlowButton>
        )}
      </div>
      {companyRecord.error && (
        <LoadFailed
          quiet
          title="Your company details could not be read, so this paper leaves out its address and tax number."
          error={companyRecord.error}
          onRetry={companyRecord.reload}
        />
      )}
      {customer.error && (
        <LoadFailed
          quiet
          title="The customer’s address could not be read, so this paper leaves it out."
          error={customer.error}
          onRetry={customer.reload}
        />
      )}
      {qr.error && (
        <LoadFailed
          quiet
          title="The QR code of this invoice could not be made, so this paper leaves it out."
          error={qr.error}
          onRetry={qr.reload}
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
            deposit={
              depositFor === spec.kind && (deposits.data || deposits.loading || deposits.error) ? (
                <DepositBlock document={depositFor} record={record} read={deposits} />
              ) : undefined
            }
            fulfilment={
              spec.kind === 'order' &&
              (fulfilment.data || fulfilment.loading || fulfilment.error) ? (
                <FulfilmentBlock read={fulfilment} />
              ) : undefined
            }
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
          <DocumentPreview
            key={id}
            record={record}
            title={title}
            currency={docCurrency}
            total={totals.total}
            money={money}
          >
            <DocumentPaper
              ref={paperRef}
              spec={spec}
              record={record}
              company={paperCompany(companyRecord.data, company?.name ?? '')}
              customer={customer.data ?? null}
              currency={currency}
              deposits={depositFor === spec.kind ? deposits.data : undefined}
              qr={qr.data?.text}
            />
          </DocumentPreview>
        </PanelBoundary>
      </SplitView>

      {pending?.input && (
        <DocumentActionSheet
          action={pending}
          subtitle={documentTitle(spec, record)}
          value={actionValue}
          error={actionError}
          busy={busy}
          onChange={(value) => {
            setActionValue(value);
            setActionError(null);
          }}
          onRun={() => void run(pending)}
          onClose={() => setPending(null)}
        />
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
      {canDeliver && delivering && (
        <DeliverSheet
          orderId={id}
          subtitle={[text(record['order_number']), text(record['customer_name'])]
            .filter(Boolean)
            .join(' · ')}
          canSend={can('salesdelivery:edit')}
          onClose={() => setDelivering(false)}
          onSaved={(saved) => {
            setDelivering(false);
            toast.push(
              saved.status === 'draft'
                ? `Pick list ${saved.delivery_number} saved`
                : `Delivery ${saved.delivery_number} sent`,
              'success',
            );
            refreshAfterDelivery();
            void navigate(deliveryPath(saved.delivery_id));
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
    </ErpPage>
  );
}
