import { useEffect, useState } from 'react';
import { Btn, chromeText, cn, Field, TextArea, useToast } from '@linearbits/sdk/ui';
import {
  coerceFormValue,
  type ErpActionInput,
  type ErpEntityAction,
  type ErpRecord,
} from '@erp/kit/entity';
import { useActionAvailable } from '@erp/hooks/useErpActionContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import { FieldInput } from '@erp/components/EntityForm';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet, SheetCancel } from '@erp/components/Sheet';

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/**
 * A record's lifecycle steps as buttons. A step that asks first (a confirm,
 * a value, or a reason) opens a small sheet saying what it does before it runs.
 */
export function RunSteps({
  record,
  actions,
  resource,
  onDone,
  title,
}: {
  readonly record: ErpRecord;
  readonly actions: readonly ErpEntityAction[];
  /** Permission resource for steps without their own permission. */
  readonly resource: string;
  readonly onDone: () => void;
  /** Names the sheet ("PR-0004"). */
  readonly title: string;
}) {
  const can = useErpCan();
  const available = useActionAvailable();
  const toast = useToast();
  const [pending, setPending] = useState<ErpEntityAction | null>(null);
  const [reason, setReason] = useState('');
  const [value, setValue] = useState<string | boolean>('');
  const [running, setRunning] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const status = String(record['status'] ?? '').toLowerCase();
  const steps = actions.filter(
    (a) =>
      (!a.from || a.from.includes(status)) &&
      can(a.permission ?? `${resource}:edit`) &&
      available(a, record),
  );

  const busy = running !== null;

  useEffect(() => {
    if (!busy && pending && !steps.some((s) => s.id === pending.id)) setPending(null);
  }, [busy, pending, steps]);

  const run = async (action: ErpEntityAction, input: ErpActionInput) => {
    setRunning(action.id);
    setError(null);
    try {
      await action.run(record, input);
      toast.push(action.done, 'success');
      setPending(null);
      onDone();
    } catch (err) {
      const message = errorText(err, `Could not ${action.label.toLowerCase()}.`);
      if (pending) setError(message);
      else toast.push(message, 'error');
    } finally {
      setRunning(null);
    }
  };

  if (steps.length === 0) return null;
  const missing =
    (pending?.reason?.required === true && !reason.trim()) ||
    (pending?.input?.required === true && String(value ?? '').trim() === '');
  const typed = (action: ErpEntityAction): ErpActionInput => ({
    ...(reason.trim() ? { reason: reason.trim() } : {}),
    ...(action.input ? { value: coerceFormValue(action.input, value) } : {}),
  });

  return (
    <>
      {steps.map((action) => {
        const runningHere = running === action.id && pending === null;
        return (
          <Btn
            key={action.id}
            size="sm"
            variant={action.danger ? 'danger' : action.id === steps[0]?.id ? 'primary' : 'ghost'}
            disabled={busy && !runningHere}
            loading={runningHere}
            onClick={() => {
              setError(null);
              setReason('');
              setValue('');
              if (action.confirm || action.reason || action.input) setPending(action);
              else void run(action, {});
            }}
          >
            {action.label}
          </Btn>
        );
      })}
      <Sheet
        open={pending !== null}
        onClose={() => setPending(null)}
        dirty={reason.trim() !== '' || value !== ''}
        busy={busy}
        title={pending ? `${pending.label}: ${title}` : title}
        footer={
          pending && (
            <>
              <SheetCancel>Back</SheetCancel>
              <Btn
                variant={pending.danger ? 'danger' : 'primary'}
                disabled={missing}
                loading={busy}
                onClick={() => void run(pending, typed(pending))}
              >
                {busy ? 'Working…' : pending.label}
              </Btn>
            </>
          )
        }
      >
        {pending && (
          <div className="flex flex-col gap-3">
            {error && <ErpFormError>{error}</ErpFormError>}
            {pending.confirm && <p className={cn(chromeText.sm, 'text-ink2')}>{pending.confirm}</p>}
            {pending.input && (
              <Field
                label={pending.input.label}
                required={pending.input.required === true}
                hint={pending.input.hint}
              >
                <FieldInput
                  field={pending.input}
                  value={value}
                  disabled={busy}
                  onChange={setValue}
                />
              </Field>
            )}
            {pending.reason && (
              <Field label={pending.reason.label} required={pending.reason.required === true}>
                <TextArea
                  value={reason}
                  rows={3}
                  disabled={busy}
                  required={pending.reason.required}
                  autoFocus={!pending.input}
                  onChange={(e) => setReason(e.target.value)}
                />
              </Field>
            )}
          </div>
        )}
      </Sheet>
    </>
  );
}
