import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import {
  Btn,
  Field,
  INPUT_CLS,
  PillChoiceGroup,
  QuickFillChips,
  SyntaxClauseChip,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { formatList } from '@erp/kit/format';
import { addAttachment, ATTACHMENT_ACCEPT } from '@erp-platform/api/attachments';
import { callErpFunction, listEntities, type EntityPage } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { ruleBehind } from '@erp-platform/api/ruleRefusal';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { budgetWarnings } from '../lib/budgetWarnings';
import { pettyApprovalNeed, type PettyApprovalNeed } from '../lib/pettyApproval';
import { LEDGER_CACHES } from '../lib/ledgerCaches';
import { EXPENSE_CATEGORIES } from '../lib/paymentOptions';
import {
  ExpenseSupplierFields,
  expenseSupplierDetails,
  expenseTaxProblem,
  NO_EXPENSE_SUPPLIER,
} from './ExpenseSupplierFields';
import { CostCenterSelect } from './CostCenterSelect';
import { Notice } from './Notice';
import { PettyCashApproval } from './PettyCashApproval';
import { useCostCenters } from './useCostCenters';

export type DirectExpenseMode = 'paid' | 'petty';

const MODES: readonly { readonly value: DirectExpenseMode; readonly label: string }[] = [
  { value: 'paid', label: 'Paid expense' },
  { value: 'petty', label: 'Petty cash (POS till)' },
];

/** What a booked expense changes, so the screens reading it refresh. */
export const EXPENSE_INVALIDATES = ['entity:Expense:', ...LEDGER_CACHES] as const;

interface BookedExpense {
  readonly expense?: { readonly id?: unknown } | undefined;
}

type FieldKey = 'amount' | 'description' | 'session' | 'tax';

/**
 * Whether the company's budget rule held the payout back. A manager's approval
 * did not help, so the next post asks again: somebody who may approve budgets
 * can give it.
 */
function heldByBudgetRule(err: unknown): boolean {
  return err instanceof ErpApiError && ruleBehind(err.details)?.key === 'budgeting.overage_policy';
}

/** A fresh idempotency key: `crypto.randomUUID` exists only in secure contexts. */
function newIdempotencyKey(): string {
  return typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `expense-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

/**
 * Books an expense that is already settled, in one step: paid from cash, a
 * card, or the bank (`recordPaidExpense`), or paid out of an open POS till
 * (`recordPettyCashExpense`). Closing with typed details asks first.
 *
 * A till payout is approved by someone who may approve expenses. Whoever may
 * (`canRecordPaid`) approves their own; anyone else gets the manager approval
 * panel when the server asks for one, and the payout is sent again with the
 * token under the same idempotency key. The token is single-use and bound to
 * the amount and session it was asked for: it is kept until the payout is
 * booked or the server refuses it, sent with every post in between, and
 * dropped as soon as the amount or session changes. A role that cannot ask
 * for an approval (no Point of sale access) is told so instead of being
 * refused.
 */
export function DirectExpenseSheet({
  mode,
  canRecordPaid,
  canRecordPetty,
  money,
  onModeChange,
  onClose,
}: {
  readonly mode: DirectExpenseMode | null;
  readonly canRecordPaid: boolean;
  readonly canRecordPetty: boolean;
  readonly money: (value: number) => string;
  readonly onModeChange: (mode: DirectExpenseMode) => void;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const can = useErpCan();
  const posOn = areBackendCodesEnabled(['pos'], useErpBootstrap().data?.enabledModules);
  const canAskApproval = posOn && can('pos:view');
  const pettyBlocked = mode === 'petty' && !canRecordPaid && !canAskApproval;
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fieldError, setFieldError] = useState<{
    readonly key: FieldKey;
    readonly message: string;
  } | null>(null);
  const [amount, setAmount] = useState('');
  const [description, setDescription] = useState('');
  const [category, setCategory] = useState(EXPENSE_CATEGORIES[0]?.value ?? 'general');
  const [method, setMethod] = useState('cash');
  const [date, setDate] = useState(() => localIsoDay());
  const [reference, setReference] = useState('');
  const [supplier, setSupplier] = useState(NO_EXPENSE_SUPPLIER);
  const [sessionId, setSessionId] = useState('');
  const autoSessionPicked = useRef(false);
  const [notes, setNotes] = useState('');
  const [costCenterId, setCostCenterId] = useState('');
  const { centers } = useCostCenters(mode === 'paid');
  const [receipts, setReceipts] = useState<readonly File[]>([]);
  // The approval the server asked for, and the amount and session it was asked for.
  const [asked, setAsked] = useState<{
    readonly need: PettyApprovalNeed;
    readonly amount: string;
    readonly sessionId: string;
  } | null>(null);
  const need =
    mode === 'petty' && asked && asked.amount === amount && asked.sessionId === sessionId
      ? asked.need
      : null;
  // The manager's approval for the asked amount and session, until it is spent or refused.
  const approval = useRef<{
    readonly token: string;
    readonly amount: string;
    readonly sessionId: string;
  } | null>(null);
  const [approved, setApproved] = useState(false);
  // What is typed now, for an approval that lands after the render it was asked in.
  const typed = useRef({ mode, amount, sessionId });
  typed.current = { mode, amount, sessionId };
  const dropApproval = () => {
    approval.current = null;
    setApproved(false);
  };
  // A retry of the same details reuses its key, so the server books them once.
  const attempt = useRef<{ readonly details: string; readonly key: string } | null>(null);
  const keyFor = (details: Record<string, unknown>) => {
    const text = JSON.stringify([mode, details]);
    if (attempt.current?.details !== text) {
      attempt.current = { details: text, key: newIdempotencyKey() };
    }
    return attempt.current.key;
  };
  const dirty =
    receipts.length > 0 ||
    [amount, description, reference, notes, ...Object.values(supplier)].some(
      (v) => v.trim() !== '',
    );
  const { guard, prompt } = useUnsavedChanges(mode !== null && dirty, {
    title: 'Discard this expense?',
    body: 'The details you typed have not been booked.',
  });

  useEffect(() => {
    if (fieldError) focusFirstInvalid(formRef.current);
  }, [fieldError]);

  const openSessions = useErpResource<EntityPage>(
    mode === 'petty' && posOn && can('cashier_sessions:view')
      ? 'entity:CashierSession:open-petty'
      : null,
    (signal) =>
      listEntities('CashierSession', {
        filter: { status: 'open' },
        sort: '-opened_at',
        size: 50,
        fields: ['session_number', 'opened_at', 'register_id'],
        signal,
      }),
  );
  useEffect(() => {
    if (mode !== 'petty' || sessionId !== '' || autoSessionPicked.current) return;
    const items = openSessions.data?.items ?? [];
    if (items.length === 1 && typeof items[0]?.id === 'string') {
      autoSessionPicked.current = true;
      setSessionId(items[0].id);
    }
  }, [mode, openSessions.data, sessionId]);

  const errorOf = (key: FieldKey) => (fieldError?.key === key ? fieldError.message : undefined);

  const settles = (key: FieldKey) =>
    setFieldError((current) => (current?.key === key ? null : current));

  const close = () => {
    setError(null);
    setFieldError(null);
    setAsked(null);
    dropApproval();
    setAmount('');
    setDescription('');
    setReference('');
    setSupplier(NO_EXPENSE_SUPPLIER);
    setNotes('');
    setCostCenterId('');
    setReceipts([]);
    autoSessionPicked.current = false;
    onClose();
  };

  const tellBooked = (booked: BookedExpense, done: string) => {
    toast.push(done, 'success');
    for (const warning of budgetWarnings(booked)) toast.push(warning, 'warn');
  };

  /** The money is booked by now: a receipt that fails to be kept says so and changes nothing else. */
  const keepReceipts = async (booked: BookedExpense, key: string) => {
    const id = booked?.expense?.id;
    if (typeof id !== 'string') return;
    const lost: string[] = [];
    for (const [i, file] of receipts.entries()) {
      try {
        await addAttachment('Expense', id, file, { kind: 'receipt', uploadId: `${key}-${i}` });
      } catch {
        lost.push(file.name);
      }
    }
    if (lost.length > 0) {
      toast.push(
        `The expense is booked, but ${formatList(lost)} was not kept with it. Open the expense to add it again.`,
        'error',
      );
    }
  };

  const post = async () => {
    if (busy || pettyBlocked) return;
    const value = Number(amount);
    if (!Number.isFinite(value) || value <= 0) {
      setFieldError({ key: 'amount', message: 'Enter a positive amount.' });
      return;
    }
    if (!description.trim()) {
      setFieldError({ key: 'description', message: 'Enter an expense description.' });
      return;
    }
    if (mode === 'petty' && !sessionId.trim()) {
      setFieldError({ key: 'session', message: 'Select an open POS till session for petty cash.' });
      return;
    }
    const taxProblem = expenseTaxProblem(supplier.tax, value);
    if (taxProblem) {
      setFieldError({ key: 'tax', message: taxProblem });
      return;
    }
    setBusy(true);
    setError(null);
    setFieldError(null);
    // The files follow once the expense is booked; the company's expense policy
    // may ask for a receipt before that.
    const receiptAtHand = receipts.length > 0 ? { has_receipt: true } : {};
    try {
      if (mode === 'paid') {
        const details = {
          amount: value,
          category,
          description: description.trim(),
          expense_date: date || undefined,
          payment_method: method,
          reference_number: reference.trim() || undefined,
          ...expenseSupplierDetails(supplier),
          cost_center_id: costCenterId || undefined,
          notes: notes.trim() || undefined,
        };
        const key = keyFor(details);
        const booked = await callErpFunction<BookedExpense>('recordPaidExpense', {
          ...details,
          ...receiptAtHand,
          idempotency_key: key,
        });
        tellBooked(booked, 'Paid expense booked to the ledger.');
        await keepReceipts(booked, key);
      } else {
        const details = {
          session_id: sessionId.trim(),
          amount: value,
          category,
          description: description.trim(),
          reference_number: reference.trim() || undefined,
          ...expenseSupplierDetails(supplier),
          notes: notes.trim() || undefined,
        };
        const held = approval.current;
        const token =
          held && held.amount === amount && held.sessionId === sessionId ? held.token : '';
        const key = keyFor(details);
        const booked = await callErpFunction<BookedExpense>('recordPettyCashExpense', {
          ...details,
          ...receiptAtHand,
          idempotency_key: key,
          ...(token ? { approval_token: token } : {}),
        });
        tellBooked(booked, 'Petty cash payout recorded.');
        await keepReceipts(booked, key);
      }
      attempt.current = null;
      setAsked(null);
      dropApproval();
      for (const prefix of EXPENSE_INVALIDATES) invalidateErpResources(prefix);
      setAmount('');
      setDescription('');
      setReference('');
      setSupplier(NO_EXPENSE_SUPPLIER);
      setNotes('');
      setCostCenterId('');
      setReceipts([]);
      onClose();
    } catch (err) {
      const wanted = mode === 'petty' && canAskApproval ? pettyApprovalNeed(err) : null;
      if (wanted?.refused) dropApproval();
      if (wanted) setAsked({ need: wanted, amount, sessionId });
      else {
        if (heldByBudgetRule(err)) {
          setAsked(null);
          dropApproval();
        }
        setError(
          err instanceof Error && err.message ? err.message : 'Could not record the expense.',
        );
      }
    } finally {
      setBusy(false);
    }
  };

  const submit = (event: FormEvent) => {
    event.preventDefault();
    void post();
  };
  /** Keeps an approval given for what is still typed, and posts the payout with it. */
  const takeApproval = (token: string, forAmount: string, forSession: string) => {
    const now = typed.current;
    if (now.mode !== 'petty' || now.amount !== forAmount || now.sessionId !== forSession) return;
    approval.current = { token, amount: forAmount, sessionId: forSession };
    setApproved(true);
    void post();
  };
  const session = (openSessions.data?.items ?? []).find((s) => String(s.id) === sessionId);

  return (
    <>
      <Sheet
        open={mode !== null}
        onClose={() => guard(close)}
        onSubmitShortcut={() => {
          if (!busy && !pettyBlocked) formRef.current?.requestSubmit();
        }}
        title={mode === 'petty' ? 'Record petty cash payout' : 'Record already-paid expense'}
        subtitle={
          mode === 'petty'
            ? canRecordPaid
              ? 'Pays an operational expense directly out of an open POS cash drawer.'
              : 'Pays an operational expense out of an open POS cash drawer, once a manager approves it.'
            : 'Books an already-paid expense and its journal entry in a single step.'
        }
        footer={
          <>
            <Btn variant="ghost" onClick={() => guard(close)} disabled={busy}>
              Cancel
            </Btn>
            <Btn
              variant="primary"
              type="submit"
              form={formId}
              loading={busy}
              disabled={pettyBlocked}
            >
              {busy ? 'Posting…' : mode === 'petty' ? 'Post petty cash' : 'Post paid expense'}
            </Btn>
          </>
        }
      >
        {need && approved && (
          <Notice tone="warn" className="mb-3">
            A manager approved this payout. Post it to record it.
          </Notice>
        )}
        {need && !approved && (
          <PettyCashApproval
            need={need}
            registerId={session ? String(session['register_id'] ?? '') : undefined}
            reason={description}
            money={money}
            onApproved={(token) => takeApproval(token, amount, sessionId)}
          />
        )}
        <ErpStack as="form" tight id={formId} ref={formRef} noValidate onSubmit={submit}>
          {canRecordPaid && canRecordPetty && (
            <Segments<DirectExpenseMode>
              label="Direct expense mode"
              options={MODES}
              value={mode ?? 'paid'}
              onChange={(next) => {
                dropApproval();
                onModeChange(next);
              }}
            />
          )}
          {error && <Notice>{error}</Notice>}
          {pettyBlocked && (
            <Notice tone="warn">
              Your role cannot pay an expense from the drawer here. A manager must approve the
              payout, and asking for that approval needs Point of sale access. Ask someone who may
              approve expenses to record it.
            </Notice>
          )}
          {mode === 'petty' && (
            <Field label="Open POS session" required error={errorOf('session')}>
              <select
                value={sessionId}
                onChange={(e) => {
                  settles('session');
                  dropApproval();
                  setSessionId(e.target.value);
                }}
                className={INPUT_CLS}
              >
                <option value="">Select an open till session…</option>
                {(openSessions.data?.items ?? []).map((s) => (
                  <option key={String(s.id)} value={String(s.id)}>
                    {String(s['session_number'] ?? s.id)}
                  </option>
                ))}
              </select>
            </Field>
          )}
          {mode === 'petty' && openSessions.error && !openSessions.data && (
            <LoadFailed
              what="the open till sessions"
              error={openSessions.error}
              onRetry={openSessions.reload}
            />
          )}
          <ErpGrid min="9rem" fit>
            <Field
              label="Amount"
              afterLabel={<SyntaxClauseChip>debit</SyntaxClauseChip>}
              required
              error={errorOf('amount')}
            >
              <TextInput
                type="number"
                inputMode="decimal"
                min="0"
                step="0.01"
                value={amount}
                onChange={(e) => {
                  settles('amount');
                  dropApproval();
                  setAmount(e.target.value);
                }}
                placeholder="0.00"
              />
            </Field>
            <Field label="Category">
              <select
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                className={INPUT_CLS}
              >
                {EXPENSE_CATEGORIES.map((c) => (
                  <option key={c.value} value={c.value}>
                    {c.label}
                  </option>
                ))}
              </select>
            </Field>
          </ErpGrid>
          <Field label="Description" required error={errorOf('description')}>
            <TextInput
              value={description}
              onChange={(e) => {
                settles('description');
                setDescription(e.target.value);
              }}
              placeholder="e.g. Courier delivery or office supplies"
            />
          </Field>
          {mode === 'paid' && (
            <div className="flex flex-col gap-3">
              <div className="space-y-1.5">
                <div className="flex items-center gap-1.5">
                  <span className="text-[12px] font-semibold uppercase tracking-wide text-ink3">
                    Payment method
                  </span>
                  <SyntaxClauseChip>from</SyntaxClauseChip>
                </div>
                <PillChoiceGroup
                  aria-label="Payment method"
                  value={method}
                  onChange={setMethod}
                  options={[
                    { value: 'cash', label: 'Cash on hand' },
                    { value: 'card', label: 'Card' },
                    { value: 'bank_transfer', label: 'Bank transfer' },
                  ]}
                />
              </div>
              <Field
                label="Expense date"
                quickFill={
                  <QuickFillChips
                    label="Quick expense date"
                    activeValue={date}
                    onPick={setDate}
                    options={[
                      { label: 'Today', value: localIsoDay() },
                      {
                        label: 'Yesterday',
                        value: (() => {
                          const d = new Date();
                          d.setDate(d.getDate() - 1);
                          return localIsoDay(d);
                        })(),
                      },
                    ]}
                  />
                }
              >
                <TextInput type="date" value={date} onChange={(e) => setDate(e.target.value)} />
              </Field>
            </div>
          )}
          <ExpenseSupplierFields
            value={supplier}
            taxError={errorOf('tax')}
            onChange={(next) => {
              settles('tax');
              setSupplier(next);
            }}
          />
          {mode === 'paid' && centers.length > 0 && (
            <Field label="Cost center">
              <CostCenterSelect centers={centers} value={costCenterId} onChange={setCostCenterId} />
            </Field>
          )}
          <Field label="Reference number">
            <TextInput
              value={reference}
              autoComplete="off"
              onChange={(e) => setReference(e.target.value)}
              placeholder="Receipt or voucher number"
            />
          </Field>
          <Field
            label="Receipt"
            hint={
              receipts.length > 0
                ? formatList(receipts.map((file) => file.name))
                : 'A picture or a PDF. It is kept with the expense, for people who may open it.'
            }
          >
            <input
              type="file"
              multiple
              accept={ATTACHMENT_ACCEPT}
              className={INPUT_CLS}
              onChange={(e) => setReceipts([...(e.target.files ?? [])])}
            />
          </Field>
          <Field label="Notes">
            <TextArea
              placeholder="Paid on the company card."
              rows={2}
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
            />
          </Field>
        </ErpStack>
      </Sheet>
      {prompt}
    </>
  );
}
