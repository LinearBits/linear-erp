import { useState } from 'react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { SaveSheet } from '@erp/components/SaveSheet';
import { currencyDecimals } from '../lib/liabilities';
import { monthsToRepay } from '../lib/loans';
import { PaymentFields, usePaymentDetails } from './PaymentFields';

interface LoanSheetProps {
  readonly loanId: string;
  readonly employee: string;
  readonly currency: string | undefined;
  readonly money: (value: unknown) => string;
  readonly onClose: () => void;
  /** After it is recorded, before the sheet closes. */
  readonly onDone: () => void;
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
    <SaveSheet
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
    </SaveSheet>
  );
}

/** Mount it per repayment (`key={repaymentId}`): the id makes a retry record it once. */
function decimalsExceeded(value: number, decimals: number): boolean {
  const factor = 10 ** Math.max(0, Math.floor(decimals));
  return Math.abs(Math.round(value * factor) - value * factor) > 1e-6;
}

const MAX_LOAN_INSTALLMENTS = 120;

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
  const decimals = currencyDecimals(currency);
  const value = Number(amount);
  return (
    <SaveSheet
      title={`Record repayment: ${employee}`}
      subtitle="Money the employee paid back outside payroll. It comes off the last deductions first."
      saveLabel="Record repayment"
      saved="Repayment recorded"
      changed={payment.changed || amount !== ''}
      saving={saving}
      setSaving={setSaving}
      check={() => {
        const problem =
          !Number.isFinite(value) || !(value > 0)
            ? 'Enter how much was paid back.'
            : value > 1e9
              ? 'Amount is too large.'
              : decimalsExceeded(value, decimals)
                ? decimals === 0
                  ? 'Enter a whole amount.'
                  : `Use at most ${decimals} decimal places.`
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
    </SaveSheet>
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
  const decimals = currencyDecimals(currency);
  const [initial] = useState(() => ({
    amount: monthly.toFixed(decimals),
    date: nextDate || localIsoDay(),
  }));
  const [amount, setAmount] = useState(initial.amount);
  const [date, setDate] = useState(initial.date);
  const [wrong, setWrong] = useState<'amount' | 'cap' | 'decimals' | 'too-long' | 'date' | null>(
    null,
  );
  const [saving, setSaving] = useState(false);
  const value = Number(amount);
  const months = monthsToRepay(planned, value);
  const tooManyMonths =
    Number.isFinite(value) &&
    value > 0 &&
    planned > 0 &&
    Math.ceil(Number((planned / value).toFixed(6))) > MAX_LOAN_INSTALLMENTS;
  const amountError =
    wrong === 'amount'
      ? 'Enter how much to take each month.'
      : wrong === 'cap'
        ? 'Amount is too large.'
        : wrong === 'decimals'
          ? decimals === 0
            ? 'Enter a whole amount.'
            : `Use at most ${decimals} decimal places.`
          : wrong === 'too-long'
            ? `That would take more than ${MAX_LOAN_INSTALLMENTS} months to repay; take more each month.`
            : undefined;
  return (
    <SaveSheet
      title={`Change deductions: ${employee}`}
      subtitle="Changes what payroll has not taken yet. What is owed stays the same."
      saveLabel="Change deductions"
      saved="Deductions changed"
      changed={amount !== initial.amount || date !== initial.date}
      saving={saving}
      setSaving={setSaving}
      check={() => {
        const problem =
          !Number.isFinite(value) || !(value > 0)
            ? 'amount'
            : value > 1e9
              ? 'cap'
              : decimalsExceeded(value, decimals)
                ? 'decimals'
                : tooManyMonths
                  ? 'too-long'
                  : !date
                    ? 'date'
                    : null;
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
      <Field label="Taken each month" required error={amountError}>
        <TextInput
          type="number"
          inputMode="decimal"
          min={0}
          step={10 ** -decimals}
          value={amount}
          required
          disabled={saving}
          onChange={(e) => {
            setAmount(e.target.value);
            setWrong(null);
          }}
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
          onChange={(e) => {
            setDate(e.target.value);
            setWrong(null);
          }}
        />
      </Field>
      {months && (
        <p role="status" className={cn(chromeText.sm, 'text-ink2')}>
          {`Repaid in ${months}.`}
        </p>
      )}
    </SaveSheet>
  );
}
