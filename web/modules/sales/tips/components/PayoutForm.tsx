import { useEffect, useRef, useState, type FormEvent } from 'react';
import { SendIcon } from 'lucide-react';
import { Btn, Field, INPUT_CLS, Notice, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import type { Owed } from '../lib/pool';

type Method = 'bank' | 'cash';
/** The field a refusal belongs to; `null` is the form's own (the server said no). */
type ErrorField = 'employee' | 'till' | null;

const METHODS: readonly { readonly value: Method; readonly label: string }[] = [
  { value: 'bank', label: 'Bank transfer' },
  { value: 'cash', label: 'Cash from a till' },
];

function newKey(): string {
  return typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? `tips-${crypto.randomUUID()}`
    : `tips-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

/** Pays one employee the unpaid tips booked to them (`payoutTips`), from a till or the bank. */
export function PayoutForm({
  owed,
  employeeId,
  upTo,
  names,
  money,
  onEmployee,
  onUpTo,
  onPaid,
  incomplete = false,
}: {
  readonly owed: readonly Owed[];
  readonly employeeId: string;
  readonly upTo: string;
  readonly names: ReadonlyMap<string, string>;
  readonly money: (n: number) => string;
  readonly onEmployee: (id: string) => void;
  readonly onUpTo: (day: string) => void;
  /** After a payout succeeds. */
  readonly onPaid?: (() => void) | undefined;
  readonly incomplete?: boolean;
}) {
  const toast = useToast();
  const can = useErpCan();
  const mayPayout = can('tip_entries:update');
  const [method, setMethod] = useState<Method>('bank');
  const [sessionId, setSessionId] = useState('');
  const autoTillPicked = useRef(false);
  const [notes, setNotes] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{
    readonly employeeId: string;
    readonly field: ErrorField;
    readonly message: string;
  } | null>(null);
  if (error && error.employeeId !== employeeId) setError(null);
  const fail = (message: string, field: ErrorField = null) =>
    setError({ employeeId, field, message });
  const fieldError = (field: Exclude<ErrorField, null>) =>
    error?.field === field ? error.message : undefined;
  const formRef = useRef<HTMLElement>(null);
  useEffect(() => {
    if (error?.field) focusFirstInvalid(formRef.current);
  }, [error]);
  const shownEmployee = useRef(employeeId);
  useEffect(() => {
    shownEmployee.current = employeeId;
  }, [employeeId]);
  const attempt = useRef<{ signature: string; key: string } | null>(null);
  const row = owed.find((o) => o.employeeId === employeeId);

  const tills = useReviewResource(
    method === 'cash' ? 'entity:CashierSession:tips-open' : null,
    (signal) =>
      listEntities('CashierSession', {
        filter: { status: 'open' },
        sort: '-opened_at',
        size: 50,
        fields: ['id', 'session_number', 'register_id', 'register_name', 'cashier_name'],
        signal,
      }),
  );
  const tillItems = tills.data?.items ?? [];
  const till = tillItems.find((s) => s.id === sessionId);
  const effectiveSessionId = tills.data && !till ? '' : sessionId;
  useEffect(() => {
    if (method !== 'cash' || effectiveSessionId !== '' || autoTillPicked.current) return;
    if (tillItems.length === 1 && typeof tillItems[0]?.id === 'string') {
      autoTillPicked.current = true;
      setSessionId(tillItems[0].id);
    }
  }, [method, effectiveSessionId, tillItems]);
  const tillsFailed = Boolean(tills.error) && !tills.data;
  const formError =
    error && (error.field === null || (error.field === 'till' && method === 'cash' && tillsFailed))
      ? error.message
      : null;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!mayPayout || busy || incomplete) return;
    if (!employeeId || !row) return fail('Choose an employee who is owed tips.', 'employee');
    const registerId = till ? String(till['register_id'] ?? '') : '';
    if (method === 'cash' && (!effectiveSessionId || !registerId)) {
      return fail('Choose the open till the cash comes out of.', 'till');
    }
    const body = {
      employee_id: employeeId,
      up_to: upTo,
      method,
      ...(method === 'cash' ? { session_id: effectiveSessionId, register_id: registerId } : {}),
      ...(notes.trim() ? { notes: notes.trim() } : {}),
    };
    const signature = JSON.stringify(body);
    // A retry of the same payout (after a timeout) reuses its key, so it is never paid twice.
    if (attempt.current?.signature !== signature) attempt.current = { signature, key: newKey() };
    setBusy(true);
    setError(null);
    try {
      const res = await callErpFunction<Record<string, unknown> | null>('payoutTips', {
        ...body,
        idempotency_key: attempt.current.key,
      });
      attempt.current = null;
      const total = Number(res?.['total']);
      toast.push(
        `Paid ${money(Number.isFinite(total) ? total : row.total)} to ${names.get(employeeId) ?? 'the employee'}`,
        'success',
      );
      setNotes('');
      onPaid?.();
      invalidateErpResources('entity:TipEntry:');
      invalidateErpResources('entity:CashierSession:');
    } catch (err) {
      const message =
        err instanceof Error && err.message ? err.message : 'The tips were not paid out.';
      if (shownEmployee.current === employeeId) fail(message);
      else toast.push(`${names.get(employeeId) ?? 'The previous employee'}: ${message}`, 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpStack as="form" tight ref={formRef} onSubmit={(e) => void submit(e)}>
      {formError && <ErpFormError>{formError}</ErpFormError>}
      <Field label="Employee" required error={fieldError('employee')}>
        <RefPicker
          entity="Employee"
          value={employeeId}
          onChange={onEmployee}
          name="employee_id"
          label="Employee"
        />
      </Field>
      {row && (
        <ButtonLink
          variant="quiet"
          size="xs"
          className="self-start"
          to={`${erpModulePath('tips', 'entries')}?status=unpaid&f.employee_id=${encodeURIComponent(employeeId)}`}
        >
          Review unpaid tips
        </ButtonLink>
      )}
      <Field label="Tips up to" required hint="Pays every unpaid tip dated on or before this day.">
        <TextInput type="date" value={upTo} onChange={(e) => onUpTo(e.target.value)} required />
      </Field>
      <Segments<Method> label="Paid from" value={method} onChange={setMethod} options={METHODS} />
      {method === 'cash' &&
        (tillsFailed ? (
          <LoadFailed what="the open tills" error={tills.error} onRetry={tills.reload} />
        ) : (
          <Field
            label="Open till"
            required
            error={fieldError('till')}
            {...(tills.data?.items.length === 0
              ? { hint: 'No till is open. Open one at the point of sale to pay in cash.' }
              : {})}
          >
            <select
              className={INPUT_CLS}
              value={effectiveSessionId}
              onChange={(e) => {
                autoTillPicked.current = true;
                setSessionId(e.target.value);
              }}
              disabled={!tills.data}
              aria-busy={tills.loading}
              required
            >
              <option value="">{tills.data ? 'Choose…' : 'Loading tills…'}</option>
              {(tills.data?.items ?? []).map((s) => (
                <option key={String(s.id)} value={String(s.id)}>
                  {[s['register_name'], s['session_number'], s['cashier_name']]
                    .filter((v) => typeof v === 'string' && v)
                    .join(' · ')}
                </option>
              ))}
            </select>
          </Field>
        ))}
      <Field label="Notes">
        <TextArea
          placeholder="Paid in cash at the end of the shift."
          rows={2}
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
        />
      </Field>
      {mayPayout ? (
        <Btn
          type="submit"
          variant="primary"
          loading={busy}
          disabled={(!row || incomplete) && !busy}
          icon={<SendIcon className="size-3.5" />}
        >
          {busy
            ? 'Paying…'
            : incomplete
              ? 'Check unpaid tips first'
              : row
                ? `Pay ${money(row.total)} · ${countOf(row.count, 'tip')}`
                : 'Nothing owed'}
        </Btn>
      ) : (
        <Notice
          badge="Read only"
          badgeTone="default"
          title="You can see tips but not pay them"
          description="Paying out tips needs the right to edit tip entries."
        />
      )}
    </ErpStack>
  );
}
