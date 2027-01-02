import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { BanknoteIcon } from 'lucide-react';
import { Btn, Field, INPUT_CLS, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpColumns, ErpStack } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { num } from '../lib/customer360';

type BalanceAction = 'settle' | 'deposit' | 'goodwill';

const ACTIONS: readonly { value: BalanceAction; label: string }[] = [
  { value: 'settle', label: 'Settle due' },
  { value: 'deposit', label: 'Deposit credit' },
  { value: 'goodwill', label: 'Goodwill credit' },
];

const TITLES: Readonly<Record<BalanceAction, string>> = {
  settle: 'Settle balance due',
  deposit: 'Deposit store credit',
  goodwill: 'Issue goodwill store credit',
};

const DEFAULT_METHOD = 'cash';

/** The most goodwill credit one posting may give (the server's `maxGoodwillCredit`). */
const MAX_GOODWILL = 100_000;
/** The shortest goodwill reason the server takes, in characters once trimmed. */
const MIN_REASON = 3;

interface Invalid {
  readonly amount?: string | undefined;
  readonly notes?: string | undefined;
}

/** What is wrong with the amount and the notes, the way the server checks them. */
function balanceActionProblems(goodwill: boolean, amount: string, notes: string): Invalid {
  const value = Number(amount);
  const reason = [...notes.trim()].length;
  return {
    amount:
      amount.trim() === '' || !Number.isFinite(value) || value <= 0
        ? 'Enter a positive amount.'
        : goodwill && value > MAX_GOODWILL
          ? `Goodwill credit is limited to ${formatCount(MAX_GOODWILL)} at a time.`
          : undefined,
    notes: !goodwill
      ? undefined
      : reason === 0
        ? 'Enter a reason for the goodwill credit.'
        : reason < MIN_REASON
          ? `Write a reason of at least ${MIN_REASON} characters.`
          : undefined,
  };
}

/**
 * "Credit & settlement": settle what the customer owes, deposit store credit,
 * or issue goodwill credit, from a side sheet.
 */
