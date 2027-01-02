import { useRef, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, Skeleton, TextArea, useToast } from '@linearbits/sdk/ui';
import { createRetryKey } from '@erp/kit/retryKey';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { OpenTillField } from '@erp/components/OpenTillField';
import { ErpStack } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import {
  depositActions,
  depositProblems,
  depositRequest,
  depositText,
  invalidateAfterDeposit,
  movesMoney,
  needsReason,
  PAID_BY,
  useDeposit,
  type Deposit,
  type DepositAction,
  type DepositForm,
  type PaidBy,
} from '../lib/deposit';

const LABELS: Readonly<Record<DepositAction, string>> = {
  take: 'Take the deposit',
  waive: 'Book without it',
  return: 'Return it',
  keep: 'Keep it',
  undo: 'Undo the last step',
};

const DONE: Readonly<Record<DepositAction, string>> = {
  take: 'Deposit taken',
  waive: 'No deposit is asked',
  return: 'Deposit returned',
  keep: 'Deposit kept',
  undo: 'Undone',
};

const EMPTY: DepositForm = { method: 'card', reason: '', sessionId: '', registerId: '' };

function asPaidBy(method: string | undefined): PaidBy {
  return PAID_BY.find((option) => option.value === method)?.value ?? 'card';
}

function DepositStep({
  id,
  deposit,
  action,
  onDone,
  onClose,
}: {
  readonly id: string;
  readonly deposit: Deposit;
  readonly action: DepositAction;
  readonly onDone: () => void;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLElement>(null);
  const retry = useRef(createRetryKey());
  const [form, setForm] = useState<DepositForm>({ ...EMPTY, method: asPaidBy(deposit.paid_with) });
  const [tried, setTried] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const problems = depositProblems(deposit, action, form);
  const change = (patch: Partial<DepositForm>) => setForm((current) => ({ ...current, ...patch }));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    setTried(true);
    if (problems.till || problems.reason) {
      requestAnimationFrame(() => focusFirstInvalid(formRef.current));
      return;
    }
    const { name, payload } = depositRequest(id, deposit, action, form);
    setError(null);
    setSaving(true);
    try {
      await callErpFunction(
        name,
        action === 'waive'
          ? payload
          : { ...payload, idempotency_key: retry.current.keyFor(JSON.stringify([name, payload])) },
      );
      retry.current.settle();
      toast.push(DONE[action], 'success');
      invalidateAfterDeposit();
      onDone();
    } catch (err) {
      retry.current.settle(err);
      setError(err instanceof Error && err.message ? err.message : 'Nothing was recorded.');
    } finally {
      setSaving(false);
    }
  };

  const cash = movesMoney(deposit, action, form.method) === 'cash';
  return (
    <ErpStack
      as="form"
      ref={formRef}
      noValidate
      aria-label={LABELS[action]}
      onSubmit={(e) => void submit(e)}
    >
      {(action === 'take' || action === 'return') && (
        <Segments<PaidBy>
          label={action === 'take' ? 'Paid by' : 'Returned by'}
          value={form.method}
          disabled={saving}
          onChange={(method) => change({ method })}
          options={PAID_BY}
        />
      )}
      {cash && (
        <OpenTillField
          label="Till"
          value={form.sessionId ? form : null}
          disabled={saving}
          error={tried ? problems.till : undefined}
          onChange={(till) =>
            change({ sessionId: till?.sessionId ?? '', registerId: till?.registerId ?? '' })
          }
        />
      )}
      {action !== 'take' && (
        <Field
          label="Reason"
          required={needsReason(deposit, action)}
          error={tried ? problems.reason : undefined}
          hint={
            action === 'undo' && movesMoney(deposit, action, form.method)
              ? 'For a step recorded by mistake. The money is booked back the way it came.'
              : undefined
          }
        >
          <TextArea
            placeholder="Canceled a day ahead, so the deposit goes back."
            rows={2}
            maxLength={500}
            disabled={saving}
            value={form.reason}
            onChange={(e) => change({ reason: e.target.value })}
          />
        </Field>
      )}
      {error && <ErpFormError>{error}</ErpFormError>}
      <div className="flex flex-wrap gap-2">
        <Btn type="submit" size="sm" variant="primary" loading={saving}>
          {LABELS[action]}
        </Btn>
        <Btn size="sm" variant="quiet" disabled={saving} onClick={onClose}>
          Cancel
        </Btn>
      </div>
    </ErpStack>
  );
}

/** A reservation's deposit: what is asked or held, and what can be done with it. */
export function DepositPanel({
  recordId,
  onChanged,
}: {
  readonly recordId: string;
  readonly onChanged: () => void;
}) {
  const can = useErpCan();
  const deposit = useDeposit(recordId);
  const [action, setAction] = useState<DepositAction | null>(null);
  if (deposit.error && !deposit.data) {
    return (
      <LoadFailed
        bare
        title="Could not load the deposit."
        error={deposit.error}
        onRetry={deposit.reload}
      />
    );
  }
  if (!deposit.data) return <Skeleton className="h-10 w-full" ariaLabel="Loading the deposit" />;
  const current = deposit.data;
  const mayEdit = can('reservations:edit');
  const allowed = depositActions(current).filter(
    (step) => mayEdit && (step === 'waive' || can('payment:create')),
  );
  return (
    <div className="flex flex-col gap-2">
      <p className={cn(chromeText.sm, 'm-0 text-ink')}>{depositText(current)}</p>
      {current.outcome && (
        <p className={cn(chromeText.xs, 'm-0 text-warn')}>
          {`${current.outcome_reason ?? ''} Your terms say to ${current.outcome} it.`.trim()}
        </p>
      )}
      {current.note && (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{`Note: ${current.note}`}</p>
      )}
      {action && allowed.includes(action) ? (
        <DepositStep
          key={action}
          id={recordId}
          deposit={current}
          action={action}
          onClose={() => setAction(null)}
          onDone={() => {
            setAction(null);
            deposit.reload();
            onChanged();
          }}
        />
      ) : (
        allowed.length > 0 && (
          <div className="flex flex-wrap gap-2" data-print="hide">
            {allowed.map((step, i) => (
              <Btn
                key={step}
                size="sm"
                variant={i === 0 && step !== 'undo' ? 'primary' : 'quiet'}
                onClick={() => setAction(step)}
              >
                {LABELS[step]}
              </Btn>
            ))}
          </div>
        )
      )}
    </div>
  );
}
