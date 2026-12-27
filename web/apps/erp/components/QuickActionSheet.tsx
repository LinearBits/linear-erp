import { useEffect, useId, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ExternalLinkIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextArea, useToast } from '@linearbits/sdk/ui';
import type { ErpEntityAction, ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { useActionAvailable } from '@erp/hooks/useErpActionContext';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { actionDoneText, actionDoneTone, ReasonRequired } from './entityActions';
import { ErpFormError } from './ErpFormError';
import { FieldValue } from './FieldValue';
import { RecordAutomationBar } from './RecordAutomationBar';
import { Sheet, SheetCancel } from './Sheet';

interface Pending {
  readonly action: ErpEntityAction;
  readonly reason: { readonly label: string; readonly required: boolean } | null;
}

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/**
 * A record opened from a calendar, floor plan, or board: its key fields and
 * its lifecycle steps (the same `ErpEntityAction`s its entity surface runs),
 * with the confirm or reason step inline. The full record stays one link away.
 */
export function QuickActionSheet({
  record,
  entity,
  onClose,
  title,
  subtitle,
  fields,
  refLabels,
  actions,
  resource,
  statusField = 'status',
  onDone,
  recordLink,
  children,
}: {
  /** The record on show; null closes the sheet. */
  readonly record: ErpRecord | null;
  /** Its type: shows what acts on it. */
  readonly entity: string;
  readonly onClose: () => void;
  readonly title: string;
  readonly subtitle?: string | undefined;
  readonly fields: readonly ErpEntityField[];
  readonly refLabels: ReadonlyMap<string, string>;
  readonly actions: readonly ErpEntityAction[];
  /** Permission resource; an action without its own permission needs `<resource>:edit`. */
  readonly resource: string;
  readonly statusField?: string;
  /** After a step succeeds: re-read what it changed. */
  readonly onDone: () => void;
  readonly recordLink?: { readonly to: string; readonly label: string } | undefined;
  readonly children?: ReactNode;
}) {
  const can = useErpCan();
  const available = useActionAvailable();
  const currency = useErpCurrency();
  const toast = useToast();
  const reasonId = useId();
  const [pending, setPending] = useState<Pending | null>(null);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const recordId = record?.id;

  useEffect(() => {
    setPending(null);
    setReason('');
    setError(null);
  }, [recordId]);

  const status = record ? String(record[statusField] ?? '').toLowerCase() : '';
  const steps = record
    ? actions.filter(
        (action) =>
          (!action.from || action.from.includes(status)) &&
          can(action.permission ?? `${resource}:edit`) &&
          available(action, record),
      )
    : [];

  const run = async (action: ErpEntityAction, typed: string) => {
    if (!record) return;
    setBusy(true);
    setError(null);
    try {
      const result = await action.run(record, typed.trim() ? { reason: typed.trim() } : {});
      toast.push(actionDoneText(action, result), actionDoneTone(result));
      onDone();
      onClose();
    } catch (err) {
      if (err instanceof ReasonRequired) {
        setPending({ action, reason: { label: err.prompt, required: true } });
        setError(err.message);
        return;
      }
      setError(errorText(err, `Could not ${action.label.toLowerCase()}.`));
    } finally {
      setBusy(false);
    }
  };

  const start = (action: ErpEntityAction) => {
    setError(null);
    if (action.confirm || action.reason) {
      setReason('');
      setPending({
        action,
        reason: action.reason
          ? { label: action.reason.label, required: action.reason.required === true }
          : null,
      });
      return;
    }
    void run(action, '');
  };

  const context = { refLabels, fallbackCurrency: currency };
  const missingReason = pending?.reason?.required === true && !reason.trim();

  return (
    <Sheet
      open={record !== null}
      onClose={onClose}
      dirty={pending !== null && reason.trim() !== ''}
      busy={busy}
      title={title}
      subtitle={subtitle}
      footer={
        pending ? (
          <>
            <SheetCancel
              onLeave={() => {
                setPending(null);
                setReason('');
              }}
            >
              Back
            </SheetCancel>
            <Btn
              variant={pending.action.danger ? 'danger' : 'primary'}
              disabled={busy || missingReason}
              onClick={() => void run(pending.action, reason)}
            >
              {busy ? 'Working…' : pending.action.label}
            </Btn>
          </>
        ) : (
          <>
            {recordLink && (
              <Link
                to={recordLink.to}
                className={cn(
                  chromeText.sm,
                  'mr-auto inline-flex items-center gap-1 text-[var(--eh-ink,var(--accent))] hover:underline',
                )}
              >
                {recordLink.label}
                <ExternalLinkIcon aria-hidden="true" className="size-3.5" />
              </Link>
            )}
            {steps.map((action) => (
              <Btn
                key={action.id}
                variant={action.danger ? 'danger' : 'ghost'}
                disabled={busy}
                onClick={() => start(action)}
              >
                {action.label}
              </Btn>
            ))}
          </>
        )
      }
    >
      {record && (
        <div className="flex flex-col gap-4">
          {error && <ErpFormError>{error}</ErpFormError>}
          {!pending && <RecordAutomationBar entity={entity} record={record} recordLabel={title} />}
          {pending ? (
            <div className="flex flex-col gap-3">
              {pending.action.confirm && (
                <p className={cn(chromeText.sm, 'text-ink2')}>{pending.action.confirm}</p>
              )}
              {pending.reason && (
                <Field label={`${pending.reason.label}${pending.reason.required ? ' *' : ''}`}>
                  <TextArea
                    id={reasonId}
                    value={reason}
                    rows={3}
                    required={pending.reason.required}
                    autoFocus
                    onChange={(e) => setReason(e.target.value)}
                  />
                </Field>
              )}
            </div>
          ) : (
            <dl className="grid grid-cols-[minmax(7rem,auto)_1fr] gap-x-3 gap-y-2">
              {fields.map((field) => (
                <div key={field.key} className="contents">
                  <dt className={cn(chromeText.xs, 'pt-0.5 font-medium text-ink3')}>
                    {field.label}
                  </dt>
                  <dd className={cn(chromeText.sm, 'm-0 min-w-0 break-words text-ink')}>
                    <FieldValue field={field} record={record} context={context} />
                  </dd>
                </div>
              ))}
            </dl>
          )}
          {!pending && children}
        </div>
      )}
    </Sheet>
  );
}
