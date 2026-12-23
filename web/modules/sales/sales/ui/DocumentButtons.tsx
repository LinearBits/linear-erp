import type { ReactNode, Ref } from 'react';
import { Banknote, Copy, FileMinus, FileText, Mail, Pencil, Printer, Truck } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { RecordAutomationsButton } from '@erp/components/EntityAutomations';
import { RecordActions } from '@erp/components/RecordExtensions';
import type { DocumentSpec } from '../lib/documents';
import { isCopyable, isEditable, type DocKind } from '../lib/orderComposer';

/** The composer for a saved document: to change it, or to start a new one from it. */
function composerPath(spec: DocumentSpec, mode: 'id' | 'copy', id: string): string {
  return `${erpModulePath('sales', 'compose')}?type=${spec.kind}&${mode}=${encodeURIComponent(id)}`;
}

const PRIMARY_STEPS = new Set(['convert', 'invoice', 'issue']);

/** What can be done with a document from its page header. */
export function DocumentButtons({
  stepsRef,
  spec,
  record,
  title,
  actions,
  running,
  paymentPath,
  canInvoicePart,
  canCredit,
  onDeliver,
  onPrint,
  onEmail,
  emailing,
  onInvoicePart,
  onCredit,
  onAction,
  children,
}: {
  readonly stepsRef: Ref<HTMLDivElement>;
  readonly spec: DocumentSpec;
  readonly record: ErpRecord;
  readonly title: string;
  readonly actions: readonly ErpEntityAction[];
  /** The step in flight. */
  readonly running: string | null;
  /** Where to record a payment, when one can be. */
  readonly paymentPath: string | null;
  readonly canInvoicePart: boolean;
  readonly canCredit: boolean;
  /** Sends goods of an order; null when none are left to send or the role may not. */
  readonly onDeliver: (() => void) | null;
  readonly onPrint: () => void;
  readonly onEmail: (() => void) | null;
  readonly emailing: boolean;
  readonly onInvoicePart: () => void;
  readonly onCredit: () => void;
  readonly onAction: (action: ErpEntityAction) => void;
  readonly children: ReactNode;
}) {
  const can = useErpCan();
  const busy = running !== null;
  const id = String(record.id);
  const composes = spec.kind !== 'credit-note';
  const kind: DocKind = spec.entity;
  return (
    <div ref={stepsRef} className="contents">
      {composes && isEditable(kind, record) && can(`${spec.resource}:edit`) && (
        <ButtonLink
          to={composerPath(spec, 'id', id)}
          variant="ghost"
          icon={<Pencil className="size-3.5" />}
        >
          Edit
        </ButtonLink>
      )}
      {composes && isCopyable(kind, record) && can(`${spec.resource}:create`) && (
        <ButtonLink
          to={composerPath(spec, 'copy', id)}
          variant="ghost"
          icon={<Copy className="size-3.5" />}
        >
          Duplicate
        </ButtonLink>
      )}
      <Btn
        variant="ghost"
        icon={<Printer className="size-3.5" />}
        aria-keyshortcuts="p"
        onClick={onPrint}
      >
        Print
      </Btn>
      <RecordActions entity={spec.entity} record={record} />
      <RecordAutomationsButton
        entity={spec.entity}
        recordId={id}
        recordLabel={title}
        record={record}
      />
      {(onEmail || emailing) && (
        <Btn
          variant="ghost"
          icon={<Mail className="size-3.5" />}
          disabled={!onEmail}
          onClick={() => onEmail?.()}
        >
          Email
        </Btn>
      )}
      {paymentPath && (
        <ButtonLink to={paymentPath} variant="primary" icon={<Banknote className="size-3.5" />}>
          Record payment
        </ButtonLink>
      )}
      {onDeliver && (
        <Btn
          variant="ghost"
          icon={<Truck className="size-3.5" />}
          disabled={busy}
          onClick={onDeliver}
        >
          Deliver
        </Btn>
      )}
      {canInvoicePart && (
        <Btn
          variant="ghost"
          icon={<FileText className="size-3.5" />}
          disabled={busy}
          onClick={onInvoicePart}
        >
          Invoice part
        </Btn>
      )}
      {canCredit && (
        <Btn
          variant="ghost"
          icon={<FileMinus className="size-3.5" />}
          disabled={busy}
          onClick={onCredit}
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
            variant={action.danger ? 'danger' : PRIMARY_STEPS.has(action.id) ? 'primary' : 'ghost'}
            disabled={busy && !inFlight}
            loading={inFlight}
            onClick={() => onAction(action)}
          >
            {action.label}
          </Btn>
        );
      })}
      {children}
    </div>
  );
}
