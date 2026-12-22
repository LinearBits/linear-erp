import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { currencyDecimals } from '../lib/liabilities';
import { monthsToRepay } from '../lib/loans';
import { PaymentFields, usePaymentDetails } from './PaymentFields';

const FORM_ID = 'payroll-loan-form';

interface LoanSheetProps {
  readonly loanId: string;
  readonly employee: string;
  readonly currency: string | undefined;
  readonly money: (value: unknown) => string;
  readonly onClose: () => void;
  /** After it is recorded, before the sheet closes. */
  readonly onDone: () => void;
}

/** A small form about a loan: checks, saves, and says what went wrong. */
export function LoanForm({
  title,
  subtitle,
  saveLabel,
  saved,
  changed,
  saving,
  setSaving,
  check,
  save,
  onClose,
  onDone,
  children,
}: {
  readonly title: string;
  readonly subtitle: string;
  readonly saveLabel: string;
  readonly saved: string;
  readonly changed: boolean;
  readonly saving: boolean;
  readonly setSaving: (saving: boolean) => void;
  /** Marks what is wrong; true when nothing is. */
  readonly check: () => boolean;
  readonly save: () => Promise<unknown>;
  readonly onClose: () => void;
  readonly onDone: () => void;
  readonly children: ReactNode;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const [error, setError] = useState<string | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);
  const { guard, prompt } = useUnsavedChanges(changed, {
    body: 'What you typed here has not been saved.',
  });
  const close = () => {
    if (!saving) guard(onClose);
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    setError(null);
    if (!check()) {
      setFailedTries((n) => n + 1);
      return;
    }
    setSaving(true);
    try {
      await save();
      toast.push(saved, 'success');
      onDone();
      onClose();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'It did not save.');
    } finally {
      setSaving(false);
    }
  };
  return (
    <Sheet
      open
      onClose={close}
      title={title}
      subtitle={subtitle}
      footer={
        <>
          <Btn variant="quiet" disabled={saving} onClick={close}>
            Back
          </Btn>
          <Btn type="submit" form={FORM_ID} variant="primary" loading={saving}>
            {saving ? 'Saving…' : saveLabel}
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
        {children}
      </form>
      {prompt}
    </Sheet>
  );
}

/** Hands an approved loan over. The server pays a loan once, however often it is sent. */
export function PayOutSheet({
  loanId,
  employee,
  money,
  amount,
  onClose,
  onDone,
}: LoanSheetProps & { readonly amount: number }) {
  const payment = usePaymentDetails();
  const [saving, setSaving] = useState(false);
  return (
    <LoanForm
      title={`Pay out: ${employee}`}
      subtitle="Records the payment and posts it to the ledger. It does not send money by itself."
      saveLabel={`Pay out ${money(amount)}`}
      saved="Paid out. Payroll takes it back from the next pay."
      changed={payment.changed}
      saving={saving}
      setSaving={setSaving}
      check={payment.check}
      save={() => callErpFunction('payOutEmployeeLoan', { id: loanId, ...payment.payload() })}
      onClose={onClose}
      onDone={onDone}
    >
      <PaymentFields payment={payment} disabled={saving} />
    </LoanForm>
  );
}

/** Mount it per repayment (`key={repaymentId}`): the id makes a retry record it once. */
export function RepaymentSheet({
  loanId,
  repaymentId,
  employee,
  currency,
  money,
  owed,
  onClose,
  onDone,
}: LoanSheetProps & {
  readonly repaymentId: string;
  /** What can be paid back now: what is owed, less what unapproved payroll runs hold. */
  readonly owed: number;
}) {
  const payment = usePaymentDetails();
  const [amount, setAmount] = useState('');
  const [wrong, setWrong] = useState<string | undefined>();
  const [saving, setSaving] = useState(false);
  const value = Number(amount);
  return (
    <LoanForm
      title={`Record repayment: ${employee}`}
      subtitle="Money the employee paid back outside payroll. It comes off the last deductions first."
      saveLabel="Record repayment"
      saved="Repayment recorded"
      changed={payment.changed || amount !== ''}
      saving={saving}
      setSaving={setSaving}
      check={() => {
        const problem = !(value > 0)
          ? 'Enter how much was paid back.'
          : value > owed
            ? `At most ${money(owed)} can be paid back now.`
            : undefined;
        setWrong(problem);
        return payment.check() && problem === undefined;
      }}
      save={() =>
        callErpFunction('recordEmployeeLoanRepayment', {
          id: loanId,
          repayment_id: repaymentId,
          amount: value,
          ...payment.payload(),
        })
      }
      onClose={onClose}
      onDone={onDone}
    >
      <Field label="Amount" required hint={`${money(owed)} can be paid back now.`} error={wrong}>
        <TextInput
          type="number"
          inputMode="decimal"
          min={0}
          step={10 ** -currencyDecimals(currency)}
          value={amount}
          required
          disabled={saving}
          onChange={(e) => {
            setAmount(e.target.value);
            setWrong(undefined);
          }}
        />
      </Field>
      <PaymentFields payment={payment} disabled={saving} incoming />
    </LoanForm>
  );
}

/** Changes how fast the rest is taken, or puts it off to a later month. */
export function RescheduleSheet({
  loanId,
  employee,
  currency,
  monthly,
  nextDate,
  planned,
  onClose,
  onDone,
}: LoanSheetProps & {
  readonly monthly: number;
  /** When payroll takes the next part now. */
  readonly nextDate: string;
  /** What is still to be taken. */
  readonly planned: number;
}) {
  const [initial] = useState(() => ({
    amount: monthly.toFixed(currencyDecimals(currency)),
    date: nextDate || localIsoDay(),
  }));
  const [amount, setAmount] = useState(initial.amount);
  const [date, setDate] = useState(initial.date);
  const [wrong, setWrong] = useState<'amount' | 'date' | null>(null);
  const [saving, setSaving] = useState(false);
  const value = Number(amount);
  const months = monthsToRepay(planned, value);
  return (
    <LoanForm
      title={`Change deductions: ${employee}`}
      subtitle="Changes what payroll has not taken yet. What is owed stays the same."
      saveLabel="Change deductions"
      saved="Deductions changed"
      changed={amount !== initial.amount || date !== initial.date}
      saving={saving}
      setSaving={setSaving}
      check={() => {
        const problem = !(value > 0) ? 'amount' : !date ? 'date' : null;
        setWrong(problem);
        return problem === null;
      }}
      save={() =>
        callErpFunction('rescheduleEmployeeLoan', {
          id: loanId,
          installment_amount: value,
          next_deduction_date: date,
        })
      }
      onClose={onClose}
      onDone={onDone}
    >
      <Field
        label="Taken each month"
        required
        error={wrong === 'amount' ? 'Enter how much to take each month.' : undefined}
      >
        <TextInput
          type="number"
          inputMode="decimal"
          min={0}
          step={10 ** -currencyDecimals(currency)}
          value={amount}
          required
          disabled={saving}
          onChange={(e) => setAmount(e.target.value)}
        />
      </Field>
      <Field
        label="Next deduction"
        required
        hint="The first payroll run that ends on or after this day takes it."
        error={wrong === 'date' ? 'Enter the day of the next deduction.' : undefined}
      >
        <TextInput
          type="date"
          value={date}
          required
          disabled={saving}
          onChange={(e) => setDate(e.target.value)}
        />
      </Field>
      {months && (
        <p role="status" className={cn(chromeText.sm, 'text-ink2')}>
          {`Repaid in ${months}.`}
        </p>
      )}
    </LoanForm>
  );
}
