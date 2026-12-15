import { useState } from 'react';
import { Btn, chromeText, cn, Field, TextArea, useToast } from '@linearbits/sdk/ui';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { useActionAvailable } from '@erp/hooks/useErpActionContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/**
 * A record's lifecycle steps as buttons. A step that asks first (a confirm or
 * a reason) opens a small sheet saying what it does before it runs.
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

  const run = async (action: ErpEntityAction, typed: string) => {
    setRunning(action.id);
    setError(null);
    try {
      await action.run(record, typed.trim() ? { reason: typed.trim() } : {});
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
  const missingReason = pending?.reason?.required === true && !reason.trim();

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
              if (action.confirm || action.reason) setPending(action);
              else void run(action, '');
            }}
          >
            {action.label}
          </Btn>
        );
      })}
      <Sheet
        open={pending !== null}
        onClose={() => !busy && setPending(null)}
        title={pending ? `${pending.label}: ${title}` : title}
        footer={
          pending && (
            <>
              <Btn variant="quiet" disabled={busy} onClick={() => setPending(null)}>
                Back
              </Btn>
              <Btn
                variant={pending.danger ? 'danger' : 'primary'}
                disabled={missingReason}
                loading={busy}
                onClick={() => void run(pending, reason)}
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
            {pending.reason && (
              <Field label={pending.reason.label} required={pending.reason.required === true}>
                <TextArea
                  value={reason}
                  rows={3}
                  required={pending.reason.required}
                  autoFocus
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
