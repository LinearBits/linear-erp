import { useRef, useState, type FormEvent } from 'react';
import { flushSync } from 'react-dom';
import { Btn, chromeText, cn, Field, TextArea } from '@linearbits/sdk/ui';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';

export interface PendingStep {
  readonly record: ErpRecord;
  readonly action: ErpEntityAction;
}

/**
 * Asks before a lifecycle step that needs it: a confirmation, or, for a step
 * that takes a reason (cancel), a sheet with the confirmation and the reason.
 */
export function StepDialog({
  pending,
  busy,
  onRun,
  onClose,
}: {
  readonly pending: PendingStep | null;
  readonly busy: boolean;
  /** Runs the step with the reason typed (blank when none). */
  readonly onRun: (step: PendingStep, reason: string) => void;
  readonly onClose: () => void;
}) {
  const [reason, setReason] = useState('');
  const [missing, setMissing] = useState(false);
  const [askedFor, setAskedFor] = useState(pending);
  const formRef = useRef<HTMLFormElement>(null);
  if (askedFor !== pending) {
    setAskedFor(pending);
    setReason('');
    setMissing(false);
  }
  const prompt = pending?.action.reason;
  const title = pending
    ? `${pending.action.label} ${String(pending.record['customer_name'] ?? 'this subscription')}?`
    : '';

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!pending || busy) return;
    if (prompt?.required && !reason.trim()) {
      flushSync(() => setMissing(true));
      focusFirstInvalid(formRef.current);
      return;
    }
    onRun(pending, reason.trim());
  };

  return (
    <>
      <ConfirmDialog
        open={pending !== null && !prompt}
        title={title}
        body={pending?.action.confirm ?? ''}
        confirmLabel={pending?.action.label ?? 'Confirm'}
        tone={pending?.action.danger ? 'danger' : 'primary'}
        busy={busy}
        onConfirm={() => pending && onRun(pending, '')}
        onClose={onClose}
      />
      <Sheet
        open={pending !== null && prompt !== undefined}
        onClose={onClose}
        dirty={reason.trim() !== ''}
        busy={busy}
        title={title}
        subtitle={pending ? String(pending.record['plan_name'] ?? '') || undefined : undefined}
      >
        <form ref={formRef} onSubmit={submit} className="flex flex-col gap-3">
          {pending?.action.confirm && (
            <p className={cn(chromeText.sm, 'text-ink2')}>{pending.action.confirm}</p>
          )}
          <Field
            label={prompt?.label ?? 'Reason'}
            required={prompt?.required === true}
            error={missing ? 'Say why, so it is on the record.' : undefined}
          >
            <TextArea
              placeholder="Closed for the season, starts again in the spring."
              rows={3}
              disabled={busy}
              value={reason}
              onChange={(e) => {
                setReason(e.target.value);
                setMissing(false);
              }}
            />
          </Field>
          <Btn
            type="submit"
            variant={pending?.action.danger ? 'danger' : 'primary'}
            loading={busy}
            className="self-end"
          >
            {`${pending?.action.label ?? 'Confirm'} subscription`}
          </Btn>
        </form>
      </Sheet>
    </>
  );
}
