import { useEffect, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogShortcutHint,
  Field,
  PillChoiceGroup,
  QuickFillChips,
  SyntaxClauseChip,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '../../lib/errors';

const FORM_ID = 'hr-request-loan-form';

/**
 * Asking for an advance or a loan. Mount it per request (`key={requestId}`):
 * the id makes a retry ask once.
 */
export function RequestLoanSheet({
  requestId,
  currency,
  onClose,
  onDone,
}: {
  readonly requestId: string;
  readonly currency: string | undefined;
  readonly onClose: () => void;
  readonly onDone: () => void;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const [today] = useState(localIsoDay);
  const [kind, setKind] = useState<'advance' | 'loan'>('advance');
  const [amount, setAmount] = useState('');
  const [monthly, setMonthly] = useState('');
  const [first, setFirst] = useState(today);
  const [reason, setReason] = useState('');
  const [wrong, setWrong] = useState<'amount' | 'monthly' | 'first' | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [sending, setSending] = useState(false);
  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);
  const { guard, prompt } = useUnsavedChanges(
    amount !== '' || monthly !== '' || reason !== '' || kind !== 'advance' || first !== today,
    { body: 'Your request has not been sent.' },
  );
  const close = () => {
    if (!sending) guard(onClose);
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (sending) return;
    setError(null);
    const each = Number(monthly);
    const problem = !(Number(amount) > 0)
      ? 'amount'
      : kind === 'loan' && !(each > 0 && each <= Number(amount))
        ? 'monthly'
        : !first || first < today
          ? 'first'
          : null;
    setWrong(problem);
    if (problem) {
      setFailedTries((n) => n + 1);
      return;
    }
    setSending(true);
    try {
      await callErpFunction('requestMyLoan', {
        request_id: requestId,
        kind,
        principal: Number(amount),
        ...(kind === 'loan' ? { installment_amount: each } : {}),
        first_deduction_date: first,
        ...(reason.trim() ? { reason: reason.trim() } : {}),
      });
      toast.push('Request sent. You will see the answer here.', 'success');
      onDone();
      onClose();
    } catch (err) {
      setError(errorText(err, 'The request was not sent.'));
    } finally {
      setSending(false);
    }
  };
  return (
    <Sheet
      open
      onClose={close}
      title="Ask for money"
      subtitle="Someone who approves payroll decides. What you get is taken back from your pay."
      footer={
        <>
          <DialogShortcutHint label="to send" className="me-auto" />
          <Btn variant="quiet" disabled={sending} onClick={close}>
            Back
          </Btn>
          <Btn type="submit" form={FORM_ID} variant="primary" loading={sending}>
            {sending ? 'Sending…' : 'Send request'}
          </Btn>
        </>
      }
    >
      <form
        ref={formRef}
        id={FORM_ID}
        noValidate
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <div className="flex flex-col gap-1">
          <span id="loan-kind-label" className={cn(chromeText.xs, 'font-medium text-ink2')}>
            What you need
          </span>
          <PillChoiceGroup<'advance' | 'loan'>
            aria-labelledby="loan-kind-label"
            value={kind}
            disabled={sending}
            showIndicator={false}
            onChange={setKind}
            options={[
              { value: 'advance', label: 'Salary advance', description: 'Taken back from one pay' },
              { value: 'loan', label: 'Loan', description: 'Taken back over several months' },
            ]}
          />
        </div>
        <Field
          label={currency ? `Amount (${currency})` : 'Amount'}
          required
          afterLabel={currency ? <SyntaxClauseChip>{currency}</SyntaxClauseChip> : undefined}
          error={wrong === 'amount' ? 'Enter how much you need.' : undefined}
        >
          <TextInput
            type="number"
            inputMode="decimal"
            min={0}
            step="any"
            value={amount}
            required
            disabled={sending}
            onChange={(e) => setAmount(e.target.value)}
          />
        </Field>
        {kind === 'loan' && (
          <Field
            label="Taken from your pay each month"
            required
            error={wrong === 'monthly' ? 'Enter an amount up to what you ask for.' : undefined}
          >
            <TextInput
              type="number"
              inputMode="decimal"
              min={0}
              step="any"
              value={monthly}
              required
              disabled={sending}
              onChange={(e) => setMonthly(e.target.value)}
            />
          </Field>
        )}
        <Field
          label={kind === 'loan' ? 'First taken from the pay after' : 'Taken from the pay after'}
          required
          hint="The first pay period that ends on or after this day."
          error={wrong === 'first' ? 'Choose today or a later day.' : undefined}
          quickFill={
            <QuickFillChips
              label="Quick pay dates"
              activeValue={first}
              disabled={sending}
              onPick={setFirst}
              options={[0, 14, 30].map((days) => {
                const d = new Date();
                d.setDate(d.getDate() + days);
                const iso = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
                return { label: days === 0 ? 'Today' : `+${days}d`, value: iso };
              })}
            />
          }
        >
          <TextInput
            type="date"
            value={first}
            min={today}
            required
            disabled={sending}
            onChange={(e) => setFirst(e.target.value)}
          />
        </Field>
        <Field label="What it is for">
          <TextArea
            value={reason}
            rows={2}
            maxLength={500}
            disabled={sending}
            onChange={(e) => setReason(e.target.value)}
          />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}
