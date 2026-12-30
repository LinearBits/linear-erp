import { useRef, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { PencilIcon, PrinterIcon, TruckIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { actionConfirmTitle } from '@erp/kit/actionRules';

import {
  coerceFormValue,
  type ErpEntityAction,
  type ErpEntityField,
  type ErpRecord,
} from '@erp/kit/entity';
import { formatDateTime } from '@erp/kit/format';
import { getEntity } from '@erp-platform/api/client';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { readLabelsOnly, useRefLabels } from '@erp/hooks/useRefLabels';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { ErpColumns, SplitView } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { usePageKeys } from '@erp/components/pageKeys';
import { printElement } from '@erp/components/printFrame';
import { RefreshButton } from '@erp/components/RefreshButton';
import { CopyButton } from '@erp/components/CopyButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useReviewResource } from '@erp/components/useReviewResource';
import { SALES_DELIVERY_ACTIONS } from '../lib/actions';
import {
  deliveryPath,
  deliverySize,
  deliveryStatus,
  loadDeliveryParts,
  refreshAfterDelivery,
} from '../lib/deliveries';
import { documentPath, text } from '../lib/documents';
import { errorText } from '../lib/format';
import { readUnlessRefused } from '@erp-platform/api/optionalRead';
import { DeliverSheet } from './DeliverSheet';
import { DeliveryPaper, DELIVERY_PAPER_TITLE, type DeliveryPaperKind } from './DeliveryPaper';
import { DocumentActionSheet } from './DocumentActionSheet';
import { Block, SideRow } from './DocumentInspector';
import { paperCompany } from './DocumentPaper';
import { PaperFrame } from './DocumentPreview';
import { OpenRecordPage } from './OpenRecordPage';
import { useShipsTracked } from './ShipUnits';

const WAREHOUSE: readonly ErpEntityField[] = [
  { key: 'warehouse_id', label: 'Ships from', type: 'ref', refEntity: 'Warehouse' },
];

const when = (value: unknown): string => (value ? formatDateTime(value) : '');

/** One delivery: the paper it prints as, its steps, and where it went. */
export function DeliveryView() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  if (!id) {
    return (
      <OpenRecordPage
        icon={TruckIcon}
        title="Delivery"
        description="Open a delivery to print its pick list or delivery note, or to take its next step. Start a new one from its sales order."
        entity="SalesDelivery"
        noun="Delivery"
        name="delivery"
        placeholder="Search by delivery number"
        pathFor={deliveryPath}
        browse={{ to: erpModulePath('sales', 'deliveries'), label: 'Browse all deliveries' }}
      />
    );
  }
  return <DeliveryScreen key={id} id={id} />;
}

/** A step that asks for a reason, as one that asks for a value. */
function askingStep(action: ErpEntityAction): ErpEntityAction {
  if (action.input || !action.reason) return action;
  return {
    ...action,
    input: {
      key: 'reason',
      label: action.reason.label,
      type: 'longtext',
      required: action.reason.required === true,
    },
    run: (record, input) =>
      action.run(record, { reason: typeof input.value === 'string' ? input.value.trim() : '' }),
  };
}

const STEPS = SALES_DELIVERY_ACTIONS.map(askingStep);

function DeliveryScreen({ id }: { readonly id: string }) {
  const can = useErpCan();
  const toast = useToast();
  const company = useErpCompany();
  const paperRef = useRef<HTMLDivElement>(null);
  const [chosenPaper, setPaper] = useQueryParam('paper', '', {
    allowed: ['pick-list', 'delivery-note'],
  });
  const [pendingStep, setPending] = useState<ErpEntityAction | null>(null);
  const [stepValue, setStepValue] = useState<string | boolean>('');
  const [stepError, setStepError] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [editing, setEditing] = useState(false);

  const read = useReviewResource(`entity:SalesDelivery:delivery:${id}`, (signal) =>
    getEntity('SalesDelivery', id, signal),
  );
  const delivery = read.data;
  const companyRecord = useReviewResource(
    company?.id ? `entity:Company:sales-doc-header:${company.id}` : null,
    (signal) => readUnlessRefused(getEntity('Company', company?.id ?? '', signal)),
  );
  const labels = useRefLabels(WAREHOUSE, delivery ? [delivery] : []);
  const tracked = useShipsTracked(
    delivery && text(delivery['status']) === 'draft' ? delivery : undefined,
  );
  const status = deliveryStatus(delivery?.['status']);
  const paper = chosenPaper || (status.value === 'draft' ? 'pick-list' : 'delivery-note');
  const number = text(delivery?.['delivery_number']);
  const parts = useReviewResource(
    delivery && paper === 'pick-list' ? `entity:SalesDelivery:parts:${id}` : null,
    (signal) => loadDeliveryParts(id, signal),
  );
  const partsPending = paper === 'pick-list' && !parts.data && !parts.error;
  const print = () => {
    if (paperRef.current && !partsPending)
      printElement(paperRef.current, `${DELIVERY_PAPER_TITLE[paper]} ${number}`.trim());
  };
  usePageKeys({ p: { run: print, label: 'Print' } }, delivery !== undefined);

  if (!delivery) {
    return (
      <ErpPage size="default" icon={TruckIcon} eyebrow="Sales" title="Delivery">
        {read.error ? (
          <RecordLoadFailed
            noun="delivery"
            record={read}
            back={{ to: erpModulePath('sales', 'deliveries'), label: 'All deliveries' }}
          />
        ) : (
          <ErpColumns
            role="status"
            aria-label="Loading the delivery"
            template="minmax(0, 1fr) 18rem"
          >
            <Skeleton className="h-[36rem] w-full" />
            <Skeleton className="h-64 w-full" />
          </ErpColumns>
        )}
      </ErpPage>
    );
  }

  const canEdit = can('salesdelivery:edit');
  const steps = canEdit ? STEPS.filter((step) => step.from?.includes(status.value)) : [];
  const pending = pendingStep && steps.includes(pendingStep) ? pendingStep : null;
  const orderId = text(delivery['sales_order_id']);
  const orderNumber = text(delivery['order_number']) || 'Sales order';
  const customer = text(delivery['customer_name']);
  const warehouse = readLabelsOnly(labels).get(text(delivery['warehouse_id'])) ?? '';

  const run = async (step: ErpEntityAction) => {
    if (running) return;
    setRunning(true);
    setStepError(null);
    try {
      await step.run(delivery, step.input ? { value: coerceFormValue(step.input, stepValue) } : {});
      toast.push(step.done, 'success');
      setPending(null);
      refreshAfterDelivery();
    } catch (err) {
      const message = errorText(err, 'That step did not go through.');
      if (step.input) setStepError(message);
      else toast.push(message, 'error');
    } finally {
      setRunning(false);
    }
  };

  const start = (step: ErpEntityAction) => {
    setStepValue('');
    setStepError(null);
    // Its serial numbers and batches are chosen, or checked, as it is sent.
    if (step.id === 'send' && tracked) setEditing(true);
    else setPending(step);
  };

  return (
    <ErpPage
      size="default"
      icon={TruckIcon}
      eyebrow="Delivery"
      title={number || 'Delivery'}
      description={[customer, orderNumber, status.label].filter(Boolean).join(' · ')}
      actions={
        <>
          {canEdit && status.value !== 'cancelled' && (
            <Btn
              variant="ghost"
              icon={<PencilIcon className="size-3.5" />}
              onClick={() => setEditing(true)}
            >
              Edit
            </Btn>
          )}
          <Btn
            variant="ghost"
            icon={<PrinterIcon className="size-3.5" />}
            aria-keyshortcuts="p"
            disabled={partsPending}
            onClick={print}
          >
            {`Print ${DELIVERY_PAPER_TITLE[paper].toLowerCase()}`}
          </Btn>
          {steps.map((step) => (
            <Btn
              key={step.id}
              variant={step.danger ? 'danger' : 'primary'}
              disabled={running}
              onClick={() => start(step)}
            >
              {step.label}
            </Btn>
          ))}
          {number && <CopyButton label="Copy delivery number" value={number} />}
          <RefreshButton
            loading={read.loading || parts.loading || companyRecord.loading}
            onClick={() => {
              read.reload();
              if (company?.id) companyRecord.reload();
              if (delivery && paper === 'pick-list') parts.reload();
            }}
            updatedAt={read.updatedAt}
          />
        </>
      }
    >
      {read.error && (
        <LoadFailed
          quiet
          title="This delivery could not be refreshed."
          error={read.error}
          onRetry={read.reload}
        />
      )}
      {companyRecord.error && (
        <LoadFailed
          quiet
          title="Your company details could not be read, so this paper leaves out its address."
          error={companyRecord.error}
          onRetry={companyRecord.reload}
        />
      )}
      {parts.error && (
        <LoadFailed
          quiet
          title="The parts of its bundles could not be read, so the pick list names the bundles only."
          error={parts.error}
          onRetry={parts.reload}
        />
      )}
      <RecordAutomationBar
        entity="SalesDelivery"
        recordId={id}
        recordLabel={`Delivery ${number}`.trim()}
        record={delivery}
        className="mb-[var(--erp-section-gap,0.75rem)]"
      />
      <SplitView
        inspectorTitle="Delivery details"
        width="18rem"
        inspector={
          <DeliveryInspector
            delivery={delivery}
            status={<StatusChip option={status} />}
            warehouse={warehouse}
            order={
              orderId && can('sales_orders:view') ? (
                <Link
                  to={documentPath('order', orderId)}
                  className={cn(
                    focusRing,
                    'rounded font-medium text-[var(--eh-ink)] hover:underline',
                  )}
                >
                  {orderNumber}
                </Link>
              ) : (
                orderNumber
              )
            }
          />
        }
      >
        <PanelBoundary what="the delivery" resetKeys={[delivery]}>
          <div className="erp-document-preview">
            <div className="erp-document-preview__bar">
              <Segments<DeliveryPaperKind>
                label="Paper"
                value={paper}
                onChange={setPaper}
                options={[
                  { value: 'pick-list', label: 'Pick list' },
                  { value: 'delivery-note', label: 'Delivery note' },
                ]}
              />
              <span className={cn(chromeText.sm, 'text-ink2 tabular-nums')}>
                {deliverySize(delivery)}
              </span>
            </div>
            <div className="erp-document-preview__paper">
              <PaperFrame>
                <DeliveryPaper
                  ref={paperRef}
                  kind={paper}
                  delivery={delivery}
                  company={paperCompany(companyRecord.data, company?.name ?? '')}
                  warehouse={warehouse}
                  parts={parts.data}
                />
              </PaperFrame>
            </div>
          </div>
        </PanelBoundary>
      </SplitView>

      {canEdit && editing && status.value !== 'cancelled' && (
        <DeliverSheet
          orderId={orderId}
          subtitle={[number, orderNumber, customer].filter(Boolean).join(' · ')}
          delivery={delivery}
          canSend
          onClose={() => setEditing(false)}
          onSaved={(saved) => {
            setEditing(false);
            toast.push(
              saved.status !== status.value ? 'Delivery sent' : 'Delivery saved',
              'success',
            );
            refreshAfterDelivery();
          }}
        />
      )}
      {pending?.input && (
        <DocumentActionSheet
          action={pending}
          subtitle={`Delivery ${number}`}
          value={stepValue}
          error={stepError}
          busy={running}
          onChange={(value) => {
            setStepValue(value);
            setStepError(null);
          }}
          onRun={() => void run(pending)}
          onClose={() => setPending(null)}
        />
      )}
      <ConfirmDialog
        open={pending !== null && pending.input === undefined}
        title={pending ? actionConfirmTitle(pending.label, 'Delivery') : ''}
        body={pending?.confirm ?? ''}
        confirmLabel={pending?.label ?? 'Confirm'}
        cancelLabel={pending?.danger ? 'Keep delivery' : undefined}
        tone={pending?.danger ? 'danger' : 'primary'}
        busy={running}
        onConfirm={() => pending && void run(pending)}
        onClose={() => setPending(null)}
      />
    </ErpPage>
  );
}

function DeliveryInspector({
  delivery,
  status,
  warehouse,
  order,
}: {
  readonly delivery: ErpRecord;
  readonly status: ReactNode;
  readonly warehouse: string;
  readonly order: ReactNode;
}) {
  const rows: readonly (readonly [string, ReactNode])[] = [
    ['Status', status],
    ['Order', order],
    ['Ships from', warehouse],
    ['Delivery zone', text(delivery['delivery_zone'])],
    ['Carrier', text(delivery['carrier'])],
    ['Tracking number', text(delivery['tracking_number'])],
    ['Created', when(delivery['created_at'])],
    ['Sent', when(delivery['dispatched_at'])],
    ['Received', when(delivery['delivered_at'])],
    ['Received by', text(delivery['received_by'])],
    ['Cancelled', when(delivery['cancelled_at'])],
  ];
  const reason = text(delivery['cancel_reason']);
  return (
    <div className="flex flex-col">
      <Block title="Summary">
        <dl className="m-0 flex flex-col gap-1.5">
          {rows
            .filter(([, value]) => value)
            .map(([label, value]) => (
              <SideRow key={label} label={label}>
                {value}
              </SideRow>
            ))}
        </dl>
      </Block>
      {reason && (
        <Block title="Why it was cancelled">
          <p className={cn(chromeText.sm, 'break-words text-ink')}>{reason}</p>
        </Block>
      )}
    </div>
  );
}