export function BalanceActions({
  customerId,
  name,
  record,
  onPosted,
}: {
  readonly customerId: string;
  readonly name: string;
  readonly record: ErpRecord | undefined;
  readonly onPosted: () => void;
}) {
  const toast = useToast();
  const currency = useErpCurrency();
  const formId = useId();
  const formRef = useRef<HTMLElement>(null);
  const money = (value: unknown) => formatMoney(num(value), currency);
  const [action, setAction] = useState<BalanceAction | null>(null);
  const [initialAmount, setInitialAmount] = useState('');
  const [amount, setAmount] = useState('');
  const [method, setMethod] = useState(DEFAULT_METHOD);
  const [reference, setReference] = useState('');
  const [notes, setNotes] = useState('');
  const [invalid, setInvalid] = useState<Invalid | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [busy, setBusy] = useState(false);
  const attempt = useRef<{ readonly of: string; readonly key: string } | null>(null);
  const goodwill = action === 'goodwill';
  const dirty =
    action !== null &&
    (amount !== initialAmount ||
      method !== DEFAULT_METHOD ||
      reference.trim() !== '' ||
      notes.trim() !== '');
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The amount and notes you entered have not been posted.',
    cancelLabel: 'Keep editing',
  });

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current, { ariaOnly: true });
  }, [failedTries]);

  const open = () => {
    const owed = num(record?.['account_balance']);
    const start = owed > 0 ? String(owed) : '';
    setInitialAmount(start);
    setAmount(start);
    setAction('settle');
  };

  const close = () => {
    setAction(null);
    setAmount('');
    setInitialAmount('');
    setMethod(DEFAULT_METHOD);
    setReference('');
    setNotes('');
    setInvalid(null);
    attempt.current = null;
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const value = Number(amount);
    const problems = balanceActionProblems(goodwill, amount, notes);
    if (problems.amount || problems.notes) {
      setInvalid(problems);
      setFailedTries((n) => n + 1);
      return;
    }
    setInvalid(null);
    setBusy(true);
    try {
      // Posting the same thing again after a failure reuses its key, so the server answers with
      // the first posting instead of taking the money twice.
      const of = [action, customerId, value, method, reference.trim(), notes.trim()].join('\n');
      if (attempt.current?.of !== of) {
        attempt.current = { of, key: `cust-${action}-${customerId}-${Date.now()}` };
      }
      const idempotency_key = attempt.current.key;
      const payment = {
        customer_id: customerId,
        amount: String(value),
        payment_method: method,
        reference: reference.trim() || undefined,
        notes: notes.trim() || undefined,
        idempotency_key,
      };
      if (action === 'settle') {
        await callErpFunction('settleCustomerDue', payment);
        toast.push('Customer balance settled.', 'success');
      } else if (action === 'deposit') {
        await callErpFunction('depositStoreCredit', payment);
        toast.push('Store credit deposited.', 'success');
      } else if (action === 'goodwill') {
        await callErpFunction('issueGoodwillStoreCredit', {
          customer_id: customerId,
          amount: value,
          reason: notes.trim(),
          idempotency_key,
        });
        toast.push('Goodwill store credit issued.', 'success');
      }
      invalidateErpResources('entity:Customer:');
      invalidateErpResources('entity:CustomerTransaction:');
      onPosted();
      close();
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Account operation failed.', 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Btn
        size="sm"
        variant="quiet"
        icon={<BanknoteIcon className="size-3.5" />}
        onClick={open}
        disabled={!record}
      >
        Credit & settlement
      </Btn>
      <Sheet
        open={action !== null}
        busy={busy}
        onClose={() => {
          if (!busy) guard(close);
        }}
        title={TITLES[action ?? 'goodwill']}
        subtitle={`${name} · Owes ${money(record?.['account_balance'])} · Store credit ${money(record?.['store_credit_balance'])}`}
        footer={
          <>
            <Btn variant="ghost" onClick={() => guard(close)} disabled={busy}>
              Cancel
            </Btn>
            <Btn variant="primary" type="submit" form={formId} loading={busy}>
              Confirm
            </Btn>
          </>
        }
      >
        <ErpStack
          as="form"
          id={formId}
          ref={formRef}
          noValidate
          inert={busy}
          aria-label={TITLES[action ?? 'goodwill']}
          onSubmit={(event) => void submit(event)}
        >
          <Segments<BalanceAction>
            label="Customer balance action"
            value={action ?? 'settle'}
            onChange={(next) => {
              setAction(next);
              const owed = num(record?.['account_balance']);
              const start = next === 'settle' && owed > 0 ? String(owed) : '';
              setInitialAmount(start);
              setAmount(start);
              setInvalid(null);
            }}
            options={ACTIONS}
          />
          <Field label="Amount" required error={invalid?.amount}>
            <TextInput
              type="number"
              inputMode="decimal"
              min="0"
              step="0.01"
              value={amount}
              onChange={(e) => {
                setAmount(e.target.value);
                if (invalid?.amount) setInvalid({ ...invalid, amount: undefined });
              }}
              placeholder="0.00"
            />
          </Field>
          {!goodwill && (
            <ErpColumns from="md">
              <Field label="Payment method">
                <select
                  className={INPUT_CLS}
                  value={method}
                  onChange={(e) => setMethod(e.target.value)}
                >
                  <option value="cash">Cash</option>
                  <option value="card">Card</option>
                  <option value="bank_transfer">Bank transfer</option>
                </select>
              </Field>
              <Field label="Reference">
                <TextInput
                  value={reference}
                  autoComplete="off"
                  onChange={(e) => setReference(e.target.value)}
                  placeholder="Receipt or transfer ref"
                />
              </Field>
            </ErpColumns>
          )}
          <Field
            label={goodwill ? 'Reason' : 'Notes'}
            required={goodwill}
            error={goodwill ? invalid?.notes : undefined}
          >
            <TextArea
              rows={3}
              value={notes}
              onChange={(e) => {
                setNotes(e.target.value);
                if (invalid?.notes) setInvalid({ ...invalid, notes: undefined });
              }}
              placeholder={
                goodwill
                  ? 'e.g. Service recovery for delayed delivery'
                  : 'Optional notes for the customer ledger'
              }
            />
          </Field>
        </ErpStack>
      </Sheet>
      {prompt}
    </>
  );
}
