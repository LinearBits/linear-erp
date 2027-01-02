import { useEffect, useId, useState } from 'react';
import { Btn, Field, Skeleton } from '@linearbits/sdk/ui';
import type { DepositDocument } from '@erp/kit/deposits';
import { useErpCan } from '@erp/hooks/useErpSession';
import { TakeDepositForm, useOrderDeposits } from '@erp/components/DepositFields';
import { ErpPanel } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import { Notice } from './Notice';

const DOCUMENTS: Readonly<
  Record<
    DepositDocument,
    {
      readonly label: string;
      readonly entity: string;
      readonly permission: string;
      readonly filter?: Readonly<Record<string, string>>;
    }
  >
> = {
  order: {
    label: 'Sales order',
    entity: 'SalesOrder',
    permission: 'sales_orders:view',
  },
  quotation: {
    label: 'Quotation',
    entity: 'Quotation',
    permission: 'quotations:view',
    filter: { status: 'accepted' },
  },
};

/** The documents the reader may take a deposit for; empty where Sales is off. */
export function useDepositDocuments(): readonly DepositDocument[] {
  const can = useErpCan();
  return (['order', 'quotation'] as const).filter((document) =>
    can(DOCUMENTS[document].permission),
  );
}

/** Money for a sales order or an accepted quotation that has no invoice yet. */
export function DepositPayment({
  documents,
  document,
  id,
  accountId,
  reference,
  onDocument,
  onPick,
  onBusy,
  onDirty,
  onCancel,
  onTaken,
}: {
  readonly documents: readonly DepositDocument[];
  readonly document: DepositDocument;
  readonly id: string;
  /** From a bank statement line. */
  readonly accountId: string;
  readonly reference: string;
  readonly onDocument: (document: DepositDocument) => void;
  readonly onPick: (id: string) => void;
  readonly onBusy?: (busy: boolean) => void;
  readonly onDirty: (dirty: boolean) => void;
  readonly onCancel: () => void;
  readonly onTaken: () => void;
}) {
  const formId = useId();
  const [busy, setBusy] = useState(false);
  const updateBusy = (next: boolean) => {
    setBusy(next);
    onBusy?.(next);
  };
  useEffect(() => () => onBusy?.(false), [onBusy]);
  const read = useOrderDeposits(document, id);
  const order = read.data;
  const { label, entity, filter } = DOCUMENTS[document];
  return (
    <ErpPanel className="max-w-xl">
      <ErpStack tight className="p-[var(--erp-panel-pad,0.75rem)]">
        {documents.length > 1 && (
          <Segments
            label="What the deposit is for"
            options={documents.map((value) => ({ value, label: DOCUMENTS[value].label }))}
            value={document}
            onChange={(next) => {
              if (!busy) onDocument(next);
            }}
          />
        )}
        <Field
          label={label}
          required
          hint={
            document === 'quotation'
              ? 'A quotation the customer has accepted.'
              : 'Not invoiced yet.'
          }
        >
          <RefPicker
            key={document}
            entity={entity}
            value={id}
            {...(filter ? { filter } : {})}
            onChange={onPick}
            name="deposit_document"
            label={label}
            required
          />
        </Field>
        {id && !order && read.error && (
          <LoadFailed
            quiet
            title="Could not load what is left to pay."
            error={read.error}
            onRetry={read.reload}
          />
        )}
        {id && !order && !read.error && (
          <Skeleton className="h-40 w-full" ariaLabel="Loading what is left to pay" />
        )}
        {order && !order.can_take && <Notice>{order.take_refusal ?? ''}</Notice>}
        {order?.can_take && (
          <TakeDepositForm
            key={`${document}:${id}`}
            formId={formId}
            document={document}
            id={id}
            order={order}
            accountId={accountId}
            reference={reference}
            onBusy={updateBusy}
            onDirty={onDirty}
            onTaken={onTaken}
          />
        )}
        <div className="flex justify-end gap-2 pt-1">
          <Btn
            variant="ghost"
            disabled={busy}
            onClick={() => {
              if (!busy) onCancel();
            }}
          >
            Cancel
          </Btn>
          <Btn
            variant="primary"
            type="submit"
            form={formId}
            loading={busy}
            disabled={busy || !order?.can_take}
          >
            {busy ? 'Recording…' : 'Record deposit'}
          </Btn>
        </div>
      </ErpStack>
    </ErpPanel>
  );
}
